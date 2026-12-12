//go:build linux

package core

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

var processBootID struct {
	sync.Once
	value string
}

func processIdentity(pid int) string {
	if pid <= 0 {
		return ""
	}
	processBootID.Do(func() {
		raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
		if err == nil {
			processBootID.value = strings.TrimSpace(string(raw))
		}
	})
	if processBootID.value == "" {
		return ""
	}
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	start := processStartTicks(string(raw))
	if start == "" {
		return ""
	}
	return processBootID.value + ":" + start
}

// processHasExited recognizes a dead process before its PID is reaped. If
// procfs is unavailable or the state is uncertain, keep the normal guard.
func processHasExited(pid int) bool {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	return processStatExited(string(raw))
}

func processStatExited(stat string) bool {
	fields := processStatFields(stat)
	// num_threads is field 20. A thread-group leader can be a zombie
	// with live sibling threads; do not unblock those transfers.
	if len(fields) <= 17 || fields[17] != "1" {
		return false
	}
	return fields[0] == "Z" || fields[0] == "X" || fields[0] == "x"
}

func processStatFields(stat string) []string {
	// The command name can contain spaces and parentheses. The fields
	// after its last closing parenthesis begin with the process state.
	end := strings.LastIndex(stat, ")")
	if end < 0 {
		return nil
	}
	return strings.Fields(stat[end+1:])
}

func processStartTicks(stat string) string {
	fields := processStatFields(stat)
	// starttime is field 22; processStatFields begins at field 3.
	if len(fields) < 20 {
		return ""
	}
	if _, err := strconv.ParseUint(fields[19], 10, 64); err != nil {
		return ""
	}
	return fields[19]
}
