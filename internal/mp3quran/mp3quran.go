// Package mp3quran reads the MP3Quran API v3 reciter catalog, the open source
// of per-surah recitations used for streaming and downloads.
package mp3quran

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/names"
)

// API endpoints.
const (
	APIReciters = "https://mp3quran.net/api/v3/reciters?language="
	APIRiwayat  = "https://mp3quran.net/api/v3/riwayat?language="
	// CacheTTL is how long the catalog is used before it is revalidated.
	CacheTTL = 24 * time.Hour
)

// Moshaf is one recorded set (riwayah and style) of a reciter.
type Moshaf struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Riwayah    string `json:"riwayah"`
	RewayaID   int    `json:"rewaya_id,omitempty"`
	Server     string `json:"server"`
	SurahList  []int  `json:"surah_list"`
	SurahCount int    `json:"surah_count"`
	SurahTotal int    `json:"surah_total"`
	Complete   bool   `json:"complete"`
	Style      string `json:"style"`
}

// Has reports whether the moshaf contains surah n.
func (m Moshaf) Has(n int) bool {
	i := sort.SearchInts(m.SurahList, n)
	return i < len(m.SurahList) && m.SurahList[i] == n
}

// Reciter is an MP3Quran reciter.
type Reciter struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	NameEN  string   `json:"name_en"`
	Letter  string   `json:"letter,omitempty"`
	Moshafs []Moshaf `json:"moshafs"`
}

// DisplayName prefers the name in the requested language.
func (r Reciter) DisplayName() string {
	if r.Name != "" {
		return r.Name
	}
	return r.NameEN
}

// HasComplete reports whether any moshaf has all 114 surahs.
func (r Reciter) HasComplete() bool {
	for _, m := range r.Moshafs {
		if m.Complete {
			return true
		}
	}
	return false
}

// Catalog is the full reciter list in one language.
type Catalog struct {
	Lang     string         `json:"lang"`
	Riwayat  map[int]string `json:"riwayat"`
	Reciters []Reciter      `json:"reciters"`
}

// Reciter finds a reciter by id.
func (c *Catalog) Reciter(id int64) (*Reciter, bool) {
	for i := range c.Reciters {
		if c.Reciters[i].ID == id {
			return &c.Reciters[i], true
		}
	}
	return nil, false
}

// NormLang maps a language to the API's "eng" or "ar".
func NormLang(lang string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "ar") {
		return "ar"
	}
	return "eng"
}

func asInt(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	}
	return 0, false
}

func str(v any) string { s, _ := v.(string); return s }

// ParseRiwayat decodes the riwayat endpoint.
func ParseRiwayat(raw []byte) map[int]string {
	var doc struct {
		Riwayat []map[string]any `json:"riwayat"`
	}
	out := map[int]string{}
	if json.Unmarshal(raw, &doc) != nil {
		return out
	}
	for _, r := range doc.Riwayat {
		if id, ok := asInt(r["id"]); ok && str(r["name"]) != "" {
			out[int(id)] = str(r["name"])
		}
	}
	return out
}

