//go:build windows

package player

import (
	"fmt"
	"io"
	"os"
	"sync/atomic"
)

var ipcCounter atomic.Int64

func newIPCPath() string {
	return fmt.Sprintf(`\\.\pipe\quranify-mpv-%d-%d`, os.Getpid(), ipcCounter.Add(1))
}

func dialIPC(path string) (io.ReadWriteCloser, error) { return os.OpenFile(path, os.O_RDWR, 0) }

func cleanupIPC(string) {}
