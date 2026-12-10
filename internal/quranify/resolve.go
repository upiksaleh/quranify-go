package quranify

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/quran"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// Status of a stream resolution.
type Status int

// Resolution statuses.
const (
	OK Status = iota
	Gated
	NotFound
	Failed
)

// Resolution is the result of turning a reciter, collection or story into
// stream tracks.
type Resolution struct {
	Status  Status
	Tracks  []track.Track
	Message string
	Missing []int
}

// OK reports whether there is something to play.
func (r Resolution) OK() bool { return r.Status == OK && len(r.Tracks) > 0 }

func fail(s Status, msg string) Resolution { return Resolution{Status: s, Message: msg} }

func gated() Resolution { return fail(Gated, i18n.T("quranify.gated")) }

func surahNames(n int) (string, string) {
	if s, ok := quran.Get(n); ok {
		return s.Name, s.Arabic
	}
	return "", ""
}

func newTrack(reciterID int64, reciterName string, moshafID int64, moshafName string, surah int, title, arabic, source string) track.Track {
	if reciterName == "" {
		reciterName = "Quranify"
	}
	return track.Track{
		ReciterID: reciterID, ReciterName: reciterName, MoshafID: moshafID, MoshafName: moshafName,
		Surah: surah, SurahName: title, SurahNameAr: arabic, Source: source, Origin: track.Quranify, Riwayah: moshafName,
	}
}

func contains(list []int, n int) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}

func tracksFromCollection(r *Reciter, surahs []int) Resolution {
	var out []track.Track
	for _, t := range r.CollectionTracks {
		if t.AudioURL == "" {
			continue
		}
		n := int(t.SurahNumber)
		if len(surahs) > 0 && !contains(surahs, n) {
			continue
		}
		name, ar := surahNames(n)
		if t.Title != "" {
			name = t.Title
		}
		label := t.CollectionTitle
		if label == "" {
			label = i18n.T("quranify.collection")
		}
		out = append(out, newTrack(r.ID, r.Name, 0, label, n, name, ar, t.AudioURL))
	}
	if len(out) == 0 {
		return fail(NotFound, i18n.T("quranify.noCollectionTracks", r.Name))
	}
	return Resolution{Status: OK, Tracks: out}
}

// ReciterMoshafs returns the moshafs of a reciter, reading its public page
// when the catalog does not include them.
func (c *Catalog) ReciterMoshafs(ctx context.Context, r *Reciter) ([]Moshaf, error) {
	if len(r.Moshafs) > 0 || r.Access != "" {
		return r.Moshafs, nil
	}
	key := "quranify/reciters/" + strconv.FormatInt(r.ID, 10) + ".json"
	var cached struct {
		Moshafs []Moshaf `json:"moshafs"`
	}
	fresh, ok := cache.ReadJSON(key, PageCacheTTL, &cached)
	if ok && fresh && len(cached.Moshafs) > 0 {
		return cached.Moshafs, nil
	}
	slug := GuessReciterSlug(r, c.ReciterPageSlugs)
	if slug == "" {
		if r.Reason != "" {
			return nil, errors.New(r.Reason)
		}
		return nil, fmt.Errorf("%s", i18n.T("quranify.noPage", r.Name, r.ID))
	}
	html, err := FetchHTML(ctx, ReciterPageURL(slug, "en"), "reciter-"+slug)
	if err == nil {
		var moshafs []Moshaf
		if moshafs, err = ParseReciterPage(html); err == nil {
			_ = cache.WriteJSON(key, map[string]any{"id": r.ID, "slug": slug, "moshafs": moshafs})
			return moshafs, nil
		}
	}
	if ok && len(cached.Moshafs) > 0 && !errors.Is(err, ErrGated) {
		return cached.Moshafs, nil
	}
	return nil, err
}

