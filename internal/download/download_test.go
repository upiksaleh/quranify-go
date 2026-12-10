package download

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/upiksaleh/quranify-go/internal/mp3quran"
)

func TestPlanRunAndMeta(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/002.mp3") {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "x.mp3", time.Time{}, strings.NewReader(strings.Repeat("a", 2048)))
	}))
	defer srv.Close()
	rec := &mp3quran.Reciter{ID: 123, Name: "Mishary Alafasy", NameEN: "Mishary Alafasy"}
	m := &mp3quran.Moshaf{ID: 123, Name: "Murattal", Style: "murattal", Server: srv.URL + "/afs", SurahList: []int{1, 2, 3}, Complete: false}
	out := t.TempDir()
	jobs, err := Plan(rec, m, []int{1, 2, 3, 1}, out)
	if err != nil || len(jobs) != 4 {
		t.Fatal(err)
	}
	jobs = Dedup(jobs)
	if len(jobs) != 3 || filepath.Base(jobs[0].Folder) != "123_123_mishary-alafasy-murattal" || jobs[1].Display() != "123_123_mishary-alafasy-murattal/002.mp3" {
		t.Fatalf("%+v", jobs)
	}
	var mu sync.Mutex
	var events int
	c := Run(context.Background(), jobs, Options{Workers: 2, Progress: func(Event) {
		mu.Lock()
		events++
		mu.Unlock()
	}})
	if c.OK != 2 || c.Failed != 1 || c.Bytes != 4096 || events == 0 {
		t.Fatalf("%+v", c)
	}
	raw, _ := os.ReadFile(filepath.Join(jobs[0].Folder, "meta.json"))
	var meta map[string]any
	json.Unmarshal(raw, &meta)
	if d := meta["downloaded_surahs"].([]any); len(d) != 2 {
		t.Fatalf("meta: %s", raw)
	}
	if c := Run(context.Background(), jobs[:1], Options{}); c.Skipped != 1 {
		t.Fatalf("second run %+v", c)
	}
	if c := Run(context.Background(), jobs[:1], Options{MinFreeGB: 1e9}); c.Stopped != 1 {
		t.Fatalf("disk guard %+v", c)
	}
}

func TestPlanRefusesQuranify(t *testing.T) {
	_, err := Plan(&mp3quran.Reciter{ID: 1}, &mp3quran.Moshaf{Server: "https://media.quranify.pro/audio/reciter_audios/1/1/"}, []int{1}, t.TempDir())
	if err == nil {
		t.Fatal("expected refusal")
	}
}
