//go:build !windows

package player

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
)

var ipcCounter atomic.Int64

func newIPCPath() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("quranify-mpv-%d-%d.sock", os.Getpid(), ipcCounter.Add(1)))
}

func dialIPC(path string) (io.ReadWriteCloser, error) { return net.Dial("unix", path) }

func cleanupIPC(path string) { _ = os.Remove(path) }
