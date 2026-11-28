package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSyncPreviewEnforcesNormalizedOperationAndMatchesBuiltJob(t *testing.T) {
	app := testApp(t)
	_, err := app.AddJob(JobCreateRequest{
		Name:        "whitespace sync",
		Operation:   " sync ",
		Source:      "src",
		Destination: "dst",
		AllowDelete: true,
	})
	if err == nil || !strings.Contains(err.Error(), "preview_id") {
		t.Fatalf("whitespace-padded sync bypassed preview check: %v", err)
	}
}

func TestIdempotencyConflictRejectsDifferentIntent(t *testing.T) {
	app := testApp(t)
	first, err := app.AddJob(JobCreateRequest{
		Name: "copy-a", Operation: "copy", Source: "src-a", Destination: "dst-a", IdempotencyKey: "k-conflict",
	})
	if err != nil {
		t.Fatal(err)
	}
	same, err := app.AddJob(JobCreateRequest{
		Name: "copy-a-retry", Operation: "copy", Source: "src-a", Destination: "dst-a", IdempotencyKey: "k-conflict",
	})
	if err != nil || same.ID != first.ID {
		t.Fatalf("identical intent should return existing job: %+v %v", same, err)
	}
	if _, err := app.AddJob(JobCreateRequest{
		Name: "copy-b", Operation: "copy", Source: "src-b", Destination: "dst-b", IdempotencyKey: "k-conflict",
	}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("different intent with reused idempotency key should fail with ErrIdempotencyConflict, got %v", err)
	}
}

