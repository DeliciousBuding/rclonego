package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DeliciousBuding/rclonego/internal/engine"
	"github.com/DeliciousBuding/rclonego/internal/persistence"
)

// App owns the state and scheduler shared by every user interface.
type App struct {
	store       *Store
	queue       *Queue
	rclone      RcloneClient
	dataDir     string
	runtime     *Runtime
	engineMu    sync.RWMutex
	engines     *engine.Manager
	configMu    sync.Mutex
	accountsMu  sync.Mutex
	accounts    map[string]*accountSession
	previewMu   sync.Mutex
	previews    map[string]Preview
	mountMu     sync.Mutex
	automations *automationService
	handoffMu   sync.Mutex
}

func NewApp(store *Store, rclonePath, dataDir string) *App {
	app := &App{store: store, rclone: RcloneClient{Path: rclonePath, ConfigPath: filepath.Join(dataDir, "rclone.conf")}, dataDir: dataDir,
		engines: &engine.Manager{Dir: filepath.Join(dataDir, "engines")}}
	app.queue = NewQueue(store, rclonePath, dataDir)
	app.queue.setEngine(app.rclone)
	app.runtime = newRuntime(store, app.rclone)
	app.queue.blocked = app.dispatchBlocked
	app.runtime.beforeRefresh = app.refreshHandoff
	app.automations = newAutomationService(app)
	return app
}

func (a *App) Start() {
	a.runtime.Start()
	if err := a.queue.ResumeInterrupted(); err != nil {
		a.queue.storageFailure(err, nil)
	}
	a.queue.Start()
	a.startAutomations()
}

func (a *App) Close() {
	a.accountsMu.Lock()
	ids := make([]string, 0, len(a.accounts))
	for id := range a.accounts {
		ids = append(ids, id)
	}
	a.accountsMu.Unlock()
	for _, id := range ids {
		_ = a.CancelAccount(id)
	}
	a.stopAutomations()
	a.queue.Close()
	a.runtime.Close()
}

func (a *App) Snapshot() State { return a.store.Snapshot() }
func (a *App) RuntimeSnapshot() RuntimeSnapshot {
	snapshot := a.runtime.Snapshot()
	snapshot.Health = a.Health()
	if !snapshot.Health.Ready {
		snapshot.QueueBlockReason = snapshot.Health.Message
	}
	return snapshot
}
func (a *App) RefreshRuntime() { a.runtime.Refresh() }
func (a *App) UpdateState(fn func(*State) error) error {
	return a.store.Update(fn)
}
func (a *App) JobByKey(key string) (Job, error) {
	return a.store.JobByKey(strings.TrimSpace(key))
}

func (a *App) SubscribeEvents() (<-chan struct{}, func()) { return a.store.SubscribeEvents() }
func (a *App) AddJob(request JobCreateRequest) (Job, error) {
	return a.AddJobAuthorized(request, nil)
}

// AddJobAuthorized enforces an optional scope check inside queue.addMu so
// delegated idempotency lookups cannot race with concurrent owner submissions.
func (a *App) AddJobAuthorized(request JobCreateRequest, allowExisting func(Job) error) (Job, error) {
	request.IdempotencyKey = strings.TrimSpace(request.IdempotencyKey)
	a.queue.addMu.Lock()
	defer a.queue.addMu.Unlock()
	if request.WorkflowID != "" || request.ProofPath != "" || request.ProofRoot != "" {
		return Job{}, errors.New("use the workflow endpoint for dependent tasks and exclusion proofs")
	}
	job, err := a.queue.buildJob(request)
	if err != nil {
		return Job{}, err
	}
	if request.IdempotencyKey != "" {
		existing, err := a.store.JobByKey(request.IdempotencyKey)
		if err != nil {
			return Job{}, err
		}
		if existing.ID != "" {
			if allowExisting != nil {
				if err := allowExisting(existing); err != nil {
					return Job{}, err
				}
			}
			if !sameJobIntent(existing, job) {
				return Job{}, ErrIdempotencyConflict
			}
			return existing, nil
		}
	}
	if err := a.confirmPreviewJob(job, request.PreviewID); err != nil {
		return Job{}, err
	}
	queued, err := a.queue.enqueueBuiltLocked(job)
	if err != nil {
		return Job{}, err
	}
	a.consumePreviewJob(job, request.PreviewID)
	return queued, nil
}

