//go:build !linux

package core

// Other platforms retain their existing PID and start-identity checks.
func processHasExited(_ int) bool { return false }
