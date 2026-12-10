package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/upiksaleh/quranify-go/internal/policy"
)

// DownloadStatus is the outcome of a single file download.
type DownloadStatus int

// Download outcomes.
const (
	Downloaded DownloadStatus = iota
	Skipped
	Failed
	Stopped
)

// PartPath is the temporary path used while a download is in progress.
func PartPath(dest string) string { return dest + ".part" }

func fileSize(p string) (int64, bool) {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return 0, false
	}
	return st.Size(), true
}

// Download fetches rawURL into dest through dest.part, resuming partial files
// with Range requests, verifying the final size against Content-Length and
// retrying transient failures. onBytes receives the number of new bytes and
// the expected total (0 when unknown). A cancelled context yields Stopped.
func Download(ctx context.Context, rawURL, dest string, expected int64, onBytes func(n, total int64)) (DownloadStatus, int64, error) {
	if policy.IsQuranifyMedia(rawURL) {
		return Failed, 0, policy.DownloadError()
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return Failed, 0, err
	}
	part := PartPath(dest)
	destSize, haveDest := fileSize(dest)
	partSize, havePart := fileSize(part)
	if (haveDest || havePart) && expected <= 0 {
		if n, ok := ContentLength(ctx, rawURL); ok {
			expected = n
		}
	}
	if expected > 0 && haveDest && destSize == expected {
		return Skipped, 0, nil
	}
	if !haveDest && expected > 0 && havePart && partSize == expected {
		if err := os.Rename(part, dest); err != nil {
			return Failed, 0, err
		}
		return Skipped, 0, nil
	}
	var last error
	var total int64
	for attempt := 0; attempt < MaxRetries; attempt++ {
		if attempt > 0 {
			if err := sleep(ctx, Backoff(attempt-1)); err != nil {
				return Stopped, total, nil
			}
		}
		if ctx.Err() != nil {
			return Stopped, total, nil
		}
		st, n, err := downloadOnce(ctx, rawURL, dest, part, &expected, onBytes)
		total += n
		if err == nil {
			return st, total, nil
		}
		if ctx.Err() != nil {
			return Stopped, total, nil
		}
		last = err
		var se *StatusError
		if errors.As(err, &se) && permanent(se.Code) {
			break
		}
	}
	return Failed, total, fmt.Errorf("download %s: %w", rawURL, last)
}

func downloadOnce(ctx context.Context, rawURL, dest, part string, expected *int64, onBytes func(n, total int64)) (DownloadStatus, int64, error) {
	start, _ := fileSize(part)
	if start == 0 {
		if _, ok := fileSize(dest); ok {
			if err := os.Rename(dest, part); err != nil {
				return Failed, 0, err
			}
			start, _ = fileSize(part)
		}
	}
	rctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	req, err := NewRequest(rctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Failed, 0, err
	}
	if start > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
	}
	resp, err := Client.Do(req)
	if err != nil {
		return Failed, 0, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusRequestedRangeNotSatisfiable:
		if sz, ok := fileSize(part); ok && *expected > 0 && sz == *expected {
			return Skipped, 0, os.Rename(part, dest)
		}
		os.Remove(part)
		return Failed, 0, &StatusError{URL: rawURL, Code: resp.StatusCode}
	case http.StatusOK, http.StatusPartialContent:
	default:
		return Failed, 0, &StatusError{URL: rawURL, Code: resp.StatusCode}
	}
	appendMode := start > 0 && resp.StatusCode == http.StatusPartialContent
	if *expected <= 0 {
		if resp.StatusCode == http.StatusPartialContent {
			if n, ok := TotalFromContentRange(resp.Header.Get("Content-Range")); ok {
				*expected = n
			}
		} else if resp.ContentLength > 0 {
			*expected = resp.ContentLength
		}
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendMode {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	file, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return Failed, 0, err
	}
	var written int64
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := file.Write(buf[:n]); err != nil {
				file.Close()
				return Failed, written, err
			}
			written += int64(n)
			if onBytes != nil {
				onBytes(int64(n), *expected)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			file.Close()
			if ctx.Err() != nil {
				return Stopped, written, nil
			}
			return Failed, written, rerr
		}
	}
	if err := file.Close(); err != nil {
		return Failed, written, err
	}
	final, _ := fileSize(part)
	if *expected > 0 && final != *expected {
		return Failed, written, fmt.Errorf("size mismatch: got %d, expected %d", final, *expected)
	}
	if err := os.Rename(part, dest); err != nil {
		return Failed, written, err
	}
	return Downloaded, written, nil
}
