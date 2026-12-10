package quranify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/httpx"
	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/policy"
)

// Site constants.
const (
	Base         = "https://quranify.pro"
	PageCacheTTL = 24 * time.Hour
	minInterval  = 500 * time.Millisecond
)

// ErrGated marks content that needs a Quranify login or premium plan.
var ErrGated = errors.New("requires quranify login/premium")

var (
	paceMu   sync.Mutex
	lastCall time.Time
)

func pace() {
	paceMu.Lock()
	defer paceMu.Unlock()
	if d := time.Since(lastCall); d < minInterval {
		time.Sleep(minInterval - d)
	}
	lastCall = time.Now()
}

// FetchHTML reads a public quranify.pro page (never /api/ or media), cached
// for a day and rate limited to two requests per second.
func FetchHTML(ctx context.Context, rawURL, cacheName string) (string, error) {
	if policy.IsQuranifyAPI(rawURL) {
		return "", fmt.Errorf("refusing to call %s (disallowed by robots.txt)", rawURL)
	}
	if policy.Host(rawURL) != "quranify.pro" {
		return "", fmt.Errorf("only public quranify.pro pages are read, not %s", rawURL)
	}
	h := http.Header{}
	h.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	h.Set("Accept-Language", "en,id;q=0.8")
	h.Set("Referer", Base+"/en")
	raw, _, err := cache.Fetch(ctx, "quranify/html/"+cacheName+".html", rawURL, cache.Options{
		TTL: PageCacheTTL, Timeout: 30 * time.Second, Header: h,
		Validate: func(b []byte) error {
			if len(b) < 200 {
				return errors.New("page too short")
			}
			return nil
		},
		Before: pace,
	})
	if err != nil {
		var se *httpx.StatusError
		if errors.As(err, &se) && (se.Code == http.StatusUnauthorized || se.Code == http.StatusForbidden) {
			return "", ErrGated
		}
		return "", err
	}
	return string(raw), nil
}

// UnescapeFlight undoes the escaping of Next.js flight data in script tags.
func UnescapeFlight(html string) string {
	return strings.NewReplacer(`\"`, `"`, `\/`, "/").Replace(html)
}

func scanBalanced(text string, start int, open, close byte) (string, bool) {
	depth, inStr, esc := 0, false, false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case ch == '\\':
				esc = true
			case ch == '"':
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return text[start : i+1], true
			}
		}
	}
	return "", false
}

func skipSpace(text string, i int) int {
	for i < len(text) && (text[i] == ' ' || text[i] == '\n' || text[i] == '\t' || text[i] == '\r') {
		i++
	}
	return i
}

// ExtractArray decodes the first JSON array that follows "key":.
func ExtractArray(text, key string) ([]any, bool) {
	token := `"` + key + `":`
	from := 0
	for {
		pos := strings.Index(text[from:], token)
		if pos < 0 {
			return nil, false
		}
		pos += from
		i := skipSpace(text, pos+len(token))
		if i < len(text) && text[i] == '[' {
			raw, ok := scanBalanced(text, i, '[', ']')
			if !ok {
				return nil, false
			}
			var out []any
			if json.Unmarshal([]byte(raw), &out) != nil {
				return nil, false
			}
			return out, true
		}
		from = pos + len(token)
	}
}

// ExtractObject decodes the JSON object that follows the first "key":.
func ExtractObject(text, key string) (map[string]any, bool) {
	token := `"` + key + `":`
	pos := strings.Index(text, token)
	if pos < 0 {
		return nil, false
	}
	i := skipSpace(text, pos+len(token))
	if i >= len(text) || text[i] != '{' {
		return nil, false
	}
	raw, ok := scanBalanced(text, i, '{', '}')
	if !ok {
		return nil, false
	}
	var out map[string]any
	if json.Unmarshal([]byte(raw), &out) != nil {
		return nil, false
	}
	return out, true
}

// LooksLikeLoginWall detects pages that ask for a login instead of showing
// the player data.
func LooksLikeLoginWall(html string) bool {
	low := strings.ToLower(html)
	auth := false
	for _, s := range []string{"sign in to continue", "login to continue", "subscribe to listen", "requires premium", "premium-only", "unlock this recitation"} {
		if strings.Contains(low, s) {
			auth = true
			break
		}
	}
	player := strings.Contains(html, "surah_list") || strings.Contains(html, "audio_URL") || strings.Contains(html, "reciter_audios")
	return auth && !player
}