// ResolveWithMoshafs builds tracks for the wanted surahs (all when empty).
func (c *Catalog) ResolveWithMoshafs(r *Reciter, moshafs []Moshaf, surahs []int, moshafID int64) Resolution {
	if r.AccessKind() == AccessNone && len(moshafs) == 0 {
		return fail(NotFound, orDefault(r.Reason, i18n.T("quranify.noAudio")))
	}
	var usable []*Moshaf
	for i := range moshafs {
		if moshafs[i].Server != "" && len(moshafs[i].SurahList) > 0 {
			usable = append(usable, &moshafs[i])
		}
	}
	if len(usable) == 0 {
		if len(r.CollectionTracks) > 0 {
			return tracksFromCollection(r, surahs)
		}
		return fail(NotFound, orDefault(r.Reason, i18n.T("quranify.noAudio")))
	}
	m := usable[0]
	for _, u := range usable {
		if moshafID != 0 && int64(u.ID) == moshafID {
			m = u
		}
	}
	byNum := map[int]SurahEntry{}
	var nums []int
	for _, s := range m.SurahList {
		n := int(s.SurahNumber)
		if _, dup := byNum[n]; !dup {
			nums = append(nums, n)
		}
		byNum[n] = s
	}
	sort.Ints(nums)
	wanted := surahs
	if len(wanted) == 0 {
		wanted = nums
	}
	res := Resolution{Status: OK}
	for _, n := range wanted {
		row, ok := byNum[n]
		if !ok {
			res.Missing = append(res.Missing, n)
			continue
		}
		name, ar := surahNames(n)
		res.Tracks = append(res.Tracks, newTrack(r.ID, r.Name, int64(m.ID), m.Name, n, name, ar, StreamURL(m.Server, int64(row.SurahID))))
	}
	if len(res.Tracks) == 0 {
		res.Status = NotFound
		res.Message = i18n.T("quranify.surahUnavailableFor", r.Name, fmt.Sprint(res.Missing))
		return res
	}
	if len(res.Missing) > 0 {
		res.Message = i18n.T("quranify.surahUnavailable", fmt.Sprint(res.Missing))
	}
	return res
}

func orDefault(s, def string) string {
	if s != "" {
		return s
	}
	return def
}

// ResolveReciter resolves a reciter query and surah list to stream tracks.
func (c *Catalog) ResolveReciter(ctx context.Context, query string, surahs []int, moshafID int64) Resolution {
	r := c.FindReciter(query)
	if r == nil {
		return fail(NotFound, i18n.T("quranify.reciterNotFound", query))
	}
	return c.ResolveReciterTracks(ctx, r, surahs, moshafID)
}

// ResolveReciterTracks resolves surahs of a known reciter.
func (c *Catalog) ResolveReciterTracks(ctx context.Context, r *Reciter, surahs []int, moshafID int64) Resolution {
	if r.AccessKind() == AccessNone && len(r.Moshafs) == 0 && r.Access != "" {
		return c.ResolveWithMoshafs(r, r.Moshafs, surahs, moshafID)
	}
	if r.AccessKind() == AccessCollection && len(r.Moshafs) == 0 {
		return tracksFromCollection(r, surahs)
	}
	moshafs, err := c.ReciterMoshafs(ctx, r)
	switch {
	case errors.Is(err, ErrGated):
		return gated()
	case err != nil && len(r.CollectionTracks) > 0:
		return tracksFromCollection(r, surahs)
	case err != nil:
		return fail(NotFound, err.Error())
	}
	return c.ResolveWithMoshafs(r, moshafs, surahs, moshafID)
}

// CollectionTracks converts a collection to tracks; gatedCount counts tracks
// without a public URL.
func CollectionTracks(col *SurahCollection) (tracks []track.Track, gatedCount int) {
	for _, t := range col.Tracks {
		if t.AudioURL == "" {
			gatedCount++
			continue
		}
		n := int(t.SurahNumber)
		name, ar := surahNames(n)
		if t.Title != "" {
			name = t.Title
		}
		tracks = append(tracks, newTrack(int64(t.ReciterID), t.ReciterName, 0, col.Title, n, name, ar, t.AudioURL))
	}
	return tracks, gatedCount
}

