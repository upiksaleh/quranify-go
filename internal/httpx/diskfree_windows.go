//go:build windows

package httpx

import (
	"os"

	"golang.org/x/sys/windows"
)

// FreeBytes returns the free space available to the user on the volume
// holding path (which is created if needed).
func FreeBytes(path string) (int64, error) {
	_ = os.MkdirAll(path, 0o755)
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
		return 0, err
	}
	return int64(free), nil
}
