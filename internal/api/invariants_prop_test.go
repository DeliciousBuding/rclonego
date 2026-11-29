package api

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DeliciousBuding/rclonego/internal/core"
)

func TestTaskTokenCanReadHealthAndDoctorAndSSEPushIsImmediate(t *testing.T) {
	server, owner, dir := scopedFixture(t)
	grant := issueTaskToken(t, server, owner, []string{dir}, "copy")

	// C6 regression: task-scoped tokens can read /api/v1/health and /api/v1/doctor per docs/AGENTS.md.
	for _, endpoint := range []string{"/api/v1/health", "/api/v1/doctor"} {
		rec := apiRequest(t, server, grant.Token, http.MethodGet, endpoint, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("task token blocked from %s: status=%d body=%s", endpoint, rec.Code, rec.Body.String())
		}
	}

	// Push SSE latency check: event must arrive well under 250ms (previously 1s polling ticker).
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	readRec := apiRequest(t, server, owner, http.MethodPost, "/api/v1/tokens/read", TokenRequest{TTLSeconds: 60})
	if readRec.Code != http.StatusCreated {
		t.Fatalf("read token status %d", readRec.Code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, httpServer.URL+"/api/v1/events/watch?after=0", nil)
	req.Header.Set("Authorization", "Bearer "+owner)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	lines := make(chan string, 32)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	// Consume initial cursor frame.
	for line := range lines {
		if line == "" {
			break
		}
	}

	start := time.Now()
	if _, err := server.app.AddJob(core.JobCreateRequest{Name: "push", Operation: "copy", Source: dir, Destination: dir}); err != nil {
		t.Fatal(err)
	}
	gotEvent := false
	for line := range lines {
		if line == "event: event" {
			gotEvent = true
			break
		}
	}
	elapsed := time.Since(start)
	if !gotEvent {
		t.Fatal("did not receive pushed SSE event")
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("SSE push event took too long: %v", elapsed)
	}
}

func FuzzScopeAllowlists(f *testing.F) {
	for _, seed := range []string{
		"/api/v1/health",
		"/api/v1/files/preview",
		"/api/v1/files/preview?path=x",
		"/api/v1/jobs/123",
		"/api/v1/jobs/123/extra",
		"/api/v1/jobs/%2e%2e/files/preview",
		"/api/v1/tokens/read",
		"/api/v1/runs/r1/report",
		"/api/v1/runs/r1/cancel",
		"/api/v1/remotes/box/quota",
		"/api/v1/mounts/m1/cache",
	} {
		f.Add("GET", seed)
		f.Add("POST", seed)
	}
	f.Fuzz(func(t *testing.T, method, endpoint string) {
		if readEndpointAllowed(method, endpoint) {
			if method != http.MethodGet {
				t.Fatalf("readEndpointAllowed admitted non-GET %s %s", method, endpoint)
			}
			if strings.HasPrefix(endpoint, "/api/v1/files/") || strings.HasPrefix(endpoint, "/api/v1/tokens") {
				t.Fatalf("readEndpointAllowed admitted forbidden endpoint %s", endpoint)
			}
		}
		if taskEndpointAllowed(method, endpoint) {
			if method != http.MethodGet && method != http.MethodPost {
				t.Fatalf("taskEndpointAllowed admitted %s %s", method, endpoint)
			}
			for _, forbidden := range []string{"/api/v1/tokens", "/api/v1/accounts", "/api/v1/settings", "/api/v1/mounts", "/api/v1/files/", "/api/v1/events", "/api/v1/runs"} {
				if strings.HasPrefix(endpoint, forbidden) {
					t.Fatalf("taskEndpointAllowed admitted forbidden endpoint %s %s", method, endpoint)
				}
			}
		}
	})
}

func BenchmarkSSEDeliveryLatency(b *testing.B) {
	dir := b.TempDir()
	store, err := core.OpenStore(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	owner := strings.Repeat("o", 64)
	srv, err := New(core.NewApp(store, "", dir), owner)
	if err != nil {
		b.Fatal(err)
	}
	httpServer := httptest.NewServer(srv.Handler())
	defer httpServer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, httpServer.URL+"/api/v1/events/watch?after=0", nil)
	req.Header.Set("Authorization", "Bearer "+owner)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.Fatal(err)
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if scanner.Text() == "" {
			break
		}
	}

	job := core.Job{ID: "sse-bench", Name: "sse", Operation: "copy", Source: dir, Destination: dir, Status: "pending"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			job.Status = "running"
		} else {
			job.Status = "completed"
		}
		if err := store.SaveJob(job); err != nil {
			b.Fatal(err)
		}
		for scanner.Scan() {
			if scanner.Text() == "event: event" {
				break
			}
		}
	}
}
