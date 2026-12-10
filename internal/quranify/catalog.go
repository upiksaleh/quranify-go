// Package quranify reads the public Quranify catalog (reciters, surahs,
// collections, groups and audio stories) and resolves stream-only playlists.
//
// The catalog snapshot is not compiled into quranify. It is downloaded on first
// use, cached on disk, revalidated daily with ETag and used offline when the
// network is unavailable.
package quranify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/names"
)

// DefaultCatalogURL is the published catalog snapshot. Override it with
// QURANIFY_CATALOG_URL.
const DefaultCatalogURL = "https://raw.githubusercontent.com/upiksaleh/quranify-rs/main/data/quranify_catalog.json"

// CatalogTTL is how long the catalog is used before it is revalidated.
const CatalogTTL = 24 * time.Hour

// Strings decodes a JSON array keeping only its string items; null is empty.
type Strings []string

// UnmarshalJSON implements json.Unmarshaler.
func (s *Strings) UnmarshalJSON(b []byte) error {
	var raw []any
	if err := json.Unmarshal(b, &raw); err != nil {
		*s = nil
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if str, ok := v.(string); ok {
			out = append(out, str)
		}
	}
	*s = out
	return nil
}

// Int decodes a number or numeric string; null or garbage is 0.
type Int int64

// UnmarshalJSON implements json.Unmarshaler.
func (n *Int) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		*n = Int(x)
	case string:
		i, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		*n = Int(i)
	default:
		*n = 0
	}
	return nil
}

// SiteLanguage is a language offered by quranify.pro.
type SiteLanguage struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Native string `json:"native"`
	Dir    string `json:"dir"`
	URL    string `json:"url"`
}

// SurahEntry links a surah number to Quranify's audio id.
type SurahEntry struct {
	SurahID     Int  `json:"surah_id"`
	SurahNumber Int  `json:"surah_number"`
	HLSReady    bool `json:"hls_ready"`
}

// Moshaf is a Quranify recording set.
type Moshaf struct {
	ID         Int          `json:"id"`
	Name       string       `json:"name"`
	Server     string       `json:"server"`
	MoshafType any          `json:"moshaf_type,omitempty"`
	SurahCount Int          `json:"surah_count"`
	SurahList  []SurahEntry `json:"surah_list"`
}

// CollectionTrack is one track of a surah collection.
type CollectionTrack struct {
	ID                  Int     `json:"id"`
	Title               string  `json:"title"`
	TitleOtherLanguages Strings `json:"title_other_languages"`
	SurahNumber         Int     `json:"surah_number"`
	AudioURL            string  `json:"audio_URL"`
	ReciterID           Int     `json:"reciter_id"`
	ReciterName         string  `json:"reciter_name"`
	IsClipOrSpecial     bool    `json:"is_clip_or_special"`
	CollectionSlug      string  `json:"collection_slug,omitempty"`
	CollectionTitle     string  `json:"collection_title,omitempty"`
}

// Reciter is a Quranify reciter.
type Reciter struct {
	ID                 int64             `json:"id"`
	Name               string            `json:"name"`
	NameOtherLanguages Strings           `json:"name_other_languages"`
	CountryCode        string            `json:"country_code"`
	CountryName        string            `json:"country_name"`
	PhotoURL           string            `json:"photo_url"`
	IsNew              bool              `json:"is_new"`
	HLSDone            bool              `json:"hls_done"`
	InMainIndex        bool              `json:"in_main_index"`
	Slug               string            `json:"slug"`
	Page               string            `json:"page"`
	Groups             Strings           `json:"groups"`
	RequestsCount      Int               `json:"requests_count"`
	Moshafs            []Moshaf          `json:"moshafs"`
	SurahNumbers       []int             `json:"surah_numbers"`
	SurahCount         Int               `json:"surah_count"`
	CollectionTracks   []CollectionTrack `json:"collection_tracks"`
	Access             string            `json:"access"`
	Reason             string            `json:"reason"`
	NameIsPlaceholder  bool              `json:"name_is_placeholder"`
}

// AccessKind says how a reciter can be listened to.
type AccessKind int

// Access kinds.
const (
	AccessStream AccessKind = iota
	AccessCollection
	AccessNone
)

// AccessKind classifies the reciter.
func (r *Reciter) AccessKind() AccessKind {
	switch r.Access {
	case "stream":
		return AccessStream
	case "stream_collection":
		return AccessCollection
	case "":
		if len(r.Moshafs) > 0 {
			return AccessStream
		}
		if len(r.CollectionTracks) > 0 {
			return AccessCollection
		}
	}
	return AccessNone
}

// Playable reports whether any public audio exists.
func (r *Reciter) Playable() bool { return r.AccessKind() != AccessNone }

// Riwayah lists the moshaf names.
func (r *Reciter) Riwayah() string {
	var parts []string
	for _, m := range r.Moshafs {
		if m.Name != "" {
			parts = append(parts, m.Name)
		}
	}
	return strings.Join(parts, ", ")
}

