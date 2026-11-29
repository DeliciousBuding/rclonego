package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/DeliciousBuding/rclonego/internal/persistence"
)

type Store struct {
	mu          sync.RWMutex
	db          *persistence.DB
	data        State
	persisted   map[string]string
	saveError   error
	failedAt    time.Time
	notifyMu    sync.Mutex
	subscribers map[chan struct{}]struct{}
}

func (s *Store) SubscribeEvents() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.notifyMu.Lock()
	if s.subscribers == nil {
		s.subscribers = map[chan struct{}]struct{}{}
	}
	s.subscribers[ch] = struct{}{}
	s.notifyMu.Unlock()
	return ch, func() {
		s.notifyMu.Lock()
		delete(s.subscribers, ch)
		s.notifyMu.Unlock()
	}
}

func (s *Store) notifyEvents() {
	s.notifyMu.Lock()
	for ch := range s.subscribers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	s.notifyMu.Unlock()
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

func (s *Store) Health() ServiceHealth {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.saveError != nil {
		return storageHealth(s.failedAt)
	}
	return readyHealth()
}

// CheckStorage also checks a connection when the snapshot has no changes.
func (s *Store) CheckStorage() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Check()
	s.recordSaveResult(err)
	return err
}

func (s *Store) recordSaveResult(err error) {
	if err != nil && s.saveError == nil {
		s.failedAt = time.Now().UTC()
	}
	s.saveError = err
	if err == nil {
		s.failedAt = time.Time{}
	}
}

func OpenStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	db, err := persistence.Open(filepath.Join(dataDir, "state.db"))
	if err != nil {
		return nil, err
	}
	store := &Store{db: db, persisted: map[string]string{}}
	records, err := db.Load()
	if err != nil {
		db.Close()
		return nil, err
	}
	if len(records["settings"]) == 0 {
		store.data = State{Version: stateVersion, Appearance: "system", Defaults: defaultTransferSettings()}
		if err := store.saveLocked(); err != nil {
			db.Close()
			return nil, err
		}
		return store, nil
	}
	if err := json.Unmarshal(records["settings"][0], &store.data); err != nil {
		db.Close()
		return nil, fmt.Errorf("decode state: %w", err)
	}
	for table, output := range map[string]any{"steps": &store.data.Jobs, "workflows": &store.data.Workflows, "runs": &store.data.Runs, "attempts": &store.data.Attempts} {
		raw, _ := json.Marshal(records[table])
		if err := json.Unmarshal(raw, output); err != nil {
			db.Close()
			return nil, err
		}
	}
	migrated, err := migrateState(&store.data)
	if err != nil {
		db.Close()
		return nil, err
	}
	for _, job := range store.data.Jobs {
		store.persisted[job.ID] = job.Status
	}
	changed := store.recoverInterrupted() || migrated
	if store.data.Defaults.Transfers == 0 {
		store.data.Defaults = defaultTransferSettings()
		changed = true
	}
	for i := range store.data.Jobs {
		if store.data.Jobs[i].Position == 0 {
			store.data.Jobs[i].Position = i + 1
			changed = true
		}
	}
	if !ValidAppearance(store.data.Appearance) {
		store.data.Appearance = "system"
		changed = true
	}
	if changed {
		if err := store.saveLocked(); err != nil {
			db.Close()
			return nil, err
		}
	}
	return store, nil
}

func migrateState(state *State) (bool, error) {
	switch state.Version {
	case 1:
		// Process identities are intentionally empty on old records. They
		// cannot be inferred safely from a PID after the service restarts.
		state.Version = 2
		return true, nil
	case stateVersion:
		return false, nil
	default:
		return false, fmt.Errorf("unsupported state schema %d; use a compatible RcloneGo version", state.Version)
	}
}

func ValidAppearance(value string) bool {
	return value == "light" || value == "dark" || value == "system"
}

func (s *Store) recoverInterrupted() bool {
	changed := false
	now := time.Now().UTC()
	for i := range s.data.Jobs {
		if s.data.Jobs[i].Status == "running" {
			s.data.Jobs[i].Status = "interrupted"
			s.data.Jobs[i].Error = "service restarted while job was running"
			s.data.Jobs[i].FinishedAt = &now
			s.data.Jobs[i].LastUpdatedAt = now
			s.data.Jobs[i].Speed = 0
			s.data.Jobs[i].ActiveFiles = nil
			s.data.Jobs[i].CheckingFiles = nil
			s.recordAttemptLocked(s.data.Jobs[i])
			changed = true
		}
	}
	return changed
}

