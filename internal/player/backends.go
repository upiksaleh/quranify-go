// Package player plays recitations through mpv (controlled over its JSON IPC)
// with ffplay, mpg123 and vlc as fallbacks.
package player

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
)

// Backend kinds in order of preference.
var PreferredOrder = []string{"mpv", "ffplay", "mpg123", "vlc"}

// Backend is an installed player program.
type Backend struct {
	Kind string
	Path string
}

// LookPath is exec.LookPath; tests replace it.
var LookPath = exec.LookPath

// DetectAll lists the installed backends in preference order.
func DetectAll() []Backend {
	var out []Backend
	for _, k := range PreferredOrder {
		names := []string{k}
		if k == "vlc" {
			names = append(names, "cvlc")
		}
		for _, n := range names {
			if p, err := LookPath(n); err == nil {
				out = append(out, Backend{Kind: k, Path: p})
				break
			}
		}
	}
	return out
}

// Detect returns the requested backend (by kind or program name, such as
// "cvlc") when installed, or the first installed one when none is requested.
func Detect(preferred string) (Backend, bool) {
	all := DetectAll()
	want := strings.ToLower(strings.TrimSpace(preferred))
	if want != "" && want != "auto" {
		for _, b := range all {
			if b.Kind == want || b.binary() == want {
				return b, true
			}
		}
		return Backend{}, false
	}
	if len(all) == 0 {
		return Backend{}, false
	}
	return all[0], true
}

// binary is the program name of the backend ("vlc" or "cvlc", ...).
func (b Backend) binary() string {
	name := strings.ToLower(filepath.Base(b.Path))
	return strings.TrimSuffix(name, strings.ToLower(filepath.Ext(name)))
}

// OSName is "Darwin", "Windows" or "Linux" (QURANIFY_FAKE_OS overrides it).
func OSName() string {
	if v, ok := config.Env("FAKE_OS"); ok {
		switch v {
		case "Darwin", "Windows":
			return v
		}
		return "Linux"
	}
	switch runtime.GOOS {
	case "darwin":
		return "Darwin"
	case "windows":
		return "Windows"
	}
	return "Linux"
}

// InstallHint is the install command for a backend on an OS, with
// alternatives after "# or:".
func InstallHint(kind, osName string) string {
	or := i18n.T("player.or")
	hints := map[string][3]string{
		"mpv":    {"brew install mpv", "choco install mpv     # " + or + " scoop install mpv / winget install mpv", "sudo apt install mpv    # " + or + " sudo dnf install mpv / pacman -S mpv"},
		"ffplay": {"brew install ffmpeg", "choco install ffmpeg  # " + or + " scoop install ffmpeg", "sudo apt install ffmpeg"},
		"mpg123": {"brew install mpg123", "choco install mpg123  # " + or + " scoop install mpg123", "sudo apt install mpg123"},
		"vlc":    {"brew install --cask vlc", "choco install vlc     # " + or + " scoop install vlc", "sudo apt install vlc"},
	}
	h, ok := hints[kind]
	if !ok {
		return ""
	}
	switch osName {
	case "Darwin":
		return h[0]
	case "Windows":
		return h[1]
	}
	return h[2]
}

// InstallHints explains how to install a player.
func InstallHints() string {
	osName := OSName()
	lines := []string{i18n.T("player.noBackend"), i18n.T("player.installOne"), ""}
	for _, k := range PreferredOrder {
		lines = append(lines, i18n.T("player.hint."+k))
		lines = append(lines, "  macOS:   "+InstallHint(k, "Darwin"))
		lines = append(lines, "  Ubuntu:  "+InstallHint(k, "Linux"))
		lines = append(lines, "  Windows: "+InstallHint(k, "Windows"))
		lines = append(lines, "")
	}
	label := map[string]string{"Darwin": "macOS", "Windows": "Windows"}[osName]
	if label == "" {
		label = "Ubuntu/Linux"
	}
	lines = append(lines, i18n.T("player.detectedOS", label, InstallHint("mpv", osName)))
	return strings.Join(lines, "\n")
}

func clamp100(v int) int { return min(max(v, 0), 100) }

// MPVArgs are the arguments of an mpv instance controlled over IPC. Streams
// are buffered in memory only: nothing is written to disk.
func MPVArgs(ipcPath, ao string, volume int) []string {
	args := []string{
		"--no-video", "--really-quiet", "--no-terminal", "--no-input-default-bindings",
		"--input-media-keys=no", "--keep-open=no", "--idle=yes",
		"--input-ipc-server=" + ipcPath, "--volume=" + strconv.Itoa(clamp100(volume)),
		"--cache=yes", "--cache-on-disk=no", "--demuxer-max-bytes=32MiB", "--demuxer-max-back-bytes=8MiB",
		"--stream-record=", "--save-position-on-quit=no", "--resume-playback=no",
	}
	if ao != "" {
		args = append(args, "--ao="+ao)
	}
	return args
}

// FallbackArgs are the arguments of a one-shot fallback player.
func FallbackArgs(kind, media string, volume int, start float64) []string {
	v := clamp100(volume)
	switch kind {
	case "ffplay":
		a := []string{"-nodisp", "-autoexit", "-loglevel", "quiet", "-nostats", "-volume", strconv.Itoa(v)}
		if start > 0 {
			a = append(a, "-ss", fmt.Sprintf("%.1f", start))
		}
		return append(a, media)
	case "mpg123":
		a := []string{"-q", "-f", strconv.Itoa(int(32768 * float64(v) / 100))}
		if start > 0 {
			a = append(a, "-k", strconv.Itoa(int(start*38.28)))
		}
		return append(a, media)
	}
	a := []string{"--intf", "dummy", "--play-and-exit", "--no-video", "--quiet", fmt.Sprintf("--volume=%d", int(256*float64(v)/100))}
	if start > 0 {
		a = append(a, fmt.Sprintf("--start-time=%d", int(start)))
	}
	return append(a, media)
}