// HasSurah reports whether surah n can be played for this reciter.
func (r *Reciter) HasSurah(n int) bool {
	for _, s := range r.SurahNumbers {
		if s == n {
			return true
		}
	}
	for _, m := range r.Moshafs {
		for _, s := range m.SurahList {
			if int(s.SurahNumber) == n {
				return true
			}
		}
	}
	for _, t := range r.CollectionTracks {
		if int(t.SurahNumber) == n && t.AudioURL != "" {
			return true
		}
	}
	return false
}

// Surahs returns the playable surah numbers in order.
func (r *Reciter) Surahs() []int {
	seen := map[int]bool{}
	var out []int
	add := func(n int) {
		if n >= 1 && n <= 114 && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, s := range r.SurahNumbers {
		add(s)
	}
	for _, m := range r.Moshafs {
		for _, s := range m.SurahList {
			add(int(s.SurahNumber))
		}
	}
	for _, t := range r.CollectionTracks {
		if t.AudioURL != "" {
			add(int(t.SurahNumber))
		}
	}
	sortInts(out)
	return out
}

// Surah is Quranify's surah metadata.
type Surah struct {
	ID              int    `json:"id"`
	NameArabic      string `json:"nameArabic"`
	Transliteration string `json:"transliteration"`
	Translation     string `json:"translation"`
	RevelationType  string `json:"revelationType"`
	TotalVerses     int    `json:"totalVerses"`
	TranslationID   string `json:"translation_id,omitempty"`
}

// SurahCollection is a playlist of surahs.
type SurahCollection struct {
	ID                  Int               `json:"id"`
	Slug                string            `json:"slug"`
	Title               string            `json:"title"`
	TitleOtherLanguages Strings           `json:"title_other_languages"`
	Subtitle            string            `json:"subtitle"`
	Description         string            `json:"description"`
	CoverURL            string            `json:"cover_url"`
	IsSpecial           bool              `json:"is_special"`
	TrackCount          int               `json:"track_count"`
	Tracks              []CollectionTrack `json:"tracks"`
	Page                string            `json:"page"`
}

// ReciterCollection is a group of reciters ("Top Reciters", "From Egypt").
type ReciterCollection struct {
	ID                  Int     `json:"id"`
	Slug                string  `json:"slug"`
	Title               string  `json:"title"`
	TitleOtherLanguages Strings `json:"title_other_languages"`
	ReciterIDs          []int64 `json:"reciter_ids"`
	Page                string  `json:"page"`
}

// Story is a prophet story; only a free preview can be streamed.
type Story struct {
	ID            int64             `json:"id"`
	Title         string            `json:"title"`
	Description   string            `json:"description"`
	IsFree        bool              `json:"is_free"`
	CoverURL      string            `json:"cover_url"`
	Slug          string            `json:"slug"`
	Languages     []any             `json:"languages"`
	FreeAudioURLs map[string]string `json:"free_audio_urls"`
	Access        string            `json:"access"`
}

// IsFreePreview reports whether a free preview exists.
func (s *Story) IsFreePreview() bool { return s.IsFree || s.Access == "free" }

// Catalog is the full Quranify catalog.
type Catalog struct {
	Source             string              `json:"source"`
	RetrievedFrom      string              `json:"retrieved_from"`
	SiteLanguages      []SiteLanguage      `json:"site_languages"`
	Reciters           []Reciter           `json:"reciters"`
	Surahs             []Surah             `json:"surahs"`
	SurahCollections   []SurahCollection   `json:"surah_collections"`
	ReciterCollections []ReciterCollection `json:"reciter_collections"`
	AudioStories       []Story             `json:"audio_stories"`
	ReciterPageSlugs   []string            `json:"reciter_page_slugs"`
	Stats              map[string]any      `json:"stats"`
	HelpPagesEN        []any               `json:"help_pages_en"`
	BlogPostsEN        []any               `json:"blog_posts_en"`
}

// Reciter finds a reciter by id.
func (c *Catalog) Reciter(id int64) *Reciter {
	for i := range c.Reciters {
		if c.Reciters[i].ID == id {
			return &c.Reciters[i]
		}
	}
	return nil
}

// Surah finds a surah by number.
func (c *Catalog) Surah(n int) *Surah {
	if n >= 1 && n <= len(c.Surahs) && c.Surahs[n-1].ID == n {
		return &c.Surahs[n-1]
	}
	for i := range c.Surahs {
		if c.Surahs[i].ID == n {
			return &c.Surahs[i]
		}
	}
	return nil
}

// Group finds a reciter collection by slug.
func (c *Catalog) Group(slug string) *ReciterCollection {
	for i := range c.ReciterCollections {
		if c.ReciterCollections[i].Slug == slug {
			return &c.ReciterCollections[i]
		}
	}
	return nil
}

// Collection finds a surah collection by slug (or a unique prefix / name).
func (c *Catalog) Collection(query string) *SurahCollection {
	q := strings.ToLower(strings.TrimSpace(query))
	for i := range c.SurahCollections {
		if c.SurahCollections[i].Slug == q {
			return &c.SurahCollections[i]
		}
	}
	var hit *SurahCollection
	for i := range c.SurahCollections {
		col := &c.SurahCollections[i]
		if strings.HasPrefix(col.Slug, q) || names.Match(query, col.Title) {
			if hit != nil {
				return nil
			}
			hit = col
		}
	}
	return hit
}

// Stat returns a numeric statistic.
func (c *Catalog) Stat(key string) int {
	if v, ok := c.Stats[key].(float64); ok {
		return int(v)
	}
	return 0
}

// Validate checks that data decodes into a usable catalog.
func Validate(data []byte) error {
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return err
	}
	if len(c.Reciters) == 0 || len(c.Surahs) == 0 {
		return errors.New("catalog has no reciters or surahs")
	}
	return nil
}