func intOf(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case string:
		var n int64
		_, err := fmt.Sscan(x, &n)
		return n, err == nil
	}
	return 0, false
}

func strOf(v any) string { s, _ := v.(string); return s }

// ParseReciterPage extracts the moshafs of a reciter page.
func ParseReciterPage(html string) ([]Moshaf, error) {
	if LooksLikeLoginWall(html) {
		return nil, ErrGated
	}
	text := UnescapeFlight(html)
	arr, _ := ExtractArray(text, "moshaf")
	var out []Moshaf
	for _, item := range arr {
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		server := strings.TrimSpace(strOf(m["server"]))
		if server != "" && !strings.HasSuffix(server, "/") {
			server += "/"
		}
		mo := Moshaf{Name: strOf(m["name"]), Server: server, MoshafType: m["moshaf_type"]}
		if id, ok := intOf(m["id"]); ok {
			mo.ID = Int(id)
		}
		list, _ := m["surah_list"].([]any)
		for _, s := range list {
			sm, _ := s.(map[string]any)
			sid, ok1 := intOf(sm["surah_id"])
			num, ok2 := intOf(sm["surah_number"])
			if !ok1 || !ok2 {
				continue
			}
			hls, _ := sm["hls_ready"].(bool)
			mo.SurahList = append(mo.SurahList, SurahEntry{SurahID: Int(sid), SurahNumber: Int(num), HLSReady: hls})
		}
		mo.SurahCount = Int(len(mo.SurahList))
		out = append(out, mo)
	}
	return out, nil
}

var clipRe = regexp.MustCompile(`(?i)\d+\s*-\s*\d+|in salah|ayah|ayat|kursi`)

// IsClipTitle reports whether a track title denotes a verse range or a
// special version rather than a full surah.
func IsClipTitle(title string) bool { return clipRe.MatchString(title) }

var collHeadRe = regexp.MustCompile(`"slug"\s*:\s*"([^"]+)"\s*,\s*"title"\s*:\s*"((?:\\.|[^"\\])*)"`)

// ParseCollectionPage extracts slug, title and tracks of a collection page.
func ParseCollectionPage(html string) (slug, title string, tracks []CollectionTrack, err error) {
	if LooksLikeLoginWall(html) {
		return "", "", nil, ErrGated
	}
	text := UnescapeFlight(html)
	if m := collHeadRe.FindStringSubmatch(text); m != nil {
		slug = m[1]
		if json.Unmarshal([]byte(`"`+m[2]+`"`), &title) != nil {
			title = m[2]
		}
	}
	arr, _ := ExtractArray(text, "surahs")
	for _, item := range arr {
		t, _ := item.(map[string]any)
		if t == nil {
			continue
		}
		rec, _ := t["reciter"].(map[string]any)
		tt := strOf(t["title"])
		ct := CollectionTrack{Title: tt, IsClipOrSpecial: IsClipTitle(tt)}
		for _, k := range []string{"audio_URL", "audio_url", "audioUrl"} {
			if u := strOf(t[k]); u != "" {
				ct.AudioURL = u
				break
			}
		}
		if id, ok := intOf(t["id"]); ok {
			ct.ID = Int(id)
		}
		if n, ok := intOf(t["surah_number"]); ok {
			ct.SurahNumber = Int(n)
		}
		if rec != nil {
			if id, ok := intOf(rec["id"]); ok {
				ct.ReciterID = Int(id)
			}
			ct.ReciterName = strOf(rec["name"])
		}
		tracks = append(tracks, ct)
	}
	return slug, title, tracks, nil
}