func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneState(s.data)
}

// Read inspects immutable in-memory state under RLock without cloning.
// Callers must not retain slices, maps, or pointers from State past fn's return.
func (s *Store) Read(fn func(State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.data)
}

func cloneJob(job Job) Job {
	job.NotBefore = cloneTime(job.NotBefore)
	job.StartedAt = cloneTime(job.StartedAt)
	job.FinishedAt = cloneTime(job.FinishedAt)
	if job.ExitCode != nil {
		value := *job.ExitCode
		job.ExitCode = &value
	}
	if job.FileVersion != nil {
		copy := *job.FileVersion
		copy.ModTime = cloneTime(job.FileVersion.ModTime)
		job.FileVersion = &copy
	}
	job.ActiveFiles = append([]RCTransfer(nil), job.ActiveFiles...)
	job.CheckingFiles = append([]string(nil), job.CheckingFiles...)
	job.Includes = append([]string(nil), job.Includes...)
	job.Files = append([]string(nil), job.Files...)
	job.Excludes = append([]string(nil), job.Excludes...)
	return job
}

func cloneAttempt(attempt Attempt) Attempt {
	attempt.FinishedAt = cloneTime(attempt.FinishedAt)
	return attempt
}

func cloneState(data State) State {
	result := data
	if data.Handoff != nil {
		copy := *data.Handoff
		copy.JobIDs = append([]string(nil), data.Handoff.JobIDs...)
		if data.Handoff.SourceStatuses != nil {
			copy.SourceStatuses = map[string]string{}
			for id, status := range data.Handoff.SourceStatuses {
				copy.SourceStatuses[id] = status
			}
		}
		result.Handoff = &copy
	}
	if data.MountIdentities != nil {
		result.MountIdentities = map[string]string{}
		for id, identity := range data.MountIdentities {
			result.MountIdentities[id] = identity
		}
	}
	if data.OwnedMounts != nil {
		result.OwnedMounts = map[string]int{}
		for id, pid := range data.OwnedMounts {
			result.OwnedMounts[id] = pid
		}
	}
	result.Mounts = append([]MountConfig(nil), data.Mounts...)
	result.ExternalTransfers = append([]ExternalTransfer(nil), data.ExternalTransfers...)
	result.Jobs = append([]Job(nil), data.Jobs...)
	result.Runs = append([]Run(nil), data.Runs...)
	result.Attempts = append([]Attempt(nil), data.Attempts...)
	result.Workflows = append([]WorkflowDefinition(nil), data.Workflows...)
	result.Automations = cloneAutomations(data.Automations)
	for i := range result.Workflows {
		result.Workflows[i].Entries = append([]string(nil), data.Workflows[i].Entries...)
	}
	for i := range result.Jobs {
		result.Jobs[i] = cloneJob(data.Jobs[i])
	}
	for i := range result.Attempts {
		result.Attempts[i] = cloneAttempt(data.Attempts[i])
	}
	return result
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func (s *Store) Events(after int64, limit int) ([]persistence.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.db.Events(after, limit)
}

func (s *Store) Runs(offset, limit int) ([]Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	records, err := s.db.Runs(offset, limit)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(records)
	var runs []Run
	err = json.Unmarshal(raw, &runs)
	return runs, err
}

func (s *Store) RunState(id string) (State, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	records, err := s.db.RunRecords(id)
	if err != nil {
		return State{}, err
	}
	var state State
	for table, output := range map[string]any{"runs": &state.Runs, "steps": &state.Jobs, "attempts": &state.Attempts} {
		raw, _ := json.Marshal(records[table])
		if err := json.Unmarshal(raw, output); err != nil {
			return State{}, err
		}
	}
	return state, nil
}

func (s *Store) JobByKey(key string) (Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, err := s.db.JobByKey(key)
	if err != nil || raw == nil {
		return Job{}, err
	}
	var job Job
	err = json.Unmarshal(raw, &job)
	return job, err
}

var errNoopUpdate = errors.New("no state change")

// UpdateSettings mutates only settings fields (non-table fields of State)
// without cloning Jobs/Workflows/Runs/Attempts or diffing any entity tables.
func (s *Store) UpdateSettings(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := cloneSettingsOnly(s.data)
	jobs, workflows, runs, attempts := s.data.Jobs, s.data.Workflows, s.data.Runs, s.data.Attempts
	if err := fn(&s.data); err != nil {
		s.restoreSettingsOnly(before, jobs, workflows, runs, attempts)
		if errors.Is(err, errNoopUpdate) {
			return nil
		}
		return err
	}
	if s.data.Version != stateVersion {
		s.restoreSettingsOnly(before, jobs, workflows, runs, attempts)
		return fmt.Errorf("state schema cannot be changed through settings")
	}
	settings := s.data
	settings.Jobs, settings.Workflows, settings.Runs, settings.Attempts = nil, nil, nil, nil
	raw, err := json.Marshal(settings)
	if err != nil {
		s.restoreSettingsOnly(before, jobs, workflows, runs, attempts)
		return err
	}
	if err := s.db.Apply(persistence.Changeset{Settings: &raw}); err != nil {
		s.recordSaveResult(err)
		s.restoreSettingsOnly(before, jobs, workflows, runs, attempts)
		return err
	}
	s.recordSaveResult(nil)
	return nil
}

func cloneSettingsOnly(data State) State {
	result := data
	result.Jobs, result.Workflows, result.Runs, result.Attempts = nil, nil, nil, nil
	if data.Handoff != nil {
		copy := *data.Handoff
		copy.JobIDs = append([]string(nil), data.Handoff.JobIDs...)
		if data.Handoff.SourceStatuses != nil {
			copy.SourceStatuses = map[string]string{}
			for id, status := range data.Handoff.SourceStatuses {
				copy.SourceStatuses[id] = status
			}
		}
		result.Handoff = &copy
	}
	if data.MountIdentities != nil {
		result.MountIdentities = map[string]string{}
		for id, identity := range data.MountIdentities {
			result.MountIdentities[id] = identity
		}
	}
	if data.OwnedMounts != nil {
		result.OwnedMounts = map[string]int{}
		for id, pid := range data.OwnedMounts {
			result.OwnedMounts[id] = pid
		}
	}
	result.Mounts = append([]MountConfig(nil), data.Mounts...)
	result.ExternalTransfers = append([]ExternalTransfer(nil), data.ExternalTransfers...)
	result.Automations = cloneAutomations(data.Automations)
	return result
}

func (s *Store) restoreSettingsOnly(before State, jobs []Job, workflows []WorkflowDefinition, runs []Run, attempts []Attempt) {
	before.Jobs, before.Workflows, before.Runs, before.Attempts = jobs, workflows, runs, attempts
	s.data = before
}

func (s *Store) Update(fn func(*State) error) error {
	return s.UpdateIf(nil, fn)
}

// UpdateIf evaluates predicate under the write lock before cloning State,
// avoiding any allocation when no mutation is needed.
func (s *Store) UpdateIf(predicate func(State) bool, fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if predicate != nil && !predicate(s.data) {
		return nil
	}
	before := cloneState(s.data)
	if err := fn(&s.data); err != nil {
		s.data = before
		if errors.Is(err, errNoopUpdate) {
			return nil
		}
		return err
	}
	if s.data.Version != stateVersion {
		s.data = before
		return fmt.Errorf("state schema cannot be changed through settings")
	}
	if err := s.saveDeltaLocked(before); err != nil {
		s.data = before
		return err
	}
	return nil
}

// UpdateLiveStats updates ephemeral in-memory progress telemetry for a running
// job without cloning state or issuing a SQLite write transaction.
func (s *Store) UpdateLiveStats(jobID string, stats *RCStats, updatedAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Jobs {
		job := &s.data.Jobs[i]
		if job.ID != jobID {
			continue
		}
		if stats != nil {
			applyStats(job, stats)
		}
		job.LastUpdatedAt = updatedAt
		if job.Attempt > 0 && job.StartedAt != nil {
			s.recordAttemptLocked(*job)
		}
		return
	}
}

func (s *Store) SaveJob(job Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	job = cloneJob(job)
	var prevJob Job
	jobIdx := -1
	for i := range s.data.Jobs {
		if s.data.Jobs[i].ID == job.ID {
			jobIdx = i
			prevJob = s.data.Jobs[i]
			if s.data.Jobs[i].Status == "running" {
				job.Bandwidth = s.data.Jobs[i].Bandwidth
			}
			break
		}
	}
	handoffChanged := false
	if job.Origin == "data-ops-console" && job.Status == "running" && s.data.Handoff != nil && !s.data.Handoff.StartedHere {
		handoffChanged = true
		s.data.Handoff.StartedHere = true
	}
	var prevAttempt Attempt
	attemptIdx := -1
	var attempt Attempt
	hasAttempt := job.Attempt > 0 && job.StartedAt != nil
	if hasAttempt {
		attempt = attemptForJob(job)
		for i := range s.data.Attempts {
			if s.data.Attempts[i].ID == attempt.ID {
				attemptIdx = i
				prevAttempt = s.data.Attempts[i]
				s.data.Attempts[i] = attempt
				break
			}
		}
		if attemptIdx < 0 {
			s.data.Attempts = append(s.data.Attempts, attempt)
		}
	}
	if jobIdx >= 0 {
		s.data.Jobs[jobIdx] = job
	} else {
		s.data.Jobs = append(s.data.Jobs, job)
	}
	rollback := func() {
		if jobIdx >= 0 {
			s.data.Jobs[jobIdx] = prevJob
		} else {
			s.data.Jobs = s.data.Jobs[:len(s.data.Jobs)-1]
		}
		if hasAttempt {
			if attemptIdx >= 0 {
				s.data.Attempts[attemptIdx] = prevAttempt
			} else {
				s.data.Attempts = s.data.Attempts[:len(s.data.Attempts)-1]
			}
		}
		if handoffChanged && s.data.Handoff != nil {
			s.data.Handoff.StartedHere = false
		}
	}
	payload, err := json.Marshal(job)
	if err != nil {
		rollback()
		return err
	}
	cs := persistence.Changeset{
		Upserts: map[string][]persistence.Record{
			"steps": {{ID: job.ID, Parent: job.WorkflowID, Status: job.Status, Position: job.Position, Payload: payload}},
		},
	}
	if hasAttempt {
		ap, err := json.Marshal(attempt)
		if err != nil {
			rollback()
			return err
		}
		cs.Upserts["attempts"] = []persistence.Record{{ID: attempt.ID, Parent: attempt.StepID, Payload: ap}}
	}
	if handoffChanged {
		settings := s.data
		settings.Jobs, settings.Workflows, settings.Runs, settings.Attempts = nil, nil, nil, nil
		raw, err := json.Marshal(settings)
		if err != nil {
			rollback()
			return err
		}
		cs.Settings = &raw
	}
	statusChanged := false
	if old, ok := s.persisted[job.ID]; !ok || old != job.Status {
		statusChanged = true
		cs.Events = []persistence.Event{{Subject: job.ID, Kind: job.Status}}
	}
	if err := s.db.Apply(cs); err != nil {
		s.recordSaveResult(err)
		rollback()
		return err
	}
	s.recordSaveResult(nil)
	s.persisted[job.ID] = job.Status
	if jobIdx < 0 || statusChanged {
		s.boundHistoryLocked()
	}
	if len(cs.Events) > 0 {
		s.notifyEvents()
	}
	return nil
}

func (s *Store) saveDeltaLocked(before State) error {
	settings := s.data
	settings.Jobs, settings.Workflows, settings.Runs, settings.Attempts = nil, nil, nil, nil
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	cs := persistence.Changeset{
		Settings: &raw,
		Upserts:  map[string][]persistence.Record{},
		Deletes:  map[string][]string{},
	}

	// Diff Jobs ("steps")
	beforeJobs := make(map[string]Job, len(before.Jobs))
	for _, job := range before.Jobs {
		beforeJobs[job.ID] = job
	}
	afterJobIDs := make(map[string]struct{}, len(s.data.Jobs))
	for _, job := range s.data.Jobs {
		afterJobIDs[job.ID] = struct{}{}
		prev, existed := beforeJobs[job.ID]
		if !existed || !jobEqual(prev, job) {
			payload, err := json.Marshal(job)
			if err != nil {
				return err
			}
			cs.Upserts["steps"] = append(cs.Upserts["steps"], persistence.Record{
				ID: job.ID, Parent: job.WorkflowID, Status: job.Status, Position: job.Position, Payload: payload,
			})
		}
		if old, ok := s.persisted[job.ID]; !ok || old != job.Status {
			cs.Events = append(cs.Events, persistence.Event{Subject: job.ID, Kind: job.Status})
		}
	}
	for id := range beforeJobs {
		if _, exists := afterJobIDs[id]; !exists {
			cs.Deletes["steps"] = append(cs.Deletes["steps"], id)
		}
	}

	// Diff Workflows
	beforeWorkflows := make(map[string]WorkflowDefinition, len(before.Workflows))
	for _, wf := range before.Workflows {
		beforeWorkflows[wf.ID] = wf
	}
	afterWorkflowIDs := make(map[string]struct{}, len(s.data.Workflows))
	for _, wf := range s.data.Workflows {
		afterWorkflowIDs[wf.ID] = struct{}{}
		prev, existed := beforeWorkflows[wf.ID]
		if !existed || !workflowDefEqual(prev, wf) {
			payload, err := json.Marshal(wf)
			if err != nil {
				return err
			}
			cs.Upserts["workflows"] = append(cs.Upserts["workflows"], persistence.Record{ID: wf.ID, Payload: payload})
		}
	}
	for id := range beforeWorkflows {
		if _, exists := afterWorkflowIDs[id]; !exists {
			cs.Deletes["workflows"] = append(cs.Deletes["workflows"], id)
		}
	}

	// Diff Runs
	beforeRuns := make(map[string]Run, len(before.Runs))
	for _, run := range before.Runs {
		beforeRuns[run.ID] = run
	}
	afterRunIDs := make(map[string]struct{}, len(s.data.Runs))
	for _, run := range s.data.Runs {
		afterRunIDs[run.ID] = struct{}{}
		prev, existed := beforeRuns[run.ID]
		if !existed || !runEqual(prev, run) {
			payload, err := json.Marshal(run)
			if err != nil {
				return err
			}
			cs.Upserts["runs"] = append(cs.Upserts["runs"], persistence.Record{ID: run.ID, Parent: run.WorkflowID, Payload: payload})
		}
	}
	for id := range beforeRuns {
		if _, exists := afterRunIDs[id]; !exists {
			cs.Deletes["runs"] = append(cs.Deletes["runs"], id)
		}
	}

	// Diff Attempts
	beforeAttempts := make(map[string]Attempt, len(before.Attempts))
	for _, att := range before.Attempts {
		beforeAttempts[att.ID] = att
	}
	afterAttemptIDs := make(map[string]struct{}, len(s.data.Attempts))
	for _, att := range s.data.Attempts {
		afterAttemptIDs[att.ID] = struct{}{}
		prev, existed := beforeAttempts[att.ID]
		if !existed || !attemptEqual(prev, att) {
			payload, err := json.Marshal(att)
			if err != nil {
				return err
			}
			cs.Upserts["attempts"] = append(cs.Upserts["attempts"], persistence.Record{ID: att.ID, Parent: att.StepID, Payload: payload})
		}
	}
	for id := range beforeAttempts {
		if _, exists := afterAttemptIDs[id]; !exists {
			cs.Deletes["attempts"] = append(cs.Deletes["attempts"], id)
		}
	}

	if err := s.db.Apply(cs); err != nil {
		s.recordSaveResult(err)
		return err
	}
	s.recordSaveResult(nil)
	s.boundHistoryLocked()
	s.persisted = make(map[string]string, len(s.data.Jobs))
	for _, job := range s.data.Jobs {
		s.persisted[job.ID] = job.Status
	}
	if len(cs.Events) > 0 {
		s.notifyEvents()
	}
	return nil
}

func sameIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameFileVersion(a, b *FileVersion) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Size == b.Size && a.IsDir == b.IsDir && sameTimePtr(a.ModTime, b.ModTime)
}

