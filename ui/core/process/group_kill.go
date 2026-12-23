//go:build linux || dragonfly || freebsd || netbsd

package process

import "syscall"

// These kernels signal every member that has not been reaped, so no exit check is
// needed.
func signalGroup(pid int, signal syscall.Signal) error {
	return syscall.Kill(-pid, signal)
}