func (a *App) AddWorkflow(request WorkflowRequest) ([]Job, error) {
	return a.queue.AddWorkflow(request)
}
func (a *App) UpdateParameters(id string, request JobUpdateRequest) error {
	return a.queue.UpdateParameters(id, request)
}
func (a *App) Retry(id string) error           { return a.queue.Retry(id) }
func (a *App) Cancel(id string) error          { return a.queue.Cancel(id) }
func (a *App) Pause(id string) error           { return a.queue.Pause(id) }
func (a *App) Delete(id string) error          { return a.queue.Delete(id) }
func (a *App) DeleteWorkflow(id string) error  { return a.queue.DeleteWorkflow(id) }
func (a *App) Move(id string, delta int) error { return a.queue.Move(id, delta) }
func (a *App) SetPaused(paused bool) error     { return a.queue.SetPaused(paused) }
func (a *App) Wake()                           { a.queue.Wake() }
func (a *App) Health() ServiceHealth           { return a.queue.Health() }
func (a *App) Recover() error                  { return a.queue.Recover() }
func (a *App) CleanupLogs() error {
	err := a.queue.CleanupLogs()
	a.queue.mu.Lock()
	a.queue.cleanupError = err
	a.queue.cleanupAt = time.Now()
	a.queue.mu.Unlock()
	return err
}
func (a *App) Events(after int64, limit int) ([]persistence.Event, error) {
	return a.store.Events(after, limit)
}
func (a *App) JobLog(id string, limit int64) (string, error) {
	return a.queue.JobLog(id, limit)
}
func (a *App) Remotes(ctx context.Context) ([]RemoteInfo, error) {
	return a.EngineClient().Remotes(ctx)
}
func (a *App) InspectMounts(ctx context.Context) ([]MountView, error) {
	state := a.store.Snapshot()
	mounts, err := inspectMounts(ctx, state.Mounts)
	if err != nil {
		return mounts, err
	}
	annotateMountOwnership(mounts, state)
	return mounts, nil
}
func (a *App) StartMount(ctx context.Context, cfg MountConfig) (int, error) {
	a.mountMu.Lock()
	defer a.mountMu.Unlock()
	client := a.EngineClient()
	pid, err := startMount(ctx, client, a.dataDir, cfg)
	if err != nil {
		return pid, err
	}
	identity := processIdentity(pid)
	return pid, a.saveMountOwner(cfg, pid, identity, func() error {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return stopMount(cleanupCtx, cfg, pid, client.RCToken)
	})
}

func (a *App) saveMountOwner(cfg MountConfig, pid int, identity string, compensate func() error) error {
	var err error
	if identity == "" {
		err = errors.New("mount process identity is unavailable")
	} else {
		err = a.store.UpdateSettings(func(state *State) error {
			if state.OwnedMounts == nil {
				state.OwnedMounts = map[string]int{}
			}
			state.OwnedMounts[cfg.ID] = pid
			if state.MountIdentities == nil {
				state.MountIdentities = map[string]string{}
			}
			state.MountIdentities[cfg.ID] = identity
			return nil
		})
	}
	if err == nil {
		return nil
	}
	if cleanupErr := compensate(); cleanupErr != nil {
		return fmt.Errorf("mount ownership was not saved and cleanup failed: %w", errors.Join(err, cleanupErr))
	}
	return fmt.Errorf("mount stopped because ownership could not be saved: %w", err)
}
func (a *App) StopMount(ctx context.Context, cfg MountConfig) error {
	a.mountMu.Lock()
	defer a.mountMu.Unlock()
	state := a.Snapshot()
	pid := state.OwnedMounts[cfg.ID]
	if pid == 0 {
		return errors.New("this instance does not own the mount")
	}
	if recorded := state.MountIdentities[cfg.ID]; recorded == "" || recorded != processIdentity(pid) {
		return errors.New("mount process identity changed or is unavailable; refusing to stop another process")
	}
	if err := stopMount(ctx, cfg, pid, a.EngineClient().RCToken); err != nil {
		return err
	}
	return a.store.Update(func(state *State) error {
		delete(state.OwnedMounts, cfg.ID)
		delete(state.MountIdentities, cfg.ID)
		return nil
	})
}