func jobEqual(a, b Job) bool {
	return a.ID == b.ID && a.Name == b.Name && a.IdempotencyKey == b.IdempotencyKey &&
		a.Operation == b.Operation && a.Position == b.Position && a.Origin == b.Origin &&
		a.WorkflowID == b.WorkflowID && a.WorkflowStep == b.WorkflowStep && a.WorkflowSize == b.WorkflowSize &&
		a.WorkflowTotalBytes == b.WorkflowTotalBytes && a.WorkflowInitialBytes == b.WorkflowInitialBytes &&
		a.ProofPath == b.ProofPath && a.ProofRoot == b.ProofRoot &&
		a.Source == b.Source && a.Destination == b.Destination &&
		a.Immutable == b.Immutable && a.ChunkSize == b.ChunkSize && a.BufferSize == b.BufferSize &&
		a.CPUParallelism == b.CPUParallelism && a.Transfers == b.Transfers && a.Checkers == b.Checkers &&
		a.Bandwidth == b.Bandwidth && a.Checksum == b.Checksum && a.CreateDirs == b.CreateDirs &&
		a.AllowDelete == b.AllowDelete && a.DryRun == b.DryRun && a.MaxDelete == b.MaxDelete &&
		a.Attempt == b.Attempt && a.VerificationMode == b.VerificationMode && a.Status == b.Status &&
		a.CreatedAt.Equal(b.CreatedAt) && sameTimePtr(a.NotBefore, b.NotBefore) &&
		sameTimePtr(a.StartedAt, b.StartedAt) && sameTimePtr(a.FinishedAt, b.FinishedAt) &&
		a.LastUpdatedAt.Equal(b.LastUpdatedAt) &&
		a.PID == b.PID && a.RCPort == b.RCPort && a.ProcessIdentity == b.ProcessIdentity &&
		a.LogPath == b.LogPath && a.Bytes == b.Bytes && a.TotalBytes == b.TotalBytes && a.Speed == b.Speed &&
		a.FilesDone == b.FilesDone && a.FilesTotal == b.FilesTotal &&
		a.ChecksDone == b.ChecksDone && a.ChecksTotal == b.ChecksTotal &&
		a.EngineErrors == b.EngineErrors && a.EngineListed == b.EngineListed &&
		a.EngineElapsed == b.EngineElapsed && a.EngineETA == b.EngineETA &&
		a.EngineFatalError == b.EngineFatalError && a.EngineRetryError == b.EngineRetryError &&
		a.EngineLastError == b.EngineLastError && a.Error == b.Error &&
		sameIntPtr(a.ExitCode, b.ExitCode) && sameFileVersion(a.FileVersion, b.FileVersion) &&
		slices.Equal(a.Includes, b.Includes) && slices.Equal(a.Files, b.Files) &&
		slices.Equal(a.Excludes, b.Excludes) && slices.Equal(a.CheckingFiles, b.CheckingFiles) &&
		slices.Equal(a.ActiveFiles, b.ActiveFiles)
}