// ParseReciters decodes the reciters endpoint. engNames supplies English
// names when the catalog is in another language.
func ParseReciters(raw []byte, riwayat map[int]string, engNames map[int64]string) ([]Reciter, error) {
	var doc struct {
		Reciters []map[string]any `json:"reciters"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := make([]Reciter, 0, len(doc.Reciters))
	for _, raw := range doc.Reciters {
		id, ok := asInt(raw["id"])
		if !ok {
			continue
		}
		r := Reciter{ID: id, Name: str(raw["name"]), Letter: str(raw["letter"])}
		r.NameEN = engNames[id]
		if r.NameEN == "" {
			r.NameEN = r.Name
		}
		list, _ := raw["moshaf"].([]any)
		for _, item := range list {
			m, _ := item.(map[string]any)
			mid, ok := asInt(m["id"])
			if !ok {
				continue
			}
			mo := Moshaf{ID: mid, Name: str(m["name"]), Server: str(m["server"])}
			switch sl := m["surah_list"].(type) {
			case string:
				for _, p := range strings.Split(sl, ",") {
					if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
						mo.SurahList = append(mo.SurahList, n)
					}
				}
			case []any:
				for _, p := range sl {
					if n, ok := asInt(p); ok {
						mo.SurahList = append(mo.SurahList, int(n))
					}
				}
			}
			sort.Ints(mo.SurahList)
			mo.SurahCount = len(mo.SurahList)
			mo.SurahTotal = mo.SurahCount
			if n, ok := asInt(m["surah_total"]); ok {
				mo.SurahTotal = int(n)
			}
			uniq := map[int]bool{}
			for _, n := range mo.SurahList {
				if n >= 1 && n <= 114 {
					uniq[n] = true
				}
			}
			mo.Complete = mo.SurahTotal == 114 && len(uniq) == 114
			if rid, ok := asInt(m["rewaya_id"]); ok {
				mo.RewayaID = int(rid)
			}
			mo.Riwayah = riwayat[mo.RewayaID]
			if mo.Riwayah == "" {
				mo.Riwayah, _, _ = strings.Cut(mo.Name, " - ")
			}
			mo.Style = names.StyleOf(mo.Name)
			r.Moshafs = append(r.Moshafs, mo)
		}
		out = append(out, r)
	}
	return out, nil
}

func validJSON(b []byte) error {
	if !json.Valid(b) {
		return errors.New("not JSON")
	}
	return nil
}

// LoadOptions tune Load.
type LoadOptions struct {
	// Refresh revalidates the cached catalog even when it is fresh.
	Refresh bool
}

// Load returns the catalog in lang ("eng" or "ar"), served from the cache for
// CacheTTL and usable offline afterwards.
func Load(ctx context.Context, lang string, opt LoadOptions) (*Catalog, cache.Info, error) {
	lang = NormLang(lang)
	co := cache.Options{TTL: CacheTTL, Force: opt.Refresh, Validate: validJSON}
	raw, info, err := cache.Fetch(ctx, "mp3quran/reciters-"+lang+".json", APIReciters+lang, co)
	if err != nil {
		return nil, info, fmt.Errorf("%s: %w", i18n.T("mp3quran.loadFailed"), err)
	}
	var riwayat map[int]string
	if rraw, _, err := cache.Fetch(ctx, "mp3quran/riwayat-"+lang+".json", APIRiwayat+lang, co); err == nil {
		riwayat = ParseRiwayat(rraw)
	}
	eng := map[int64]string{}
	if lang != "eng" {
		if eraw, _, err := cache.Fetch(ctx, "mp3quran/reciters-eng.json", APIReciters+"eng", co); err == nil {
			if list, err := ParseReciters(eraw, nil, nil); err == nil {
				for _, r := range list {
					eng[r.ID] = r.Name
				}
			}
		}
	}
	recs, err := ParseReciters(raw, riwayat, eng)
	if err != nil {
		return nil, info, err
	}
	return &Catalog{Lang: lang, Riwayat: riwayat, Reciters: recs}, info, nil
}

// Hits returns reciters matching an id or (part of) a name.
func (c *Catalog) Hits(query string) []*Reciter {
	q := strings.TrimSpace(query)
	var out []*Reciter
	if id, err := strconv.ParseInt(q, 10, 64); err == nil {
		if r, ok := c.Reciter(id); ok {
			out = append(out, r)
		}
		return out
	}
	for i := range c.Reciters {
		r := &c.Reciters[i]
		if q == "" || names.Match(q, r.Name, r.NameEN) {
			out = append(out, r)
		}
	}
	return out
}

// MatchReciters resolves every query to exactly one reciter. Queries that
// match nothing or several reciters produce a descriptive error each.
func (c *Catalog) MatchReciters(queries []string) ([]*Reciter, []string) {
	var found []*Reciter
	var errs []string
	seen := map[int64]bool{}
	for _, q := range queries {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		hits := c.Hits(q)
		if len(hits) > 1 {
			// Prefer an exact (folded) name match over substring matches.
			var exact []*Reciter
			for _, h := range hits {
				if names.Fold(h.Name) == names.Fold(q) || names.Fold(h.NameEN) == names.Fold(q) {
					exact = append(exact, h)
				}
			}
			if len(exact) == 1 {
				hits = exact
			}
		}
		switch {
		case len(hits) == 0:
			errs = append(errs, i18n.T("mp3quran.noMatch", q))
		case len(hits) == 1:
			if !seen[hits[0].ID] {
				seen[hits[0].ID] = true
				found = append(found, hits[0])
			}
		default:
			lines := []string{i18n.T("mp3quran.ambiguous", q, len(hits))}
			for _, r := range hits {
				lines = append(lines, fmt.Sprintf("    %5d  %s", r.ID, r.DisplayName()))
			}
			errs = append(errs, strings.Join(lines, "\n"))
		}
	}
	return found, errs
}

// SelectMoshafs picks moshafs: explicit ids, all of them, the only one, or the
// complete Hafs murattal. note explains automatic choices or problems; an
// empty result with a note means the user must choose.
func SelectMoshafs(r *Reciter, ids []int64, all bool) ([]*Moshaf, string) {
	ptrs := make([]*Moshaf, len(r.Moshafs))
	for i := range r.Moshafs {
		ptrs[i] = &r.Moshafs[i]
	}
	if len(ids) > 0 {
		var picked []*Moshaf
		var missing []int64
		for _, id := range ids {
			found := false
			for _, m := range ptrs {
				if m.ID == id {
					found = true
					picked = append(picked, m)
					break
				}
			}
			if !found {
				missing = append(missing, id)
			}
		}
		note := ""
		if len(missing) > 0 {
			have := make([]string, len(ptrs))
			for i, m := range ptrs {
				have[i] = strconv.FormatInt(m.ID, 10)
			}
			note = i18n.T("mp3quran.moshafMissing", r.DisplayName(), fmt.Sprint(missing), strings.Join(have, ", "))
		}
		return picked, note
	}
	if all || len(ptrs) == 1 {
		return ptrs, ""
	}
	var pref []*Moshaf
	for _, m := range ptrs {
		if m.Complete && names.IsHafsMurattal(m.Name, m.RewayaID) {
			pref = append(pref, m)
		}
	}
	if len(pref) != 1 {
		pref = pref[:0]
		for _, m := range ptrs {
			if m.Complete && m.Style == names.StyleMurattal && m.RewayaID == 1 {
				pref = append(pref, m)
			}
		}
	}
	if len(pref) == 1 {
		m := pref[0]
		return pref, i18n.T("mp3quran.moshafAuto", r.DisplayName(), m.ID, m.Name, m.SurahCount, len(ptrs)-1)
	}
	lines := []string{i18n.T("mp3quran.moshafChoose", r.DisplayName(), len(ptrs))}
	for _, m := range ptrs {
		state := i18n.T("mp3quran.partial")
		if m.Complete {
			state = i18n.T("mp3quran.complete")
		}
		lines = append(lines, fmt.Sprintf("    moshaf %-6d  %s - %-8s  %d surah (%s)", m.ID, m.Riwayah, m.Style, m.SurahCount, state))
	}
	return nil, strings.Join(lines, "\n")
}

// Preferred returns the moshaf used when none is specified: the complete Hafs
// murattal, else the first complete one, else the largest.
func (r *Reciter) Preferred() *Moshaf {
	if len(r.Moshafs) == 0 {
		return nil
	}
	if picked, _ := SelectMoshafs(r, nil, false); len(picked) == 1 {
		return picked[0]
	}
	best := &r.Moshafs[0]
	for i := range r.Moshafs {
		m := &r.Moshafs[i]
		if m.Complete && !best.Complete || m.SurahCount > best.SurahCount && m.Complete == best.Complete {
			best = m
		}
	}
	return best
}
