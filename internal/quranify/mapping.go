package quranify

import (
	"fmt"
	"math"
	"strings"

	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/names"
)

// NameThreshold is the minimum similarity for a name-only match that is
// confirmed by the family name.
const NameThreshold = 0.45

// OnlyNote marks items with no open equivalent.
const OnlyNote = "quranify only, view on quranify.pro"

// ReciterMap links a Quranify reciter to an MP3Quran reciter, if any.
type ReciterMap struct {
	Status         string  `json:"status"` // "mapped" or "quranify_only"
	Source         string  `json:"source,omitempty"`
	Score          float64 `json:"score"`
	Reason         string  `json:"reason"`
	MP3ReciterID   int64   `json:"mp3quran_reciter_id,omitempty"`
	MP3ReciterName string  `json:"mp3quran_reciter_name,omitempty"`
	MoshafID       int64   `json:"moshaf_id,omitempty"`
	MoshafName     string  `json:"moshaf_name,omitempty"`
	SurahCount     int     `json:"surah_count,omitempty"`
	Complete       bool    `json:"complete,omitempty"`
	Server         string  `json:"server,omitempty"`
	Page           string  `json:"page,omitempty"`
	Note           string  `json:"note,omitempty"`
}

// Mapped reports whether an open equivalent was found.
func (m ReciterMap) Mapped() bool { return m.Status == "mapped" }

// TrackMap links a collection track to an MP3Quran URL, if any.
type TrackMap struct {
	Status         string `json:"status"`
	Source         string `json:"source,omitempty"`
	MP3ReciterID   int64  `json:"mp3quran_reciter_id,omitempty"`
	MP3ReciterName string `json:"mp3quran_reciter_name,omitempty"`
	MoshafID       int64  `json:"moshaf_id,omitempty"`
	SurahNumber    int    `json:"surah_number,omitempty"`
	URL            string `json:"url,omitempty"`
	Reason         string `json:"reason"`
	Page           string `json:"page,omitempty"`
	Note           string `json:"note,omitempty"`
}

// Mapped reports whether an open equivalent was found.
func (m TrackMap) Mapped() bool { return m.Status == "mapped" }

func round3(x float64) float64 { return math.Round(x*1000) / 1000 }

// ReciterPage is the public page of a reciter or the reciter index.
func ReciterPage(r *Reciter) string {
	if r.Page != "" {
		return r.Page
	}
	return Base + "/en/reciters"
}

// MapReciter finds the MP3Quran reciter for a Quranify reciter. A shared id
// needs a plausible name; otherwise the name must match closely and share the
// family name, or match almost exactly.
func MapReciter(qf *Reciter, mp3 *mp3quran.Catalog) ReciterMap {
	name := qf.Name
	usable := name != "" && !qf.NameIsPlaceholder
	var best *mp3quran.Reciter
	bestScore, reason, byID := 0.0, "", false
	if usable {
		if cand, ok := mp3.Reciter(qf.ID); ok {
			if s := max(names.Similarity(name, cand.Name), names.Similarity(name, cand.NameEN)); s >= 0.35 {
				best, bestScore, reason, byID = cand, max(s, 0.85), "same id and name as MP3Quran", true
			}
		}
		for i := range mp3.Reciters {
			rec := &mp3.Reciters[i]
			s := names.Similarity(name, rec.Name)
			if rec.NameEN != "" {
				s = max(s, names.Similarity(name, rec.NameEN))
			}
			if s > bestScore {
				best, bestScore, reason, byID = rec, s, "name match", false
			}
		}
	}
	accept := false
	if best != nil {
		lastOK := names.LastNamesMatch(name, best.Name) || names.LastNamesMatch(name, best.NameEN)
		switch {
		case byID:
			accept = true
		case lastOK && bestScore >= NameThreshold:
			accept, reason = true, reason+" + family name"
		case bestScore >= 0.93:
			accept = true
		}
	}
	if !accept {
		score := 0.0
		if best != nil {
			score = round3(bestScore)
		}
		return ReciterMap{Status: "quranify_only", Score: score, Reason: "no confident name match on MP3Quran", Page: ReciterPage(qf), Note: OnlyNote}
	}
	m := ReciterMap{Status: "mapped", Source: "mp3quran", Score: round3(bestScore), Reason: reason, MP3ReciterID: best.ID, MP3ReciterName: best.Name}
	if p := best.Preferred(); p != nil {
		m.MoshafID, m.MoshafName, m.SurahCount, m.Complete, m.Server = p.ID, p.Name, p.SurahCount, p.Complete, p.Server
	}
	return m
}

