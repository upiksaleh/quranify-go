//go:build unix

package httpx

import (
	"os"

	"golang.org/x/sys/unix"
)

// FreeBytes returns the free space available to the user on the filesystem
// holding path (which is created if needed).
func FreeBytes(path string) (int64, error) {
	_ = os.MkdirAll(path, 0o755)
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}