// ResolveCollection resolves a surah collection by slug or name, reading its
// public page when the catalog has no audio URLs for it.
func (c *Catalog) ResolveCollection(ctx context.Context, query string) Resolution {
	col := c.Collection(query)
	slug := query
	if col != nil {
		slug = col.Slug
	}
	needsFetch := col == nil
	if col != nil {
		needsFetch = true
		for _, t := range col.Tracks {
			if t.AudioURL != "" {
				needsFetch = false
				break
			}
		}
	}
	if needsFetch {
		key := "quranify/collections/" + slug + ".json"
		var cached SurahCollection
		fresh, ok := cache.ReadJSON(key, PageCacheTTL, &cached)
		switch {
		case ok && fresh && len(cached.Tracks) > 0:
			col = &cached
		default:
			url := CollectionPageURL(slug, "en")
			html, err := FetchHTML(ctx, url, "collection-"+slug)
			if err == nil {
				s, title, tracks, perr := ParseCollectionPage(html)
				err = perr
				if perr == nil && len(tracks) > 0 {
					fetched := SurahCollection{Slug: orDefault(s, slug), Title: orDefault(title, slug), TrackCount: len(tracks), Tracks: tracks, Page: url}
					_ = cache.WriteJSON(key, fetched)
					col = &fetched
				}
			}
			if col == nil && ok && len(cached.Tracks) > 0 {
				col = &cached
			}
			if errors.Is(err, ErrGated) {
				return gated()
			}
			if col == nil && err != nil {
				return fail(Failed, err.Error())
			}
		}
	}
	if col == nil {
		return fail(NotFound, i18n.T("quranify.collectionNotFound", query))
	}
	tracks, gatedCount := CollectionTracks(col)
	if len(tracks) == 0 {
		if gatedCount > 0 {
			return gated()
		}
		return fail(NotFound, i18n.T("quranify.collectionNoAudio", col.Slug))
	}
	return Resolution{Status: OK, Tracks: tracks}
}

// ResolveStoryPreview returns the free preview of a story in audioLang
// (falling back to English, then any language).
func ResolveStoryPreview(s *Story, audioLang string) Resolution {
	url := s.FreeAudioURLs[audioLang]
	if url == "" {
		url = s.FreeAudioURLs["en"]
	}
	if url == "" {
		keys := make([]string, 0, len(s.FreeAudioURLs))
		for k := range s.FreeAudioURLs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) > 0 {
			url = s.FreeAudioURLs[keys[0]]
		}
	}
	if url == "" {
		return gated()
	}
	t := newTrack(0, "Quranify Stories", 0, "audio-stories", 0, i18n.T("quranify.storyTitle", s.Title), "", url)
	return Resolution{Status: OK, Tracks: []track.Track{t}, Message: i18n.T("quranify.freePreview")}
}

// ResolveStory resolves a story query to its free preview.
func (c *Catalog) ResolveStory(ctx context.Context, query, audioLang string) Resolution {
	stories := c.AudioStories
	if len(stories) == 0 {
		fresh, ok := cache.ReadJSON("quranify/stories.json", PageCacheTTL, &stories)
		if !ok || !fresh || len(stories) == 0 {
			html, err := FetchHTML(ctx, HomeURL("en"), "home-en")
			switch {
			case errors.Is(err, ErrGated):
				return gated()
			case err != nil && len(stories) == 0:
				return fail(Failed, err.Error())
			case err == nil:
				stories = ParseStoriesFromHome(html)
				_ = cache.WriteJSON("quranify/stories.json", stories)
			}
		}
	}
	s := FindStory(query, stories)
	if s == nil {
		return fail(NotFound, i18n.T("quranify.storyNotFound", query))
	}
	return ResolveStoryPreview(s, audioLang)
}
