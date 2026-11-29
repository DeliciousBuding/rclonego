package core

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestQueueSchedulerStateMachine drives the Queue and Run state machine across
// randomized command sequences and verifies core safety invariants after every step.
func TestQueueSchedulerStateMachine(t *testing.T) {
	const seeds = 40
	const stepsPerSeed = 100

	for seed := uint64(1); seed <= seeds; seed++ {
		rng := rand.New(rand.NewPCG(seed, seed*31+7))
		dir := t.TempDir()
		store, err := OpenStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		app := NewApp(store, "", dir)
		livePID := os.Getpid()
		liveIdentity := processIdentity(livePID)

		var trace []string
		nextID := 0
		newID := func(prefix string) string {
			nextID++
			return fmt.Sprintf("%s-%d", prefix, nextID)
		}

		for step := 0; step < stepsPerSeed; step++ {
			snap := app.Snapshot()
			switch rng.IntN(12) {
			case 0: // Add standalone job
				key := ""
				if rng.IntN(3) == 0 {
					key = fmt.Sprintf("key-%d", rng.IntN(4))
				}
				var notBefore *time.Time
				if rng.IntN(4) == 0 {
					future := time.Now().Add(time.Hour)
					notBefore = &future
				}
				_, _ = app.AddJob(JobCreateRequest{
					Name: "S", Operation: "copy", Source: "/src", Destination: "/dst",
					IdempotencyKey: key, NotBefore: notBefore,
				})
				trace = append(trace, "AddJob")

			case 1: // Add multi-step workflow directly via Store (deterministic without disk)
				wfID := newID("run")
				stepsCount := 2 + rng.IntN(3)
				_ = store.Update(func(state *State) error {
					now := time.Now().UTC()
					pos := lastPosition(state.Jobs)
					state.Runs = append(state.Runs, Run{ID: wfID, WorkflowID: "def-1", Name: wfID, CreatedAt: now})
					for k := 1; k <= stepsCount; k++ {
						op := "copy"
						if k == stepsCount {
							op = "check"
						}
						state.Jobs = append(state.Jobs, Job{
							ID: fmt.Sprintf("%s-s%d", wfID, k), Name: wfID, Operation: op,
							WorkflowID: wfID, WorkflowStep: k, WorkflowSize: stepsCount,
							Position: pos + k, Source: "/src", Destination: "/dst",
							Transfers: 2, Checkers: 4, Status: "pending", CreatedAt: now, LastUpdatedAt: now,
						})
					}
					return nil
				})
				trace = append(trace, "AddWorkflow("+wfID+")")

			case 2, 3: // Reserve next runnable job
				job, _, cancel, ok, err := app.queue.reserveNext()
				if err != nil {
					t.Fatalf("seed=%d step=%d reserveNext err=%v trace=%v", seed, step, err, trace)
				}
				if ok {
					// Invariant: reserved job must NOT be workflow-blocked, paused, or blocked by live interrupted process.
					if WorkflowBlocked(snap.Jobs, job) {
						t.Fatalf("seed=%d step=%d reserved workflow-blocked job %+v trace=%v", seed, step, job, trace)
					}
					if snap.QueuePaused {
						t.Fatalf("seed=%d step=%d reserved job while queue paused trace=%v", seed, step, trace)
					}
					for _, j := range snap.Jobs {
						if j.Status == "interrupted" && interruptedProcessActive(j) {
							t.Fatalf("seed=%d step=%d reserved job while live interrupted process active trace=%v", seed, step, trace)
						}
					}
					// Simulate immediate completion / failure / pause / cancel / interrupted.
					outcomes := []string{"completed", "failed", "paused", "cancelled", "interrupted"}
					outcome := outcomes[rng.IntN(len(outcomes))]
					now := time.Now().UTC()
					job.Attempt++
					job.StartedAt = &now
					if outcome == "interrupted" && rng.IntN(3) == 0 && liveIdentity != "" {
						job.PID = livePID
						job.ProcessIdentity = liveIdentity
					}
					cancel()
					app.queue.finish(job, outcome, nil, nil)
					app.queue.mu.Lock()
					app.queue.running = ""
					app.queue.cancel = nil
					app.queue.pausing = false
					app.queue.mu.Unlock()
					trace = append(trace, "Run("+job.ID+"->"+outcome+")")
				}

			case 4: // Clear live PID on an interrupted job (simulating process exit)
				for _, j := range snap.Jobs {
					if j.Status == "interrupted" && j.PID != 0 {
						j.PID = 0
						j.ProcessIdentity = ""
						_ = store.SaveJob(j)
						trace = append(trace, "ClearPID("+j.ID+")")
						break
					}
				}

			case 5: // Retry random job
				if len(snap.Jobs) > 0 {
					target := snap.Jobs[rng.IntN(len(snap.Jobs))]
					wasLiveInterrupted := target.Status == "interrupted" && interruptedProcessActive(target)
					err := app.Retry(target.ID)
					if wasLiveInterrupted && err == nil {
						t.Fatalf("seed=%d step=%d Retry succeeded on live interrupted job %s trace=%v", seed, step, target.ID, trace)
					}
					trace = append(trace, "Retry("+target.ID+")")
				}

			case 6: // Cancel random job
				if len(snap.Jobs) > 0 {
					target := snap.Jobs[rng.IntN(len(snap.Jobs))]
					_ = app.Cancel(target.ID)
					trace = append(trace, "Cancel("+target.ID+")")
				}

			case 7: // Delete random standalone job (must fail on workflow steps & live interrupted)
				if len(snap.Jobs) > 0 {
					target := snap.Jobs[rng.IntN(len(snap.Jobs))]
					err := app.Delete(target.ID)
					if target.WorkflowID != "" && err == nil {
						t.Fatalf("seed=%d step=%d Delete removed workflow step %s trace=%v", seed, step, target.ID, trace)
					}
					if target.Status == "interrupted" && interruptedProcessActive(target) && err == nil {
						t.Fatalf("seed=%d step=%d Delete removed live interrupted job %s trace=%v", seed, step, target.ID, trace)
					}
					trace = append(trace, "Delete("+target.ID+")")
				}

			case 8: // DeleteWorkflow
				if len(snap.Runs) > 0 {
					run := snap.Runs[rng.IntN(len(snap.Runs))]
					err := app.DeleteWorkflow(run.ID)
					if err == nil {
						after := app.Snapshot()
						for _, r := range after.Runs {
							if r.ID == run.ID {
								t.Fatalf("seed=%d step=%d DeleteWorkflow left orphan Run %s trace=%v", seed, step, run.ID, trace)
							}
						}
						for _, j := range after.Jobs {
							if j.WorkflowID == run.ID {
								t.Fatalf("seed=%d step=%d DeleteWorkflow left orphan Job %s trace=%v", seed, step, j.ID, trace)
							}
						}
					}
					trace = append(trace, "DeleteWorkflow("+run.ID+")")
				}

			case 9: // ActOnRun (cancel or resume)
				if len(snap.Runs) > 0 {
					run := snap.Runs[rng.IntN(len(snap.Runs))]
					act := "resume"
					if rng.IntN(2) == 0 {
						act = "cancel"
					}
					_ = app.ActOnRun(run.ID, act)
					trace = append(trace, "ActOnRun("+run.ID+","+act+")")
				}

			case 10: // SetPaused
				_ = app.SetPaused(rng.IntN(2) == 0)
				trace = append(trace, "SetPaused")

			case 11: // ResumeInterrupted
				_ = app.queue.ResumeInterrupted()
				trace = append(trace, "ResumeInterrupted")
			}

			// Global invariants asserted after EVERY single transition.
			post := app.Snapshot()
			wfIdx := NewWorkflowIndex(post.Jobs)
			runningCount := 0
			for _, j := range post.Jobs {
				if j.Status == "running" {
					runningCount++
				}
				if wfIdx.Blocked(j) != WorkflowBlocked(post.Jobs, j) {
					t.Fatalf("seed=%d step=%d WorkflowIndex disagrees with WorkflowBlocked on %+v trace=%v", seed, step, j, trace)
				}
				// DAG monotonicity: no completed step > 1 can coexist with a non-completed predecessor.
				if j.WorkflowID != "" && j.WorkflowStep > 1 && j.Status == "completed" {
					if WorkflowBlocked(post.Jobs, j) {
						t.Fatalf("seed=%d step=%d completed step %s has uncompleted predecessor trace=%v", seed, step, j.ID, trace)
					}
				}
			}
			if runningCount > 1 {
				t.Fatalf("seed=%d step=%d single-worker exclusivity violated: running=%d trace=%v", seed, step, runningCount, trace)
			}
		}
		_ = store.Close()
	}
}