func workflowDefEqual(a, b WorkflowDefinition) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Source == b.Source && a.Destination == b.Destination &&
		a.VerificationMode == b.VerificationMode && a.Settings == b.Settings &&
		a.CreatedAt.Equal(b.CreatedAt) && slices.Equal(a.Entries, b.Entries)
}

func runEqual(a, b Run) bool {
	return a.ID == b.ID && a.WorkflowID == b.WorkflowID && a.Name == b.Name && a.CreatedAt.Equal(b.CreatedAt)
}

func attemptEqual(a, b Attempt) bool {
	return a.ID == b.ID && a.StepID == b.StepID && a.Number == b.Number && a.Status == b.Status &&
		a.StartedAt.Equal(b.StartedAt) && sameTimePtr(a.FinishedAt, b.FinishedAt) &&
		a.Bytes == b.Bytes && a.Checks == b.Checks && a.Error == b.Error && a.LogPath == b.LogPath
}

func (s *Store) saveLocked() error {
	settings := s.data
	settings.Jobs, settings.Workflows, settings.Runs, settings.Attempts = nil, nil, nil, nil
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	records := map[string][]persistence.Record{}
	var events []persistence.Event
	for _, job := range s.data.Jobs {
		payload, _ := json.Marshal(job)
		records["steps"] = append(records["steps"], persistence.Record{ID: job.ID, Parent: job.WorkflowID,
			Status: job.Status, Position: job.Position, Payload: payload})
		if old, ok := s.persisted[job.ID]; !ok || old != job.Status {
			events = append(events, persistence.Event{Subject: job.ID, Kind: job.Status})
		}
	}
	for _, definition := range s.data.Workflows {
		payload, _ := json.Marshal(definition)
		records["workflows"] = append(records["workflows"], persistence.Record{ID: definition.ID, Payload: payload})
	}
	for _, run := range s.data.Runs {
		payload, _ := json.Marshal(run)
		records["runs"] = append(records["runs"], persistence.Record{ID: run.ID, Parent: run.WorkflowID, Payload: payload})
	}
	for _, attempt := range s.data.Attempts {
		payload, _ := json.Marshal(attempt)
		records["attempts"] = append(records["attempts"], persistence.Record{ID: attempt.ID, Parent: attempt.StepID, Payload: payload})
	}
	if err := s.db.Save(raw, records, events); err != nil {
		s.recordSaveResult(err)
		return err
	}
	s.recordSaveResult(nil)
	s.boundHistoryLocked()
	s.persisted = map[string]string{}
	for _, job := range s.data.Jobs {
		s.persisted[job.ID] = job.Status
	}
	if len(events) > 0 {
		s.notifyEvents()
	}
	return nil
}

