// Package library keeps favorites and play history in library.json. Only
// metadata is stored: kinds, ids and titles, never media URLs or files.
package library

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/config"
)

// MaxRecent is the history length.
const MaxRecent = 40

// Item kinds.
const (
	KindReciter    = "reciter"
	KindSurah      = "surah"
	KindCollection = "collection"
	KindStory      = "story"
	KindQari       = "qari" // MP3Quran reciter
)

// Item is a favorite or history entry. ID is a number or a slug.
type Item struct {
	Kind   string          `json:"kind"`
	ID     json.RawMessage `json:"id"`
	Title  string          `json:"title"`
	Added  string          `json:"added,omitempty"`
	Played string          `json:"played,omitempty"`
	Surah  int             `json:"surah,omitempty"`
}

// IntID returns the numeric id.
func (i Item) IntID() (int, bool) {
	var n int
	if err := json.Unmarshal(i.ID, &n); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal(i.ID, &s); err == nil {
		if n, err := strconv.Atoi(s); err == nil {
			return n, true
		}
	}
	return 0, false
}

// StringID returns the id as text.
func (i Item) StringID() string {
	var s string
	if err := json.Unmarshal(i.ID, &s); err == nil {
		return s
	}
	return strings.TrimSpace(string(i.ID))
}

// Key identifies an item as "kind:id".
func (i Item) Key() string { return i.Kind + ":" + i.StringID() }

// Key builds the key for kind and id (an int or a string).
func Key(kind string, id any) string { return Item{Kind: kind, ID: encode(id)}.Key() }

func encode(id any) json.RawMessage {
	b, err := json.Marshal(id)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

// Library holds favorites (newest first) and recent plays (newest first).
type Library struct {
	Favorites []Item `json:"favorites"`
	Recent    []Item `json:"recent"`
}

// Path is the library file location.
func Path() string { return config.LibraryPath() }

// LoadFrom reads a library; a missing or malformed file yields an empty one.
func LoadFrom(path string) *Library {
	l := &Library{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, l) != nil {
			l = &Library{}
		}
	}
	l.Favorites = valid(l.Favorites)
	l.Recent = valid(l.Recent)
	return l
}

func valid(items []Item) []Item {
	out := items[:0]
	for _, it := range items {
		if it.Kind != "" && len(it.ID) > 0 {
			it.Title = sanitize(it.Title)
			out = append(out, it)
		}
	}
	return out
}

// Load reads the default library. A legacy quranify library is imported
// together with the settings on first run.
func Load() *Library { return LoadFrom(Path()) }

// SaveTo writes the library atomically.
func (l *Library) SaveTo(path string) error {
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(path, append(b, '\n'), 0o644)
}

// Save writes the default library.
func (l *Library) Save() error { return l.SaveTo(Path()) }

func sanitize(title string) string {
	var keep []string
	for _, w := range strings.Fields(title) {
		lw := strings.ToLower(w)
		if strings.Contains(lw, "://") || strings.HasSuffix(lw, ".mp3") {
			continue
		}
		keep = append(keep, w)
	}
	return strings.Join(keep, " ")
}

func now() string { return strconv.FormatInt(time.Now().Unix(), 10) }

// IsFavorite reports whether kind/id is a favorite.
func (l *Library) IsFavorite(kind string, id any) bool {
	k := Key(kind, id)
	for _, it := range l.Favorites {
		if it.Key() == k {
			return true
		}
	}
	return false
}

// ToggleFavorite adds or removes a favorite and reports whether it is now a
// favorite.
func (l *Library) ToggleFavorite(kind string, id any, title string) bool {
	k := Key(kind, id)
	n := len(l.Favorites)
	l.Favorites = remove(l.Favorites, k)
	if len(l.Favorites) != n {
		return false
	}
	it := Item{Kind: kind, ID: encode(id), Title: sanitize(title), Added: now()}
	l.Favorites = append([]Item{it}, l.Favorites...)
	return true
}

// AddRecent records a play at the top of the history.
func (l *Library) AddRecent(kind string, id any, title string, surah int) {
	it := Item{Kind: kind, ID: encode(id), Title: sanitize(title), Played: now(), Surah: surah}
	l.Recent = append([]Item{it}, remove(l.Recent, it.Key())...)
	if len(l.Recent) > MaxRecent {
		l.Recent = l.Recent[:MaxRecent]
	}
}

// RemoveRecent deletes one history entry.
func (l *Library) RemoveRecent(kind string, id any) { l.Recent = remove(l.Recent, Key(kind, id)) }

// ClearRecent empties the history.
func (l *Library) ClearRecent() { l.Recent = nil }

func remove(items []Item, key string) []Item {
	out := make([]Item, 0, len(items))
	for _, it := range items {
		if it.Key() != key {
			out = append(out, it)
		}
	}
	return out
}