// BuildReciterMaps maps every reciter of the catalog.
func BuildReciterMaps(qf *Catalog, mp3 *mp3quran.Catalog) map[int64]ReciterMap {
	out := make(map[int64]ReciterMap, len(qf.Reciters))
	for i := range qf.Reciters {
		out[qf.Reciters[i].ID] = MapReciter(&qf.Reciters[i], mp3)
	}
	return out
}

// MapTrack finds the MP3Quran URL of a full-surah collection track.
func MapTrack(t CollectionTrack, page string, mp3 *mp3quran.Catalog, maps map[int64]ReciterMap) TrackMap {
	if page == "" {
		page = Base + "/en/collections"
	}
	only := func(reason string) TrackMap {
		return TrackMap{Status: "quranify_only", Reason: reason, Page: page, Note: OnlyNote}
	}
	if t.IsClipOrSpecial {
		return only("clip, verse range or special version (e.g. 'in salah', Ayatul Kursi)")
	}
	rm, ok := maps[int64(t.ReciterID)]
	if !ok || !rm.Mapped() {
		return only("reciter not mapped to MP3Quran")
	}
	n := int(t.SurahNumber)
	if n == 0 || rm.Server == "" {
		return only("surah or server missing")
	}
	if rec, ok := mp3.Reciter(rm.MP3ReciterID); ok {
		for _, m := range rec.Moshafs {
			if m.ID == rm.MoshafID && !m.Has(n) {
				return only(fmt.Sprintf("surah %d is not in the selected MP3Quran moshaf", n))
			}
		}
	}
	server := rm.Server
	if !strings.HasSuffix(server, "/") {
		server += "/"
	}
	return TrackMap{Status: "mapped", Source: "mp3quran", MP3ReciterID: rm.MP3ReciterID, MP3ReciterName: rm.MP3ReciterName,
		MoshafID: rm.MoshafID, SurahNumber: n, URL: fmt.Sprintf("%s%03d.mp3", server, n), Reason: "full surah by a mapped reciter"}
}

// Coverage summarises how much of the catalog has open equivalents.
type Coverage struct {
	RecitersTotal          int `json:"reciters_total"`
	RecitersMapped         int `json:"reciters_mapped"`
	RecitersQuranifyOnly   int `json:"reciters_quranify_only"`
	CollectionTracksTotal  int `json:"collection_tracks_total"`
	CollectionTracksMapped int `json:"collection_tracks_mapped"`
	CollectionTracksClips  int `json:"collection_tracks_clips"`
	StoriesTotal           int `json:"stories_total"`
	StoriesMapped          int `json:"stories_mapped"`
	StoriesQuranifyOnly    int `json:"stories_quranify_only"`
}

// CoverageSummary computes Coverage.
func CoverageSummary(qf *Catalog, maps map[int64]ReciterMap, mp3 *mp3quran.Catalog) Coverage {
	c := Coverage{RecitersTotal: len(qf.Reciters), StoriesTotal: len(qf.AudioStories), StoriesQuranifyOnly: len(qf.AudioStories)}
	for _, r := range qf.Reciters {
		if maps[r.ID].Mapped() {
			c.RecitersMapped++
		}
	}
	c.RecitersQuranifyOnly = c.RecitersTotal - c.RecitersMapped
	for _, col := range qf.SurahCollections {
		for _, t := range col.Tracks {
			c.CollectionTracksTotal++
			if MapTrack(t, col.Page, mp3, maps).Mapped() {
				c.CollectionTracksMapped++
			} else if t.IsClipOrSpecial {
				c.CollectionTracksClips++
			}
		}
	}
	return c
}