func (s *Store) boundHistoryLocked() {
	active := func(status string) bool {
		return status == "handoff" || status == "running" || status == "pending" || status == "paused" || status == "interrupted"
	}
	keepRuns := map[string]bool{}
	for _, job := range s.data.Jobs {
		if active(job.Status) && job.WorkflowID != "" {
			keepRuns[job.WorkflowID] = true
		}
	}
	for i := max(0, len(s.data.Runs)-200); i < len(s.data.Runs); i++ {
		keepRuns[s.data.Runs[i].ID] = true
	}
	runs := s.data.Runs[:0]
	for _, run := range s.data.Runs {
		if keepRuns[run.ID] {
			runs = append(runs, run)
		} else {
			s.db.Forget("runs", run.ID)
		}
	}
	clear(s.data.Runs[len(runs):])
	s.data.Runs = runs
	keepSteps := map[string]bool{}
	recent := 0
	for i := len(s.data.Jobs) - 1; i >= 0; i-- {
		job := s.data.Jobs[i]
		keep := active(job.Status) || keepRuns[job.WorkflowID]
		if job.WorkflowID == "" && !active(job.Status) && recent < 500 {
			recent++
			keep = true
		}
		if keep {
			keepSteps[job.ID] = true
		}
	}
	jobs := s.data.Jobs[:0]
	for _, job := range s.data.Jobs {
		if keepSteps[job.ID] {
			jobs = append(jobs, job)
		} else {
			s.db.Forget("steps", job.ID)
		}
	}
	clear(s.data.Jobs[len(jobs):])
	s.data.Jobs = jobs
	attempts := s.data.Attempts[:0]
	for _, attempt := range s.data.Attempts {
		if keepSteps[attempt.StepID] {
			attempts = append(attempts, attempt)
		} else {
			s.db.Forget("attempts", attempt.ID)
		}
	}
	clear(s.data.Attempts[len(attempts):])
	s.data.Attempts = attempts
}

