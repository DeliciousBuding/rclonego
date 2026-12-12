//go:build linux

package core

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProcessIdentityParsesCommandParenthesesAndStartTicks(t *testing.T) {
	stat := "123 (engine (worker)) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 999 21"
	if got := processStartTicks(stat); got != "999" {
		t.Fatalf("wrong starttime: %s", got)
	}
	if processStartTicks("invalid stat") != "" {
		t.Fatal("invalid process stat gained an identity")
	}
}

// A stopped process can still write after resuming. An exited child that
// remains as a kernel zombie cannot, even when its PID has not been reaped.
func TestInterruptedTransferDoesNotWaitForZombie(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "read keep_running")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		input.Close()
		cmd.Wait()
	})

	pid := cmd.Process.Pid
	identity := processIdentity(pid)
	if identity == "" {
		t.Fatal("test child has no start identity")
	}
	current := Job{Status: "interrupted", PID: pid, ProcessIdentity: identity}
	legacy := Job{Status: "interrupted", PID: pid}
	waitForState := func(expected string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		var last string
		for time.Now().Before(deadline) {
			raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
			if err != nil {
				t.Fatal(err)
			}
			rest := strings.Fields(string(raw)[strings.LastIndex(string(raw), ")")+1:])
			if len(rest) > 0 {
				last = rest[0]
				if last == expected {
					return
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("child state %q, want %q", last, expected)
	}
	if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	waitForState("T")
	if !interruptedProcessActive(current) || !interruptedProcessActive(legacy) {
		t.Fatal("stopped but live child does not block retry")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitForState("Z")
	if interruptedProcessActive(current) || interruptedProcessActive(legacy) {
		t.Fatal("exited zombie incorrectly blocks retry")
	}
}

func TestProcessStatExitedRequiresTheLastThread(t *testing.T) {
	for _, tc := range []struct {
		state   string
		threads string
		exited  bool
	}{
		{"Z", "1", true}, {"X", "1", true}, {"x", "1", true},
		{"Z", "2", false}, {"Z", "invalid", false}, {"T", "1", false},
		{"D", "1", false},
	} {
		stat := fmt.Sprintf("500 (engine (worker)) %s 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 %s 18 999 21", tc.state, tc.threads)
		if got := processStatExited(stat); got != tc.exited {
			t.Errorf("state %s, threads %s: exited=%v; want %v", tc.state, tc.threads, got, tc.exited)
		}
	}
	if processStatExited("broken stat") || processStatExited("1 (process) Z 1") {
		t.Fatal("incomplete process stat was treated as proof of exit")
	}
}