// CatalogURL is the configured catalog source.
func CatalogURL() string {
	if v, ok := config.Env("CATALOG_URL"); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return DefaultCatalogURL
}

var (
	mu       sync.Mutex
	loaded   *Catalog
	loadInfo cache.Info
)

// Load returns the catalog, downloading it on first use. Subsequent calls in
// the same process reuse the parsed copy unless refresh is set.
func Load(ctx context.Context, refresh bool) (*Catalog, cache.Info, error) {
	mu.Lock()
	defer mu.Unlock()
	if loaded != nil && !refresh {
		return loaded, loadInfo, nil
	}
	raw, info, err := cache.Fetch(ctx, "quranify/catalog.json", CatalogURL(), cache.Options{
		TTL: CatalogTTL, Force: refresh, Validate: Validate, Timeout: 90 * time.Second,
	})
	if err != nil {
		return nil, info, fmt.Errorf("%s: %w", i18n.T("quranify.loadFailed"), err)
	}
	var c Catalog
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, info, err
	}
	loaded, loadInfo = &c, info
	return loaded, info, nil
}

// SetForTesting installs a catalog without network access.
func SetForTesting(c *Catalog) {
	mu.Lock()
	loaded = c
	mu.Unlock()
}

// Types accepted by "quranify list-quranify".
var Types = []string{"languages", "reciters", "surahs", "collections", "reciter-collections", "stories", "help", "blog"}

// CanonicalType normalises a type name; ok is false for unknown names.
func CanonicalType(t string) (string, bool) {
	switch strings.ToLower(strings.ReplaceAll(t, "_", "-")) {
	case "language", "languages":
		return "languages", true
	case "reciter", "reciters", "qari":
		return "reciters", true
	case "surah", "surahs":
		return "surahs", true
	case "collection", "collections", "surah-collections", "playlists":
		return "collections", true
	case "reciter-collection", "reciter-collections", "groups", "group":
		return "reciter-collections", true
	case "story", "stories", "audio-stories":
		return "stories", true
	case "help":
		return "help", true
	case "blog":
		return "blog", true
	case "all", "":
		return "all", true
	}
	return "", false
}

// Items returns the list for a canonical type (for JSON output).
func (c *Catalog) Items(typ string) any {
	switch typ {
	case "languages":
		return c.SiteLanguages
	case "reciters":
		return c.Reciters
	case "surahs":
		return c.Surahs
	case "collections":
		return c.SurahCollections
	case "reciter-collections":
		return c.ReciterCollections
	case "stories":
		return c.AudioStories
	case "help":
		return nonNil(c.HelpPagesEN)
	case "blog":
		return nonNil(c.BlogPostsEN)
	}
	return []any{}
}

func nonNil(v []any) []any {
	if v == nil {
		return []any{}
	}
	return v
}

// FindReciter resolves an id or name, preferring exact names and reciters of
// the main index.
func (c *Catalog) FindReciter(query string) *Reciter {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	if id, err := strconv.ParseInt(q, 10, 64); err == nil {
		return c.Reciter(id)
	}
	ql := strings.ToLower(q)
	for i := range c.Reciters {
		if strings.ToLower(c.Reciters[i].Name) == ql {
			return &c.Reciters[i]
		}
	}
	var hits []*Reciter
	for i := range c.Reciters {
		r := &c.Reciters[i]
		if names.Match(q, append([]string{r.Name, r.Slug}, r.NameOtherLanguages...)...) {
			hits = append(hits, r)
		}
	}
	for _, h := range hits {
		if h.InMainIndex {
			return h
		}
	}
	if len(hits) > 0 {
		return hits[0]
	}
	return nil
}

// FindStory resolves an id, slug or title.
func FindStory(query string, stories []Story) *Story {
	q := strings.TrimSpace(query)
	if id, err := strconv.ParseInt(q, 10, 64); err == nil {
		for i := range stories {
			if stories[i].ID == id {
				return &stories[i]
			}
		}
	}
	ql := strings.ToLower(q)
	for i := range stories {
		s := &stories[i]
		blob := strings.ToLower(fmt.Sprintf("%s %s %d", s.Title, s.Slug, s.ID))
		if strings.Contains(blob, ql) || names.Match(q, s.Title, s.Slug) {
			return s
		}
	}
	return nil
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
