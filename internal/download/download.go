// Package download plans and runs resumable parallel downloads of MP3Quran
// recitations.
package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/httpx"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/policy"
)

// FolderName is "<reciter id>_<moshaf id>_<slug>", e.g.
// "123_123_mishary-alafasy-murattal".
func FolderName(r *mp3quran.Reciter, m *mp3quran.Moshaf) string {
	base := r.NameEN
	if base == "" {
		base = r.Name
	}
	style := m.Style
	if style == "" {
		style = "moshaf"
	}
	return fmt.Sprintf("%d_%d_%s", r.ID, m.ID, names.Slugify(base+"-"+style, fmt.Sprintf("r%d", r.ID)))
}

// Job is one file to download.
type Job struct {
	URL     string
	Path    string
	Folder  string
	Reciter *mp3quran.Reciter
	Moshaf  *mp3quran.Moshaf
	Surah   int
}

// Display is the short name shown in progress output.
func (j Job) Display() string { return fmt.Sprintf("%s/%03d.mp3", filepath.Base(j.Folder), j.Surah) }

// Plan creates jobs for the given surahs of a moshaf below outDir/audio.
func Plan(r *mp3quran.Reciter, m *mp3quran.Moshaf, surahs []int, outDir string) ([]Job, error) {
	server := m.Server
	if !strings.HasSuffix(server, "/") {
		server += "/"
	}
	if policy.IsQuranifyMedia(server) || strings.Contains(strings.ToLower(server), "quranify.") {
		return nil, policy.DownloadError()
	}
	folder := filepath.Join(outDir, "audio", FolderName(r, m))
	jobs := make([]Job, 0, len(surahs))
	for _, s := range surahs {
		jobs = append(jobs, Job{URL: fmt.Sprintf("%s%03d.mp3", server, s), Path: filepath.Join(folder, fmt.Sprintf("%03d.mp3", s)),
			Folder: folder, Reciter: r, Moshaf: m, Surah: s})
	}
	return jobs, nil
}

// Dedup removes jobs with the same destination, keeping the first position
// and the last definition.
func Dedup(jobs []Job) []Job {
	idx := map[string]int{}
	var out []Job
	for _, j := range jobs {
		if i, ok := idx[j.Path]; ok {
			out[i] = j
			continue
		}
		idx[j.Path] = len(out)
		out = append(out, j)
	}
	return out
}

