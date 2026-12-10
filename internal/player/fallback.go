package player

import (
	"fmt"
	"os/exec"
	"sync"
	"time"
)

// Fallback plays a file with a one-shot player process. Pausing uses job
// control signals where available; seeking and volume restart the process.
type Fallback struct {
	Kind, Binary string
	Volume       int

	mu          sync.Mutex
	cmd         *exec.Cmd
	exited      chan struct{}
	media       string
	started     time.Time
	offset      float64
	pausedAt    time.Time
	pausedTotal time.Duration
}

// Load starts playing media from start seconds.
func (f *Fallback) Load(media string, start float64) error {
	f.Kill()
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := exec.Command(f.Binary, FallbackArgs(f.Kind, media, f.Volume, start)...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", f.Kind, err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	f.cmd, f.exited, f.media = cmd, exited, media
	f.started, f.offset = time.Now(), max(start, 0)
	f.pausedAt, f.pausedTotal = time.Time{}, 0
	return nil
}

// Alive reports whether the player process runs.
func (f *Fallback) Alive() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cmd == nil {
		return false
	}
	select {
	case <-f.exited:
		return false
	default:
		return true
	}
}

// Position estimates the playback position from wall time.
func (f *Fallback) Position() (float64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.started.IsZero() {
		return 0, false
	}
	el := time.Since(f.started) - f.pausedTotal
	if !f.pausedAt.IsZero() {
		el -= time.Since(f.pausedAt)
	}
	return f.offset + max(el.Seconds(), 0), true
}

// Paused reports whether playback is suspended.
func (f *Fallback) Paused() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.pausedAt.IsZero()
}

// TogglePause suspends or resumes the process.
func (f *Fallback) TogglePause() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cmd == nil {
		return nil
	}
	resume := !f.pausedAt.IsZero()
	if err := suspend(f.cmd.Process, !resume); err != nil {
		return err
	}
	if resume {
		f.pausedTotal += time.Since(f.pausedAt)
		f.pausedAt = time.Time{}
	} else {
		f.pausedAt = time.Now()
	}
	return nil
}

// SeekRelative restarts playback at the current position plus secs.
func (f *Fallback) SeekRelative(secs float64) error {
	pos, _ := f.Position()
	if f.media == "" {
		return nil
	}
	return f.Load(f.media, max(pos+secs, 0))
}

// SetVolume restarts playback with a new volume.
func (f *Fallback) SetVolume(v int) error {
	f.Volume = clamp100(v)
	if !f.Alive() {
		return nil
	}
	pos, _ := f.Position()
	return f.Load(f.media, pos)
}

// EOF reports whether the process finished.
func (f *Fallback) EOF() bool {
	f.mu.Lock()
	started := f.cmd != nil
	f.mu.Unlock()
	return started && !f.Alive()
}

// Kill stops the process.
func (f *Fallback) Kill() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cmd == nil {
		return
	}
	if !f.pausedAt.IsZero() {
		_ = suspend(f.cmd.Process, false)
	}
	_ = f.cmd.Process.Kill()
	<-f.exited
	f.cmd = nil
}
