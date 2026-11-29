package core

import (
	"fmt"
	"testing"
	"time"
)

func seedBenchStore(b *testing.B, jobCount, runCount int) *Store {
	b.Helper()
	store, err := OpenStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = store.Close() })
	now := time.Now().UTC()
	err = store.Update(func(state *State) error {
		for r := 0; r < runCount; r++ {
			runID := fmt.Sprintf("bench-run-%03d", r)
			state.Runs = append(state.Runs, Run{ID: runID, WorkflowID: "bench-def", Name: runID, CreatedAt: now})
		}
		for i := 0; i < jobCount; i++ {
			status := "completed"
			var wfID string
			var step, size int
			if runCount > 0 && i < runCount*3 {
				wfID = fmt.Sprintf("bench-run-%03d", i/3)
				step = (i % 3) + 1
				size = 3
			}
			job := Job{
				ID:            fmt.Sprintf("bench-job-%04d", i),
				Name:          fmt.Sprintf("Synthetic job %d", i),
				Operation:     "copy",
				Position:      i + 1,
				WorkflowID:    wfID,
				WorkflowStep:  step,
				WorkflowSize:  size,
				Source:        "/tmp/bench-src",
				Destination:   "/tmp/bench-dst",
				Transfers:     2,
				Checkers:      4,
				Status:        status,
				CreatedAt:     now,
				StartedAt:     &now,
				FinishedAt:    &now,
				LastUpdatedAt: now,
				Attempt:       1,
			}
			state.Jobs = append(state.Jobs, job)
			state.Attempts = append(state.Attempts, Attempt{
				ID:         fmt.Sprintf("%s-1", job.ID),
				StepID:     job.ID,
				Number:     1,
				Status:     status,
				StartedAt:  now,
				FinishedAt: &now,
				Bytes:      1024,
			})
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	return store
}

func BenchmarkStoreSave500Jobs(b *testing.B) {
	b.Run("SingleJobTransition", func(b *testing.B) {
		store := seedBenchStore(b, 500, 50)
		job := store.Snapshot().Jobs[499]
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if i%2 == 0 {
				job.Status = "running"
			} else {
				job.Status = "completed"
			}
			job.Bytes = int64(i * 4096)
			job.LastUpdatedAt = time.Now().UTC()
			if err := store.SaveJob(job); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("LiveStatsTick", func(b *testing.B) {
		store := seedBenchStore(b, 500, 50)
		job := store.Snapshot().Jobs[499]
		job.Status = "running"
		if err := store.SaveJob(job); err != nil {
			b.Fatal(err)
		}
		stats := &RCStats{Bytes: 1024, TotalBytes: 10 << 20, Speed: 12.5 * 1024 * 1024}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			stats.Bytes = int64(i * 1024)
			store.UpdateLiveStats(job.ID, stats, time.Now().UTC())
			if err := store.CheckStorage(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("SettingsToggle", func(b *testing.B) {
		store := seedBenchStore(b, 500, 50)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			paused := i%2 == 0
			if err := store.UpdateSettings(func(state *State) error {
				state.QueuePaused = paused
				return nil
			}); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkQueueIdleTick(b *testing.B) {
	b.Run("500Completed", func(b *testing.B) {
		store := seedBenchStore(b, 500, 50)
		q := NewQueue(store, "", b.TempDir())
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if err := q.ResumeInterrupted(); err != nil {
				b.Fatal(err)
			}
			_, _, _, ok, err := q.reserveNext()
			if err != nil || ok {
				b.Fatalf("unexpected reserve: ok=%v err=%v", ok, err)
			}
		}
	})

	b.Run("300BlockedWorkflowSteps", func(b *testing.B) {
		store := OpenStoreOrFatal(b)
		now := time.Now().UTC()
		if err := store.Update(func(state *State) error {
			for w := 0; w < 60; w++ {
				wfID := fmt.Sprintf("wf-%03d", w)
				state.Runs = append(state.Runs, Run{ID: wfID, Name: wfID, CreatedAt: now})
				// Step 1 failed so steps 2..6 (300 pending steps) are all blocked.
				state.Jobs = append(state.Jobs, Job{
					ID: fmt.Sprintf("%s-1", wfID), Name: "s1", Operation: "copy",
					WorkflowID: wfID, WorkflowStep: 1, WorkflowSize: 6, Position: w*6 + 1, Status: "failed", CreatedAt: now,
				})
				for s := 2; s <= 6; s++ {
					state.Jobs = append(state.Jobs, Job{
						ID: fmt.Sprintf("%s-%d", wfID, s), Name: "s", Operation: "copy",
						WorkflowID: wfID, WorkflowStep: s, WorkflowSize: 6, Position: w*6 + s, Status: "pending", CreatedAt: now,
					})
				}
			}
			return nil
		}); err != nil {
			b.Fatal(err)
		}
		q := NewQueue(store, "", b.TempDir())
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _, _, ok, err := q.reserveNext()
			if err != nil || ok {
				b.Fatalf("unexpected reserve: ok=%v err=%v", ok, err)
			}
		}
	})
}

func OpenStoreOrFatal(b *testing.B) *Store {
	b.Helper()
	store, err := OpenStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = store.Close() })
	return store
}