// WriteMeta writes meta.json describing a downloaded moshaf folder.
func WriteMeta(folder string, r *mp3quran.Reciter, m *mp3quran.Moshaf, surahs []int) error {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	files := map[string]any{}
	downloaded := []int{}
	for _, s := range surahs {
		name := fmt.Sprintf("%03d.mp3", s)
		if st, err := os.Stat(filepath.Join(folder, name)); err == nil {
			files[fmt.Sprintf("%03d", s)] = map[string]any{"filename": name, "bytes": st.Size()}
			downloaded = append(downloaded, s)
		}
	}
	meta := map[string]any{
		"reciter_id": r.ID, "reciter_name": r.Name, "reciter_name_en": r.NameEN,
		"moshaf_id": m.ID, "moshaf_name": m.Name, "riwayah": m.Riwayah, "style": m.Style, "server": m.Server,
		"source": "https://mp3quran.net/api/v3/reciters", "available_surahs": nonNil(m.SurahList),
		"requested_surahs": nonNil(surahs), "downloaded_surahs": downloaded, "complete_moshaf": m.Complete, "files": files,
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(filepath.Join(folder, "meta.json"), raw, 0o644)
}

func nonNil(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}

// Counts summarises a run.
type Counts struct {
	OK, Skipped, Failed, Stopped, Total int
	Bytes                               int64
	// Halted is set when the run stopped itself because free disk space
	// ran low.
	Halted bool
}

// EventKind identifies progress events.
type EventKind int

// Progress event kinds.
const (
	EventStarted EventKind = iota
	EventBytes
	EventDone
	EventLog
)

// Event reports progress. Index refers to the job list passed to Run.
type Event struct {
	Kind     EventKind
	Index    int
	Delta    int64
	Expected int64
	Done     int
	Total    int
	Status   httpx.DownloadStatus
	Written  int64
	Err      error
	Message  string
}

// Options configure Run.
type Options struct {
	Workers   int
	MinFreeGB float64
	// Progress receives events; it is called from several goroutines.
	Progress func(Event)
}

// Run downloads jobs with a bounded worker pool. It stops starting new files
// when free disk space drops below MinFreeGB or ctx is cancelled, and writes
// meta.json for every folder touched.
func Run(ctx context.Context, jobs []Job, opt Options) Counts {
	emit := opt.Progress
	if emit == nil {
		emit = func(Event) {}
	}
	counts := Counts{Total: len(jobs)}
	if len(jobs) == 0 {
		return counts
	}
	workers := min(max(opt.Workers, 1), 16)
	minBytes := int64(max(opt.MinFreeGB, 0) * (1 << 30))
	diskOK := func() bool {
		if minBytes <= 0 {
			return true
		}
		free, err := httpx.FreeBytes(jobs[0].Folder)
		return err != nil || free >= minBytes
	}
	if !diskOK() {
		emit(Event{Kind: EventLog, Message: i18n.T("download.lowDisk", opt.MinFreeGB)})
		counts.Stopped = len(jobs)
		return counts
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var done atomic.Int32
	var lowDisk atomic.Bool
	queue := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				job := jobs[i]
				var st httpx.DownloadStatus
				var written int64
				var err error
				switch {
				case ctx.Err() != nil:
					st = httpx.Stopped
				case !diskOK():
					if !lowDisk.Swap(true) {
						emit(Event{Kind: EventLog, Message: i18n.T("download.lowDiskRun")})
					}
					cancel()
					st, err = httpx.Stopped, errors.New(i18n.T("download.diskShort"))
				default:
					emit(Event{Kind: EventStarted, Index: i})
					st, written, err = httpx.Download(ctx, job.URL, job.Path, 0, func(n, total int64) {
						emit(Event{Kind: EventBytes, Index: i, Delta: n, Expected: total})
					})
				}
				mu.Lock()
				switch st {
				case httpx.Downloaded:
					counts.OK++
				case httpx.Skipped:
					counts.Skipped++
				case httpx.Failed:
					counts.Failed++
				case httpx.Stopped:
					counts.Stopped++
				}
				counts.Bytes += written
				mu.Unlock()
				emit(Event{Kind: EventDone, Index: i, Done: int(done.Add(1)), Total: len(jobs), Status: st, Written: written, Err: err})
			}
		}()
	}
	for i := range jobs {
		queue <- i
	}
	close(queue)
	wg.Wait()
	counts.Halted = lowDisk.Load()
	type folderInfo struct {
		r      *mp3quran.Reciter
		m      *mp3quran.Moshaf
		surahs []int
	}
	folders := map[string]*folderInfo{}
	for _, j := range jobs {
		fi := folders[j.Folder]
		if fi == nil {
			fi = &folderInfo{r: j.Reciter, m: j.Moshaf}
			folders[j.Folder] = fi
		}
		fi.surahs = append(fi.surahs, j.Surah)
	}
	keys := make([]string, 0, len(folders))
	for k := range folders {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fi := folders[k]
		if err := WriteMeta(k, fi.r, fi.m, fi.surahs); err != nil {
			emit(Event{Kind: EventLog, Message: i18n.T("download.metaFailed", err)})
		}
	}
	return counts
}

// StatusLabel is the localised name of a download status.
func StatusLabel(s httpx.DownloadStatus) string {
	switch s {
	case httpx.Downloaded:
		return i18n.T("download.ok")
	case httpx.Skipped:
		return i18n.T("download.skip")
	case httpx.Stopped:
		return i18n.T("download.stopped")
	}
	return i18n.T("download.fail")
}
