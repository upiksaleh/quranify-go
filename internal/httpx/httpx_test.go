package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func init() { Backoff = func(int) time.Duration { return time.Millisecond } }

func TestGetBytesRetriesAndStopsOn404(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.UserAgent(), "quranify/") {
			t.Errorf("user agent %q", r.UserAgent())
		}
		if r.URL.Path == "/missing" {
			calls.Add(1)
			http.NotFound(w, r)
			return
		}
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	b, err := GetBytes(context.Background(), srv.URL+"/x", time.Second)
	if err != nil || string(b) != "ok" {
		t.Fatalf("got %q %v", b, err)
	}
	calls.Store(0)
	if _, err := GetBytes(context.Background(), srv.URL+"/missing", time.Second); !IsNotFound(err) || calls.Load() != 1 {
		t.Fatalf("404 handling: %v calls=%d", err, calls.Load())
	}
}

func TestDownloadResumes(t *testing.T) {
	body := strings.Repeat("0123456789", 1000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "a.mp3", time.Time{}, strings.NewReader(body))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a", "001.mp3")
	os.MkdirAll(filepath.Dir(dest), 0o755)
	os.WriteFile(PartPath(dest), []byte(body[:4000]), 0o644)
	var seen int64
	st, n, err := Download(context.Background(), srv.URL+"/a.mp3", dest, 0, func(b, total int64) { seen += b })
	if err != nil || st != Downloaded || n != 6000 || seen != 6000 {
		t.Fatalf("st=%v n=%d seen=%d err=%v", st, n, seen, err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != body {
		t.Fatal("content mismatch")
	}
	if st, _, _ := Download(context.Background(), srv.URL+"/a.mp3", dest, 0, nil); st != Skipped {
		t.Fatalf("second run status %v", st)
	}
	if _, err := os.Stat(PartPath(dest)); !os.IsNotExist(err) {
		t.Fatal("part file left behind")
	}
}

func TestDownloadRefusesQuranify(t *testing.T) {
	st, _, err := Download(context.Background(), "https://media.quranify.pro/a.mp3", filepath.Join(t.TempDir(), "x"), 0, nil)
	if st != Failed || err == nil {
		t.Fatal("expected refusal")
	}
}

func TestHelpers(t *testing.T) {
	if n, ok := TotalFromContentRange("bytes 0-0/1234"); !ok || n != 1234 {
		t.Fatal("TotalFromContentRange")
	}
	if FormatBytes(1536) != "1.50 KiB" || FormatBytes(10) != "10 B" {
		t.Fatal(FormatBytes(1536))
	}
	if n, err := FreeBytes(t.TempDir()); err != nil || n <= 0 {
		t.Fatal("FreeBytes", err)
	}
}
