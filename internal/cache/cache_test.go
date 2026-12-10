package cache

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/upiksaleh/quranify-go/internal/httpx"
)

func TestFetchCachesRevalidatesAndServesStale(t *testing.T) {
	t.Setenv("QURANIFY_CACHE_DIR", t.TempDir())
	t.Setenv("QURANIFY_OFFLINE", "0")
	httpx.Backoff = func(int) time.Duration { return 0 }
	var hits, notModified atomic.Int32
	down := atomic.Bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.Header.Get("If-None-Match") == "v1" {
			notModified.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", "v1")
		w.Write([]byte("hello"))
	}))
	defer srv.Close()
	ctx := context.Background()
	b, info, err := Fetch(ctx, "a/b.json", srv.URL, Options{TTL: time.Hour})
	if err != nil || string(b) != "hello" || info.FromCache {
		t.Fatalf("first fetch: %q %+v %v", b, info, err)
	}
	if _, info, _ := Fetch(ctx, "a/b.json", srv.URL, Options{TTL: time.Hour}); !info.FromCache || hits.Load() != 1 {
		t.Fatal("fresh entry should not hit the network")
	}
	if _, info, _ := Fetch(ctx, "a/b.json", srv.URL, Options{TTL: time.Hour, Force: true}); !info.FromCache || notModified.Load() != 1 {
		t.Fatal("forced fetch should revalidate with ETag")
	}
	down.Store(true)
	b, info, err = Fetch(ctx, "a/b.json", srv.URL, Options{TTL: 0})
	if err != nil || string(b) != "hello" || !info.Stale {
		t.Fatalf("stale fallback: %q %+v %v", b, info, err)
	}
	t.Setenv("QURANIFY_OFFLINE", "1")
	if _, _, err := Fetch(ctx, "missing", srv.URL, Options{}); !errors.Is(err, ErrOffline) {
		t.Fatalf("offline: %v", err)
	}
	if list, _ := List(); len(list) != 1 {
		t.Fatalf("List = %v", list)
	}
}

func TestValidateRejectsBadData(t *testing.T) {
	t.Setenv("QURANIFY_CACHE_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) }))
	defer srv.Close()
	_, _, err := Fetch(context.Background(), "x", srv.URL, Options{Validate: func(b []byte) error { return errors.New("not json") }})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestJSONHelpers(t *testing.T) {
	t.Setenv("QURANIFY_CACHE_DIR", t.TempDir())
	WriteJSON("q/x.json", map[string]int{"a": 1})
	var m map[string]int
	fresh, ok := ReadJSON("q/x.json", time.Hour, &m)
	if !fresh || !ok || m["a"] != 1 {
		t.Fatal("ReadJSON")
	}
	if Path("../../etc/passwd") == "/etc/passwd" {
		t.Fatal("path traversal")
	}
}