func (s *Store) RestoreRun(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, run := range s.data.Runs {
		if run.ID == id {
			return nil
		}
	}
	records, err := s.db.RunRecords(id)
	if err != nil {
		return err
	}
	var run Run
	if len(records["runs"]) == 0 {
		return fmt.Errorf("run not found")
	}
	if err := json.Unmarshal(records["runs"][0], &run); err != nil {
		return err
	}
	var jobs []Job
	var attempts []Attempt
	raw, _ := json.Marshal(records["steps"])
	if err := json.Unmarshal(raw, &jobs); err != nil {
		return err
	}
	raw, _ = json.Marshal(records["attempts"])
	if err := json.Unmarshal(raw, &attempts); err != nil {
		return err
	}
	s.data.Runs = append(s.data.Runs, run)
	s.db.Remember("runs", run.ID, records["runs"][0])
	s.data.Jobs = append(s.data.Jobs, jobs...)
	for i, job := range jobs {
		s.persisted[job.ID] = job.Status
		if i < len(records["steps"]) {
			s.db.Remember("steps", job.ID, records["steps"][i])
		}
	}
	s.data.Attempts = append(s.data.Attempts, attempts...)
	for i, attempt := range attempts {
		if i < len(records["attempts"]) {
			s.db.Remember("attempts", attempt.ID, records["attempts"][i])
		}
	}
	return nil
}

func (s *Store) recordAttemptLocked(job Job) {
	if job.Attempt == 0 || job.StartedAt == nil {
		return
	}
	attempt := attemptForJob(job)
	for i := range s.data.Attempts {
		if s.data.Attempts[i].ID == attempt.ID {
			s.data.Attempts[i] = attempt
			return
		}
	}
	s.data.Attempts = append(s.data.Attempts, attempt)
}
