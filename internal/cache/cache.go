// Package cache stores downloaded metadata on disk so quranify keeps working
// offline. Entries are revalidated with ETag / Last-Modified once their TTL
// expires, and a stale copy is served when the network is unavailable.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/httpx"
)

// Forever disables expiry.
const Forever time.Duration = -1

// ErrOffline is returned when offline mode is on and nothing is cached.
var ErrOffline = errors.New("offline mode: no cached copy available")

// Options control a fetch.
type Options struct {
	// TTL is how long a cached copy is used without contacting the server.
	TTL time.Duration
	// Timeout bounds each HTTP attempt (default 60s).
	Timeout time.Duration
	// Force revalidates even when the cached copy is fresh.
	Force bool
	// Validate rejects malformed responses so they never replace good data.
	Validate func([]byte) error
	// Header adds request headers.
	Header http.Header
	// Before is called before each network request (for rate limiting).
	Before func()
}

// Info describes where data came from.
type Info struct {
	Path      string
	FetchedAt time.Time
	FromCache bool
	// Stale is set when the data is past its TTL but could not be refreshed.
	Stale bool
	// Err is the refresh error when Stale is set.
	Err error
}

type meta struct {
	URL          string    `json:"url"`
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"last_modified,omitempty"`
	FetchedAt    time.Time `json:"fetched_at"`
}

// Dir is the root of the HTTP cache.
func Dir() string { return filepath.Join(config.CacheDir(), "http") }

var unsafe = regexp.MustCompile(`[^a-zA-Z0-9._/-]+`)

// Path returns the on-disk location of the entry name.
func Path(name string) string {
	clean := unsafe.ReplaceAllString(name, "_")
	clean = strings.TrimLeft(filepath.Clean("/"+clean), "/")
	return filepath.Join(Dir(), clean)
}

// Offline reports whether QURANIFY_OFFLINE is set.
func Offline() bool {
	v, ok := config.EnvFlag("OFFLINE")
	return ok && v
}

func readMeta(p string) (meta, bool) {
	var m meta
	raw, err := os.ReadFile(p + ".meta.json")
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return meta{}, false
	}
	return m, true
}

func writeMeta(p string, m meta) {
	raw, _ := json.MarshalIndent(m, "", "  ")
	_ = config.WriteFileAtomic(p+".meta.json", raw, 0o644)
}

// Fetch returns the body of rawURL, using and maintaining the cache entry name.
func Fetch(ctx context.Context, name, rawURL string, opt Options) ([]byte, Info, error) {
	p := Path(name)
	info := Info{Path: p}
	cached, cerr := os.ReadFile(p)
	have := cerr == nil && len(cached) > 0
	m, haveMeta := readMeta(p)
	if have {
		if haveMeta {
			info.FetchedAt = m.FetchedAt
		} else if st, err := os.Stat(p); err == nil {
			info.FetchedAt = st.ModTime()
		}
	}
	sameURL := !haveMeta || m.URL == rawURL
	if have && sameURL && opt.Validate != nil && opt.Validate(cached) != nil {
		have = false
	}
	if have && sameURL && !opt.Force && (opt.TTL == Forever || time.Since(info.FetchedAt) < opt.TTL) {
		info.FromCache = true
		return cached, info, nil
	}
	if Offline() {
		if have {
			info.FromCache, info.Stale = true, true
			return cached, info, nil
		}
		return nil, info, ErrOffline
	}
	timeout := opt.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	resp, err := httpx.Do(ctx, timeout, func(c context.Context) (*http.Request, error) {
		if opt.Before != nil {
			opt.Before()
		}
		req, err := httpx.NewRequest(c, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		for k, vs := range opt.Header {
			for _, v := range vs {
				req.Header.Add(k, v)
			}
		}
		if have && sameURL {
			if m.ETag != "" {
				req.Header.Set("If-None-Match", m.ETag)
			}
			if m.LastModified != "" {
				req.Header.Set("If-Modified-Since", m.LastModified)
			}
		}
		return req, nil
	})
	var body []byte
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotModified && have {
			m.URL, m.FetchedAt = rawURL, time.Now()
			writeMeta(p, m)
			info.FromCache, info.FetchedAt = true, m.FetchedAt
			return cached, info, nil
		}
		body, err = io.ReadAll(resp.Body)
		if err == nil && opt.Validate != nil {
			if verr := opt.Validate(body); verr != nil {
				err = fmt.Errorf("invalid data from %s: %w", rawURL, verr)
			}
		}
	}
	if err != nil {
		if have {
			info.FromCache, info.Stale, info.Err = true, true, err
			return cached, info, nil
		}
		return nil, info, err
	}
	if werr := config.WriteFileAtomic(p, body, 0o644); werr == nil {
		writeMeta(p, meta{URL: rawURL, ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified"), FetchedAt: time.Now()})
	}
	info.FetchedAt = time.Now()
	return body, info, nil
}

// ReadJSON loads a JSON document stored with WriteJSON. ok is false when it is
// missing, malformed or older than ttl.
func ReadJSON(name string, ttl time.Duration, v any) (fresh bool, ok bool) {
	p := Path(name)
	st, err := os.Stat(p)
	if err != nil {
		return false, false
	}
	raw, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(raw, v) != nil {
		return false, false
	}
	return ttl == Forever || time.Since(st.ModTime()) < ttl, true
}

// WriteJSON stores v as a cache entry.
func WriteJSON(name string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(Path(name), raw, 0o644)
}

// Entry describes a cached file for "quranify cache".
type Entry struct {
	Name      string
	Size      int64
	FetchedAt time.Time
}

// List returns all cache entries below the cache directory.
func List() ([]Entry, error) {
	root := config.CacheDir()
	var out []Entry
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		if d.IsDir() || strings.HasSuffix(p, ".meta.json") {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		e := Entry{Name: filepath.ToSlash(rel), Size: st.Size(), FetchedAt: st.ModTime()}
		if m, ok := readMeta(p); ok {
			e.FetchedAt = m.FetchedAt
		}
		out = append(out, e)
		return nil
	})
	return out, err
}

// Clear removes the whole cache directory.
func Clear() error { return os.RemoveAll(config.CacheDir()) }
