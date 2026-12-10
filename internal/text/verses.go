package text

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
)

// Verse is one ayah with its translations.
type Verse struct {
	Surah  int    `json:"surah"`
	Ayah   int    `json:"ayah"`
	Arabic string `json:"arabic"`
	ID     string `json:"id"`
	EN     string `json:"en"`
}

// Store loads corpora once per process, preferring files from a local text
// bundle (written by "quranify text") over the download cache.
type Store struct {
	mu      sync.Mutex
	corpora map[string]Corpus
	// Roots are extra directories searched for text/sources/*.txt.
	Roots []string
}

// Default is the process-wide store.
var Default = &Store{}

// AddRoot registers a directory that may contain a text bundle.
func (s *Store) AddRoot(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.Roots {
		if r == dir {
			return
		}
	}
	s.Roots = append(s.Roots, dir)
}

func (s *Store) roots() []string {
	roots := append([]string{}, s.Roots...)
	if st, err := config.Load(); err == nil {
		roots = append(roots, st.OutPath())
	}
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, filepath.Join(wd, "quran-data"))
	}
	return roots
}

func (s *Store) localFile(name string) ([]byte, bool) {
	for _, root := range s.roots() {
		for _, p := range []string{filepath.Join(root, "text", "sources", name), filepath.Join(root, "sources", name)} {
			if b, err := os.ReadFile(p); err == nil && validCorpus(b) == nil {
				return b, true
			}
		}
	}
	return nil, false
}

// Cached reports whether a corpus is available without the network.
func (s *Store) Cached(key string) bool {
	s.mu.Lock()
	_, ok := s.corpora[key]
	s.mu.Unlock()
	return ok
}

func (s *Store) corpus(ctx context.Context, key, file string, fetch func(context.Context) ([]byte, error)) (Corpus, error) {
	s.mu.Lock()
	if c, ok := s.corpora[key]; ok {
		s.mu.Unlock()
		return c, nil
	}
	s.mu.Unlock()
	raw, ok := s.localFile(file)
	if !ok {
		var err error
		if raw, err = fetch(ctx); err != nil {
			return nil, err
		}
	}
	c := Parse(raw)
	s.mu.Lock()
	if s.corpora == nil {
		s.corpora = map[string]Corpus{}
	}
	s.corpora[key] = c
	s.mu.Unlock()
	return c, nil
}

// Script returns the Arabic corpus of a script.
func (s *Store) Script(ctx context.Context, script string) (Corpus, error) {
	return s.corpus(ctx, "script:"+script, SourceFile(script), func(c context.Context) ([]byte, error) { return FetchScript(c, script) })
}

// Translation returns a translation corpus.
func (s *Store) Translation(ctx context.Context, id string) (Corpus, error) {
	return s.corpus(ctx, "trans:"+id, "tanzil-"+id+".txt", func(c context.Context) ([]byte, error) { return FetchTranslation(c, id) })
}

// Surah returns the verses of surah n in the given script with Indonesian
// (Kemenag) and English (Saheeh International) translations. Missing
// translations are left empty rather than failing.
func (s *Store) Surah(ctx context.Context, n int, script string) ([]Verse, error) {
	if script == "" {
		script = "simple"
	}
	ar, err := s.Script(ctx, script)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("text.loadFailed"), err)
	}
	idc, _ := s.Translation(ctx, "id.indonesian")
	enc, _ := s.Translation(ctx, "en.sahih")
	var out []Verse
	for a := 1; ; a++ {
		k := Key{n, a}
		t, ok := ar[k]
		if !ok {
			break
		}
		out = append(out, Verse{Surah: n, Ayah: a, Arabic: t, ID: idc[k], EN: enc[k]})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s", i18n.T("text.noSurah", n))
	}
	return out, nil
}
