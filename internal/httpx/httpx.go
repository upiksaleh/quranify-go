// Package httpx provides the shared HTTP client with retries and resumable
// downloads.
package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/buildinfo"
	"github.com/upiksaleh/quranify-go/internal/policy"
)

// MaxRetries is the number of attempts for each request.
const MaxRetries = 5

// Client is the shared HTTP client.
var Client = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		MaxIdleConnsPerHost:   16,
		ForceAttemptHTTP2:     true,
	},
}

// Backoff is the delay before retry number attempt (0-based). Tests may
// replace it.
var Backoff = func(attempt int) time.Duration {
	return time.Duration(1500*(attempt+1)) * time.Millisecond
}

// StatusError is returned for an unexpected HTTP status.
type StatusError struct {
	URL  string
	Code int
}

func (e *StatusError) Error() string { return fmt.Sprintf("HTTP %d for %s", e.Code, e.URL) }

// NewRequest builds a request with the quranify User-Agent. Quranify API URLs
// are refused.
func NewRequest(ctx context.Context, method, rawURL string, body io.Reader) (*http.Request, error) {
	if policy.IsQuranifyAPI(rawURL) {
		return nil, fmt.Errorf("refusing to call %s (disallowed by robots.txt)", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", buildinfo.UserAgent())
	return req, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func permanent(code int) bool {
	return code == http.StatusNotFound || code == http.StatusForbidden || code == http.StatusGone ||
		code == http.StatusUnauthorized || code == http.StatusBadRequest
}

// Do sends requests built by build until one returns 200, retrying transient
// failures. The caller must close the returned body.
func Do(ctx context.Context, timeout time.Duration, build func(context.Context) (*http.Request, error)) (*http.Response, error) {
	var last error
	for attempt := 0; attempt < MaxRetries; attempt++ {
		if attempt > 0 {
			if err := sleep(ctx, Backoff(attempt-1)); err != nil {
				return nil, err
			}
		}
		rctx, cancel := context.WithTimeout(ctx, timeout)
		req, err := build(rctx)
		if err != nil {
			cancel()
			return nil, err
		}
		resp, err := Client.Do(req)
		if err != nil {
			cancel()
			last = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotModified {
			resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
			return resp, nil
		}
		resp.Body.Close()
		cancel()
		last = &StatusError{URL: req.URL.String(), Code: resp.StatusCode}
		if permanent(resp.StatusCode) {
			break
		}
	}
	return nil, last
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// GetBytes fetches rawURL with retries.
func GetBytes(ctx context.Context, rawURL string, timeout time.Duration) ([]byte, error) {
	resp, err := Do(ctx, timeout, func(c context.Context) (*http.Request, error) {
		return NewRequest(c, http.MethodGet, rawURL, nil)
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// PostForm posts an urlencoded form with retries.
func PostForm(ctx context.Context, rawURL string, form url.Values, timeout time.Duration) ([]byte, error) {
	resp, err := Do(ctx, timeout, func(c context.Context) (*http.Request, error) {
		req, err := NewRequest(c, http.MethodPost, rawURL, strings.NewReader(form.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		return req, err
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// TotalFromContentRange parses "bytes 0-0/12345".
func TotalFromContentRange(v string) (int64, bool) {
	_, total, ok := strings.Cut(v, "/")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(total), 10, 64)
	return n, err == nil
}

// ContentLength asks the server for the size of rawURL using HEAD, falling
// back to a one-byte range request.
func ContentLength(ctx context.Context, rawURL string) (int64, bool) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if req, err := NewRequest(ctx, http.MethodHead, rawURL, nil); err == nil {
		if resp, err := Client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
				return resp.ContentLength, true
			}
		}
	}
	req, err := NewRequest(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := Client.Do(req)
	if err != nil {
		return 0, false
	}
	resp.Body.Close()
	if n, ok := TotalFromContentRange(resp.Header.Get("Content-Range")); ok {
		return n, true
	}
	if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
		return resp.ContentLength, true
	}
	return 0, false
}

// IsNotFound reports whether err is an HTTP 404.
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusNotFound
}

// FormatBytes renders a byte count with binary units.
func FormatBytes(n int64) string {
	units := []struct {
		name string
		size int64
	}{{"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10}}
	for _, u := range units {
		if n >= u.size {
			return fmt.Sprintf("%.2f %s", float64(n)/float64(u.size), u.name)
		}
	}
	return fmt.Sprintf("%d B", n)
}
