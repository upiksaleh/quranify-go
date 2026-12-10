//go:build darwin || windows

package main

import "runtime"

// The OS media controls (Now Playing on macOS, SMTC on Windows) must be
// driven from the process's main thread, and the interface runs on the main
// goroutine: keep that goroutine on the main thread.
func init() { runtime.LockOSThread() }
