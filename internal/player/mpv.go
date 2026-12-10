package player

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// MPV is a running mpv process controlled over JSON IPC.
type MPV struct {
	cmd     *exec.Cmd
	path    string
	conn    io.ReadWriteCloser
	mu      sync.Mutex
	nextID  int64
	pending map[int64]chan map[string]any
	done    chan struct{}
	exited  chan struct{}
}

// StartMPV launches mpv and connects to its IPC socket.
func StartMPV(binary, ao string, volume int, extra ...string) (*MPV, error) {
	path := newIPCPath()
	cleanupIPC(path)
	args := append(MPVArgs(path, ao, volume), extra...)
	cmd := exec.Command(binary, args...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start mpv: %w", err)
	}
	m := &MPV{cmd: cmd, path: path, pending: map[int64]chan map[string]any{}, done: make(chan struct{}), exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(m.exited) }()
	deadline := time.Now().Add(8 * time.Second)
	for {
		select {
		case <-m.exited:
			cleanupIPC(path)
			return nil, errors.New("mpv exited during start-up")
		default:
		}
		conn, err := dialIPC(path)
		if err == nil {
			m.conn = conn
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			cleanupIPC(path)
			return nil, fmt.Errorf("mpv IPC socket not ready: %w", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	go m.readLoop()
	return m, nil
}

func (m *MPV) readLoop() {
	defer close(m.done)
	sc := bufio.NewScanner(m.conn)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var msg map[string]any
		if json.Unmarshal(sc.Bytes(), &msg) != nil {
			continue
		}
		id, ok := msg["request_id"].(float64)
		if !ok {
			continue
		}
		m.mu.Lock()
		ch := m.pending[int64(id)]
		delete(m.pending, int64(id))
		m.mu.Unlock()
		if ch != nil {
			ch <- msg
		}
	}
}

// Alive reports whether the process is still running.
func (m *MPV) Alive() bool {
	select {
	case <-m.exited:
		return false
	default:
		return true
	}
}

// Command sends an IPC command and waits up to 3 seconds for its reply.
func (m *MPV) Command(args ...any) (any, error) {
	m.mu.Lock()
	m.nextID++
	id := m.nextID
	ch := make(chan map[string]any, 1)
	m.pending[id] = ch
	line, _ := json.Marshal(map[string]any{"command": args, "request_id": id})
	_, err := m.conn.Write(append(line, '\n'))
	m.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("mpv IPC: %w", err)
	}
	select {
	case msg := <-ch:
		if e, _ := msg["error"].(string); e != "" && e != "success" {
			return nil, fmt.Errorf("mpv: %s", e)
		}
		return msg["data"], nil
	case <-m.done:
		return nil, errors.New("mpv IPC connection closed")
	case <-time.After(3 * time.Second):
		m.mu.Lock()
		delete(m.pending, id)
		m.mu.Unlock()
		return nil, errors.New("mpv did not answer")
	}
}

// Get reads a property.
func (m *MPV) Get(name string) (any, bool) {
	v, err := m.Command("get_property", name)
	return v, err == nil
}

// Set writes a property.
func (m *MPV) Set(name string, value any) error {
	_, err := m.Command("set_property", name, value)
	return err
}

func (m *MPV) getFloat(name string) (float64, bool) {
	v, ok := m.Get(name)
	f, isNum := v.(float64)
	return f, ok && isNum
}

func (m *MPV) getBool(name string) bool {
	v, _ := m.Get(name)
	b, _ := v.(bool)
	return b
}

// Load replaces the current file. headers are sent with HTTP requests.
func (m *MPV) Load(media string, headers []string, start float64, paused bool) error {
	if headers == nil {
		headers = []string{}
	}
	if err := m.Set("pause", paused); err != nil {
		return err
	}
	if err := m.Set("http-header-fields", headers); err != nil {
		return err
	}
	opts := ""
	if start > 0 {
		opts = fmt.Sprintf("start=%.2f", start)
	}
	if opts != "" {
		_, err := m.Command("loadfile", media, "replace", opts)
		if err != nil {
			// mpv < 0.38 takes options as the third argument.
			_, err = m.Command("loadfile", media, "replace", -1, opts)
		}
		return err
	}
	_, err := m.Command("loadfile", media, "replace")
	return err
}

// Position is the playback position in seconds.
func (m *MPV) Position() (float64, bool) { return m.getFloat("time-pos") }

// Duration is the length of the current file in seconds.
func (m *MPV) Duration() (float64, bool) { return m.getFloat("duration") }

// Paused reports the pause property.
func (m *MPV) Paused() bool { return m.getBool("pause") }

// Buffering reports whether playback waits for the network.
func (m *MPV) Buffering() bool { return m.getBool("paused-for-cache") }

// EOF reports whether the file finished (or mpv went idle without a file).
func (m *MPV) EOF() bool {
	if !m.Alive() {
		return true
	}
	if m.getBool("eof-reached") {
		return true
	}
	if !m.getBool("idle-active") {
		return false
	}
	p, ok := m.Get("path")
	s, _ := p.(string)
	return !ok || s == ""
}

// Seek moves relative ("relative") or to an absolute position ("absolute").
func (m *MPV) Seek(secs float64, mode string) error {
	_, err := m.Command("seek", secs, mode)
	return err
}

// Stop unloads the current file.
func (m *MPV) Stop() error {
	_, err := m.Command("stop")
	return err
}

// Close quits mpv and removes its socket.
func (m *MPV) Close() {
	if m.Alive() {
		m.mu.Lock()
		_, _ = m.conn.Write([]byte("{\"command\":[\"quit\"]}\n"))
		m.mu.Unlock()
		select {
		case <-m.exited:
		case <-time.After(800 * time.Millisecond):
			_ = m.cmd.Process.Kill()
			<-m.exited
		}
	}
	_ = m.conn.Close()
	cleanupIPC(m.path)
}