// ParseStoriesFromHome extracts the audio stories and the free preview from
// the home page.
func ParseStoriesFromHome(html string) []Story {
	text := UnescapeFlight(html)
	var meta []any
	pos := 0
	for {
		i := strings.Index(text[pos:], `"stories":`)
		if i < 0 {
			break
		}
		i += pos
		if arr, ok := ExtractArray(text[i:], "stories"); ok && len(arr) > 0 {
			if first, _ := arr[0].(map[string]any); first != nil {
				if _, has := first["is_free"]; has {
					meta = arr
					break
				}
			}
		}
		pos = i + 10
	}
	var out []Story
	for _, item := range meta {
		s, _ := item.(map[string]any)
		id, ok := intOf(s["id"])
		if !ok {
			continue
		}
		free, _ := s["is_free"].(bool)
		st := Story{ID: id, Title: strOf(s["title"]), Description: strOf(s["description"]), IsFree: free,
			CoverURL: strOf(s["cover_url"]), Slug: strOf(s["slug"]), Access: "gated"}
		if free {
			st.Access = "free"
		}
		out = append(out, st)
	}
	freeObj, ok := ExtractObject(text, "freeStory")
	if !ok {
		return out
	}
	sid, hasID := intOf(freeObj["id"])
	idx := -1
	for i := range out {
		if hasID && out[i].ID == sid {
			idx = i
		}
	}
	item := Story{ID: sid}
	if idx >= 0 {
		item = out[idx]
	}
	if slug := strOf(freeObj["slug"]); slug != "" {
		item.Slug = slug
	}
	item.IsFree, item.Access = true, "free"
	item.FreeAudioURLs = map[string]string{}
	eps, _ := freeObj["episodes"].([]any)
	for _, e := range eps {
		em, _ := e.(map[string]any)
		trs, _ := em["tracks"].(map[string]any)
		for lang, tv := range trs {
			tm, _ := tv.(map[string]any)
			if u := strOf(tm["free_audio_url"]); u != "" {
				item.FreeAudioURLs[lang] = u
				item.Languages = append(item.Languages, map[string]any{
					"code": lang, "title": tm["title"], "free_duration_ms": tm["free_duration_ms"], "duration_ms": tm["duration_ms"],
				})
			}
		}
	}
	switch {
	case idx >= 0:
		out[idx] = item
	case hasID:
		out = append(out, item)
	}
	return out
}

// ReciterPageURL is the public page of a reciter.
func ReciterPageURL(slug, lang string) string {
	return fmt.Sprintf("%s/%s/reciters/%s", Base, lang, slug)
}

// CollectionPageURL is the public page of a collection.
func CollectionPageURL(slug, lang string) string {
	return fmt.Sprintf("%s/%s/collections/%s", Base, lang, slug)
}

// HomeURL is the localised home page.
func HomeURL(lang string) string { return fmt.Sprintf("%s/%s", Base, lang) }

// StreamURL is the audio URL of a surah on a moshaf server.
func StreamURL(server string, surahID int64) string {
	if strings.HasSuffix(server, "/") {
		return fmt.Sprintf("%s%d.mp3", server, surahID)
	}
	return fmt.Sprintf("%s/%d.mp3", server, surahID)
}

// GuessReciterSlug finds the page slug of a reciter among known slugs.
func GuessReciterSlug(r *Reciter, slugs []string) string {
	if r.Slug != "" {
		return r.Slug
	}
	has := func(s string) bool {
		for _, x := range slugs {
			if x == s {
				return true
			}
		}
		return false
	}
	cc := strings.ToLower(r.CountryCode)
	base := names.Slugify(r.Name, "")
	compact := names.Slugify(strings.NewReplacer("'", "", "’", "").Replace(r.Name), "")
	stems := []string{base}
	if compact != base {
		stems = append(stems, compact)
	}
	for _, stem := range stems {
		if stem == "" {
			continue
		}
		if cc != "" && has(stem+"-"+cc) {
			return stem + "-" + cc
		}
		if has(stem) {
			return stem
		}
	}
	for _, stem := range []string{compact, base} {
		if stem == "" {
			continue
		}
		var hits []string
		for _, s := range slugs {
			if s == stem || strings.HasPrefix(s, stem+"-") {
				hits = append(hits, s)
			}
		}
		if len(hits) == 1 {
			return hits[0]
		}
	}
	var hits []string
	for _, s := range slugs {
		if names.Match(r.Name, strings.ReplaceAll(s, "-", " ")) {
			hits = append(hits, s)
		}
	}
	if len(hits) == 1 {
		return hits[0]
	}
	return ""
}