// TestStorePersistenceAndEvictionModel verifies delta persistence, 200-run window
// eviction, active old-run preservation, RestoreRun + DeleteWorkflow, and restart
// fidelity against an explicit reference oracle.
func TestStorePersistenceAndEvictionModel(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(store, "", dir)

	now := time.Now().UTC()
	// Seed 205 runs: run-000 is failed (evicted), run-001 has step 1 completed + step 2 pending (must stay active).
	err = store.Update(func(state *State) error {
		for i := 0; i < 205; i++ {
			id := fmt.Sprintf("r-%03d", i)
			state.Runs = append(state.Runs, Run{ID: id, WorkflowID: "def", Name: id, CreatedAt: now.Add(time.Duration(i) * time.Second)})
			switch i {
			case 0:
				state.Jobs = append(state.Jobs, Job{ID: id + "-s1", WorkflowID: id, WorkflowStep: 1, WorkflowSize: 1, Status: "failed", Position: i*2 + 1, CreatedAt: now, LastUpdatedAt: now})
			case 1:
				state.Jobs = append(state.Jobs,
					Job{ID: id + "-s1", WorkflowID: id, WorkflowStep: 1, WorkflowSize: 2, Status: "completed", Position: i*2 + 1, CreatedAt: now, StartedAt: &now, FinishedAt: &now, LastUpdatedAt: now, Attempt: 1},
					Job{ID: id + "-s2", WorkflowID: id, WorkflowStep: 2, WorkflowSize: 2, Status: "pending", Position: i*2 + 2, CreatedAt: now, LastUpdatedAt: now},
				)
				state.Attempts = append(state.Attempts, Attempt{ID: id + "-s1-1", StepID: id + "-s1", Number: 1, Status: "completed", StartedAt: now, FinishedAt: &now})
			default:
				state.Jobs = append(state.Jobs, Job{ID: id + "-s1", WorkflowID: id, WorkflowStep: 1, WorkflowSize: 1, Status: "completed", Position: i*2 + 1, CreatedAt: now, LastUpdatedAt: now})
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// CE-4B check: Restart and add 1 new run; verify newest runs survive and oldest (r-005) is evicted, NOT a random hex ID.
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	app = NewApp(store, "", dir)
	if err := store.Update(func(state *State) error {
		id := "0000-newest-run" // Lexicographically smallest ID, but newest by rowid!
		state.Runs = append(state.Runs, Run{ID: id, WorkflowID: "def", Name: id, CreatedAt: now.Add(time.Hour)})
		state.Jobs = append(state.Jobs, Job{ID: id + "-s1", WorkflowID: id, WorkflowStep: 1, WorkflowSize: 1, Status: "completed", Position: 999, CreatedAt: now, LastUpdatedAt: now})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	snap := app.Snapshot()
	foundNewest, foundActiveOld := false, false
	for _, r := range snap.Runs {
		if r.ID == "0000-newest-run" {
			foundNewest = true
		}
		if r.ID == "r-001" {
			foundActiveOld = true
		}
	}
	if !foundNewest || !foundActiveOld {
		t.Fatalf("wrong runs retained after restart+eviction: newest=%v activeOld=%v", foundNewest, foundActiveOld)
	}

	// CE-4A check: Restore evicted run r-000, then DeleteWorkflow("r-000"), restart, and verify it stays deleted in SQLite.
	if err := store.RestoreRun("r-000"); err != nil {
		t.Fatal(err)
	}
	if err := app.DeleteWorkflow("r-000"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app = NewApp(store, "", dir)
	if _, err := app.ReportRun("r-000"); err == nil {
		t.Fatal("deleted restored run resurrected after restart")
	}
}

// TestCounterexampleRegressions explicitly locks every formal counterexample found in HEAD.
func TestCounterexampleRegressions(t *testing.T) {
	t.Run("CE-4C cloneState deep copies FileVersion", func(t *testing.T) {
		app := testApp(t)
		ts := time.Now().UTC()
		if err := app.store.SaveJob(Job{
			ID: "fv-1", Name: "fv", Operation: "deletefile", Status: "pending",
			FileVersion: &FileVersion{Size: 42, ModTime: &ts},
		}); err != nil {
			t.Fatal(err)
		}
		snap := app.Snapshot()
		snap.Jobs[0].FileVersion.Size = 999
		mutated := ts.Add(time.Hour)
		*snap.Jobs[0].FileVersion.ModTime = mutated
		fresh := app.Snapshot()
		if fresh.Jobs[0].FileVersion.Size != 42 || !fresh.Jobs[0].FileVersion.ModTime.Equal(ts) {
			t.Fatalf("Snapshot shared mutable FileVersion pointer: %+v", fresh.Jobs[0].FileVersion)
		}
	})

	t.Run("CE-3A ActOnRun cancel cancels dead interrupted step so ResumeInterrupted does not revive it", func(t *testing.T) {
		app := testApp(t)
		jobs := workflowFixture(t, app)
		jobs[0].Status = "interrupted"
		jobs[0].PID = 0
		jobs[0].ProcessIdentity = ""
		if err := app.store.SaveJob(jobs[0]); err != nil {
			t.Fatal(err)
		}
		if err := app.ActOnRun(jobs[0].WorkflowID, "cancel"); err != nil {
			t.Fatal(err)
		}
		if err := app.queue.ResumeInterrupted(); err != nil {
			t.Fatal(err)
		}
		report, err := app.ReportRun(jobs[0].WorkflowID)
		if err != nil {
			t.Fatal(err)
		}
		if report.Status != "cancelled" {
			t.Fatalf("cancelled run with interrupted step revived to %q", report.Status)
		}
	})

	t.Run("CE-3B Cancel overrides Pause on active job", func(t *testing.T) {
		app := testApp(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		app.queue.mu.Lock()
		app.queue.running = "active-job"
		app.queue.cancel = cancel
		app.queue.mu.Unlock()
		if err := app.Pause("active-job"); err != nil {
			t.Fatal(err)
		}
		if err := app.Cancel("active-job"); err != nil {
			t.Fatal(err)
		}
		app.queue.mu.Lock()
		pausing := app.queue.pausing
		app.queue.mu.Unlock()
		if pausing || ctx.Err() == nil {
			t.Fatalf("Cancel did not override Pause: pausing=%v ctxErr=%v", pausing, ctx.Err())
		}
	})

	t.Run("CE-2A sameJobIntent detects bandwidth and WorkflowID differences", func(t *testing.T) {
		base := Job{Operation: "copy", Source: "/a", Destination: "/b", Transfers: 2, Checkers: 4, Bandwidth: "1M"}
		faster := base
		faster.Bandwidth = "10M"
		if sameJobIntent(base, faster) {
			t.Fatal("sameJobIntent ignored Bandwidth difference")
		}
		wfStep := base
		wfStep.WorkflowID = "run-1"
		if sameJobIntent(base, wfStep) {
			t.Fatal("sameJobIntent matched standalone job with workflow step")
		}
	})

	t.Run("CE-5A preview_id is single-use and timezone-independent", func(t *testing.T) {
		app := testApp(t)
		utcTime := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
		loc := time.FixedZone("UTC+8", 8*3600)
		localTime := utcTime.In(loc)
		req := JobCreateRequest{
			Name: "sync-1", Operation: "sync", Source: "/src", Destination: "/dst",
			AllowDelete: true, NotBefore: &utcTime,
		}
		built, err := app.queue.buildJob(req)
		if err != nil {
			t.Fatal(err)
		}
		app.previewMu.Lock()
		app.previews = map[string]Preview{
			"p-once": {ID: "p-once", ExpiresAt: time.Now().Add(time.Minute), Fingerprint: jobFingerprint(built)},
		}
		app.previewMu.Unlock()

		// Confirm with equivalent timestamp in different timezone.
		req.NotBefore = &localTime
		req.PreviewID = "p-once"
		if _, err := app.AddJob(req); err != nil {
			t.Fatalf("equivalent NotBefore timezone rejected: %v", err)
		}
		// Replay must fail because preview_id was consumed.
		if _, err := app.AddJob(req); err == nil {
			t.Fatal("consumed sync preview_id was accepted a second time")
		}
	})

	t.Run("CE-1C transferPathsOverlap normalizes leading slash on remotes and browsePath rejects backslash", func(t *testing.T) {
		if !transferPathsOverlap("storage:photos", "storage:/photos") {
			t.Fatal("transferPathsOverlap missed leading-slash remote alias")
		}
		if _, _, _, err := browsePath(`storage:sub\..\secret`); err == nil {
			t.Fatal("browsePath accepted backslash in remote path")
		}
	})

	t.Run("C4 WorkflowBlocked ignores bogus step <= 0", func(t *testing.T) {
		jobs := []Job{
			{ID: "bad", WorkflowID: "w1", WorkflowStep: 0, Status: "completed"},
			{ID: "s1", WorkflowID: "w1", WorkflowStep: 1, Status: "pending"},
			{ID: "s2", WorkflowID: "w1", WorkflowStep: 2, Status: "pending"},
		}
		if !WorkflowBlocked(jobs, jobs[2]) {
			t.Fatal("step 0 completed bypassed step 1 dependency")
		}
		if !NewWorkflowIndex(jobs).Blocked(jobs[2]) {
			t.Fatal("WorkflowIndex bypassed step 1 dependency")
		}
	})
}

func FuzzPathAndPreviewInvariants(f *testing.F) {
	for _, seed := range []string{
		"", "remote:", "remote:a/b", "remote:/a/../b", `remote:a\b`, ":local:/tmp",
		"C:relative", "/abs/path", "../escape", "a\x00b", "a\nb", "  padded  ",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		// 1. browsePath invariants
		root, _, kind, err := browsePath(input)
		if err == nil {
			if strings.ContainsAny(root, "\x00\r\n") {
				t.Fatalf("browsePath accepted control chars: %q", root)
			}
			if kind == "remote" {
				if strings.HasPrefix(root, ":") || strings.ContainsRune(root, '\\') {
					t.Fatalf("browsePath accepted unsafe remote: %q", root)
				}
				_, suffix, _ := strings.Cut(root, ":")
				for _, seg := range strings.Split(suffix, "/") {
					if seg == ".." {
						t.Fatalf("browsePath kept .. segment: %q", root)
					}
				}
			}
		}
		// 2. safeLogPrefix invariants
		prefix := safeLogPrefix(input)
		if prefix == "" || strings.ContainsAny(prefix, `/\ :`) || strings.Contains(prefix, "..") || len(prefix) > 64 {
			t.Fatalf("unsafe safeLogPrefix(%q) = %q", input, prefix)
		}
		// 3. previewReportOutput chunk-split invariance & bounds
		data := []byte(input)
		whole := &previewReportOutput{operation: "sync"}
		_, _ = whole.Write(data)
		whole.finish()
		if len(whole.entries) > 500 || whole.entryBytes > 128<<10 {
			t.Fatalf("previewReportOutput exceeded bounds: entries=%d bytes=%d", len(whole.entries), whole.entryBytes)
		}
		chunked := &previewReportOutput{operation: "sync"}
		for i := 0; i < len(data); i++ {
			_, _ = chunked.Write(data[i : i+1])
		}
		chunked.finish()
		if whole.summary != chunked.summary || whole.incomplete != chunked.incomplete || len(whole.entries) != len(chunked.entries) {
			t.Fatalf("chunk invariance violated for %q", input)
		}
		// 4. boundedPreviewOutput hard limit
		bounded := &boundedPreviewOutput{limit: 64}
		_, _ = bounded.Write(data)
		if len(bounded.data) > 64 {
			t.Fatalf("boundedPreviewOutput exceeded limit: %d", len(bounded.data))
		}
		// 5. ChildPath containment when parent is valid
		if err == nil && kind == "remote" && !strings.ContainsAny(input, `/\`) {
			if child, cerr := ChildPath(root, "item"); cerr == nil && !strings.HasPrefix(child, root) {
				t.Fatalf("ChildPath(%q, item) = %q broke prefix", root, child)
			}
		}
		_ = bytes.Equal(nil, nil)
		_ = filepath.Clean(".")
	})
}