func TestLiveInterruptedProcessBlocksOtherPendingDispatchAndManualRetry(t *testing.T) {
	identity := processIdentity(os.Getpid())
	if identity == "" {
		t.Fatal("current process identity unavailable")
	}
	app := testApp(t)
	interrupted, err := app.AddJob(JobCreateRequest{Name: "old", Operation: "copy", Source: "s1", Destination: "d1"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := app.AddJob(JobCreateRequest{Name: "other", Operation: "copy", Source: "s2", Destination: "d2"})
	if err != nil {
		t.Fatal(err)
	}
	interrupted.Status, interrupted.PID, interrupted.ProcessIdentity = "interrupted", os.Getpid(), identity
	if err := app.store.SaveJob(interrupted); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok, err := app.queue.reserveNext(); err != nil || ok {
		t.Fatalf("queue reserved another pending job while previous process is active: ok=%v err=%v", ok, err)
	}
	if err := app.Retry(interrupted.ID); err == nil {
		t.Fatal("manual Retry cleared live interrupted process evidence")
	}
	got := app.Snapshot().Jobs
	for _, job := range got {
		if job.ID == interrupted.ID && (job.PID != os.Getpid() || job.ProcessIdentity != identity) {
			t.Fatalf("process evidence was lost: %+v", job)
		}
		if job.ID == other.ID && job.Status != "pending" {
			t.Fatalf("other pending job should remain pending: %+v", job)
		}
	}
}

func TestExternalRCDoesNotReceivePrivateRCToken(t *testing.T) {
	var seenStatsAuth, seenBWAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/core/stats":
			seenStatsAuth = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(RCStats{})
		case "/core/bwlimit":
			seenBWAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	app := testApp(t)
	app.ConfigureEngine(filepath.Join(app.dataDir, "rclone.conf"), strings.Repeat("s", 64))
	if err := app.UpdateState(func(state *State) error {
		state.ExternalTransfers = []ExternalTransfer{{ID: "ext-1", Name: "External", RCPort: port}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app.runtime.refresh(context.Background())
	if err := app.SetBandwidth(context.Background(), "ext-1", "2M"); err != nil {
		t.Fatal(err)
	}
	if seenStatsAuth != "" || seenBWAuth != "" {
		t.Fatalf("private RC token leaked to external RC endpoint: stats=%q bw=%q", seenStatsAuth, seenBWAuth)
	}
}

func TestActiveOldRunRetainsCompletedPredecessorAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Update(func(state *State) error {
		state.Runs = append(state.Runs, Run{ID: "run-active-old", Name: "Old active", CreatedAt: time.Now().UTC()})
		now := time.Now().UTC()
		state.Jobs = append(state.Jobs,
			Job{ID: "old-step-1", WorkflowID: "run-active-old", WorkflowStep: 1, WorkflowSize: 2, Operation: "copy", Status: "completed", Position: 1, StartedAt: &now, FinishedAt: &now},
			Job{ID: "old-step-2", WorkflowID: "run-active-old", WorkflowStep: 2, WorkflowSize: 2, Operation: "check", Status: "pending", Position: 2},
		)
		state.Attempts = append(state.Attempts, Attempt{ID: "old-step-1-1", StepID: "old-step-1", Number: 1, Status: "completed", StartedAt: now, FinishedAt: &now})
		for i := 0; i < 205; i++ {
			id := "newer-run-" + strconv.Itoa(i)
			state.Runs = append(state.Runs, Run{ID: id, Name: id, CreatedAt: time.Now().UTC()})
			state.Jobs = append(state.Jobs, Job{ID: id + "-step", WorkflowID: id, WorkflowStep: 1, WorkflowSize: 1, Operation: "copy", Status: "completed", Position: i + 3})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	app := NewApp(reopened, "", dir)
	report, err := app.ReportRun("run-active-old")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Steps) != 2 || len(report.Attempts) != 1 {
		t.Fatalf("active old run lost completed predecessor or attempt on restart: steps=%d attempts=%d", len(report.Steps), len(report.Attempts))
	}
	for _, step := range report.Steps {
		if step.ID == "old-step-2" && WorkflowBlocked(reopened.Snapshot().Jobs, step) {
			t.Fatal("pending check step remained permanently blocked after restart")
		}
	}
}

func TestSafeLogPrefixConfinesLegacyIDs(t *testing.T) {
	for _, id := range []string{"../escape", `a\b`, "a/b", "regular with spaces"} {
		prefix := safeLogPrefix(id)
		if strings.ContainsAny(prefix, `/\ :`) || strings.Contains(prefix, "..") {
			t.Fatalf("unsafe log prefix for %q: %q", id, prefix)
		}
	}
	if got := safeLogPrefix("0123456789abcdef"); got != "0123456789abcdef" {
		t.Fatalf("normal hex id changed: %q", got)
	}
}

func TestStaleReusedMountPIDAllowsEditingAndDoesNotBlockUpdate(t *testing.T) {
	identity := processIdentity(os.Getpid())
	if identity == "" {
		t.Fatal("current process identity unavailable")
	}
	target := syntheticMountTarget(t.TempDir())
	if target == "" {
		t.Skip("no free synthetic mount target available")
	}
	app := testApp(t)
	cfg := MountConfig{ID: "m1", Name: "Drive", Remote: "example:", Drive: target, CacheDir: t.TempDir(), CacheMax: "1G", CacheMaxAge: "1h"}
	if err := app.SaveMounts([]MountConfig{cfg}); err != nil {
		t.Fatal(err)
	}
	if err := app.UpdateState(func(state *State) error {
		state.OwnedMounts = map[string]int{"m1": os.Getpid()}
		state.MountIdentities = map[string]string{"m1": identity + "-stale"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if app.HasActiveOwnedMount() {
		t.Fatal("reused PID blocked update relaunch")
	}
	if err := app.SaveMounts(nil); err != nil {
		t.Fatalf("reused PID prevented removing mount configuration: %v", err)
	}
}

func TestMultiStepRunCanResumeWhenLaterStepsArePending(t *testing.T) {
	app := testApp(t)
	jobs := workflowFixture(t, app)
	jobs[0].Status = "failed"
	if err := app.store.SaveJob(jobs[0]); err != nil {
		t.Fatal(err)
	}
	if err := app.ActOnRun(jobs[0].WorkflowID, "resume"); err != nil {
		t.Fatalf("failed multi-step run with pending successors could not resume: %v", err)
	}
	for _, job := range app.Snapshot().Jobs {
		if job.WorkflowID == jobs[0].WorkflowID && job.Status != "pending" {
			t.Fatalf("resumed step remained %q: %+v", job.Status, job)
		}
	}
}

func TestDeleteProtectsLiveInterruptedProcessEvidence(t *testing.T) {
	identity := processIdentity(os.Getpid())
	if identity == "" {
		t.Fatal("current process identity unavailable")
	}
	app := testApp(t)
	job, err := app.AddJob(JobCreateRequest{Name: "active-old", Operation: "copy", Source: "s", Destination: "d"})
	if err != nil {
		t.Fatal(err)
	}
	job.Status, job.PID, job.ProcessIdentity = "interrupted", os.Getpid(), identity
	if err := app.store.SaveJob(job); err != nil {
		t.Fatal(err)
	}
	if err := app.Delete(job.ID); err == nil {
		t.Fatal("Delete removed interrupted job with live process evidence")
	}
}
