// Package text downloads, caches and serves the Quran text and translations
// from the Tanzil Project.
package text

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/i18n"
)

// Tanzil endpoints.
const (
	TanzilText  = "https://tanzil.net/pub/download/index.php"
	TanzilMeta  = "https://tanzil.net/res/text/metadata/quran-data.xml"
	TanzilTrans = "https://tanzil.net/trans/"
	// SourceTTL is how long downloaded Tanzil files are used before they are
	// revalidated; the texts change very rarely.
	SourceTTL = 30 * 24 * time.Hour
)

// Scripts are the Arabic text variants offered by Tanzil.
var Scripts = []string{"uthmani", "simple", "simple-clean"}

// Translation is a known Tanzil translation.
type Translation struct {
	ID    string
	Label string
}

// Translations lists well-known translations. Any other Tanzil id
// ("ms.basmeih", "tr.diyanet", ...) is accepted as well.
var Translations = []Translation{
	{"en.sahih", "English - Saheeh International"},
	{"id.indonesian", "Indonesian - Kementerian Agama RI"},
	{"en.pickthall", "English - Pickthall"},
	{"en.yusufali", "English - Yusuf Ali"},
	{"id.muntakhab", "Indonesian - Quraish Shihab (Al-Muntakhab)"},
}

var transIDRe = regexp.MustCompile(`^[a-z]{2,3}\.[a-z0-9_-]+$`)

// TranslationLabel returns a label for a translation id and whether the id is
// syntactically valid.
func TranslationLabel(id string) (string, bool) {
	for _, t := range Translations {
		if t.ID == id {
			return t.Label, true
		}
	}
	if transIDRe.MatchString(id) {
		return "Tanzil " + id, true
	}
	return "", false
}

// Key identifies a verse.
type Key struct{ Surah, Ayah int }

// Corpus maps verses to text.
type Corpus map[Key]string

// Parse reads the "surah|ayah|text" format, skipping comments.
func Parse(data []byte) Corpus {
	out := Corpus{}
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 {
			continue
		}
		s, e1 := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(parts[0]), "\ufeff"))
		a, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if e1 != nil || e2 != nil {
			continue
		}
		out[Key{s, a}] = parts[2]
	}
	return out
}

// Keys returns the verse keys in order.
func (c Corpus) Keys() []Key {
	keys := make([]Key, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Surah != keys[j].Surah {
			return keys[i].Surah < keys[j].Surah
		}
		return keys[i].Ayah < keys[j].Ayah
	})
	return keys
}

// ScriptURL is the download URL of an Arabic script.
func ScriptURL(script string) string {
	q := url.Values{"quranType": {script}, "outType": {"txt-2"}, "agree": {"true"}}
	if script == "uthmani" {
		q.Set("marks", "true")
		q.Set("sajdah", "true")
		q.Set("rub", "true")
	}
	return TanzilText + "?" + q.Encode()
}

func validCorpus(b []byte) error {
	if len(Parse(b)) < 6000 {
		return errors.New("incomplete Tanzil text")
	}
	return nil
}

// FetchScript returns the raw Tanzil text of an Arabic script (cached).
func FetchScript(ctx context.Context, script string) ([]byte, error) {
	if !validScript(script) {
		return nil, fmt.Errorf("%s", i18n.T("text.unknownScript", script))
	}
	b, _, err := cache.Fetch(ctx, "tanzil/"+SourceFile(script), ScriptURL(script), cache.Options{TTL: SourceTTL, Timeout: 90 * time.Second, Validate: validCorpus})
	return b, err
}

// FetchTranslation returns the raw Tanzil translation (cached).
func FetchTranslation(ctx context.Context, id string) ([]byte, error) {
	if _, ok := TranslationLabel(id); !ok {
		return nil, fmt.Errorf("%s", i18n.T("text.unknownTranslation", id))
	}
	b, _, err := cache.Fetch(ctx, "tanzil/tanzil-"+id+".txt", TanzilTrans+id, cache.Options{TTL: SourceTTL, Timeout: 90 * time.Second, Validate: validCorpus})
	return b, err
}

// FetchMetadata returns Tanzil's quran-data.xml (cached).
func FetchMetadata(ctx context.Context) ([]byte, error) {
	b, _, err := cache.Fetch(ctx, "tanzil/tanzil-quran-data.xml", TanzilMeta, cache.Options{TTL: SourceTTL, Validate: func(b []byte) error {
		if len(ParseMetadata(string(b))) != 114 {
			return errors.New("metadata without 114 surahs")
		}
		return nil
	}})
	return b, err
}

func validScript(s string) bool {
	for _, x := range Scripts {
		if x == s {
			return true
		}
	}
	return false
}

// SourceFile is the file name used for a script in text/sources.
func SourceFile(script string) string { return "tanzil-quran-" + script + ".txt" }

// SurahMeta is a surah entry of Tanzil's metadata.
type SurahMeta struct {
	ID                  int    `json:"id"`
	NameAr              string `json:"name_ar"`
	NameEn              string `json:"name_en"`
	NameTransliteration string `json:"name_transliteration"`
	RevelationType      string `json:"revelation_type"`
	RevelationOrder     int    `json:"revelation_order"`
	AyahCount           int    `json:"ayah_count"`
	Rukus               int    `json:"rukus"`
}

var (
	suraTag  = regexp.MustCompile(`<sura\s+([^>]*?)/?>`)
	attrExpr = regexp.MustCompile(`(\w+)\s*=\s*"([^"]*)"`)
)

// ParseMetadata reads the <suras> section of quran-data.xml.
func ParseMetadata(xml string) []SurahMeta {
	section := xml
	if s := strings.Index(xml, "<suras"); s >= 0 {
		if e := strings.Index(xml[s:], "</suras>"); e >= 0 {
			section = xml[s : s+e]
		}
	}
	var out []SurahMeta
	for _, m := range suraTag.FindAllStringSubmatch(section, -1) {
		attrs := map[string]string{}
		for _, a := range attrExpr.FindAllStringSubmatch(m[1], -1) {
			attrs[a[1]] = a[2]
		}
		num := func(k string) int { n, _ := strconv.Atoi(attrs[k]); return n }
		if num("index") == 0 {
			continue
		}
		out = append(out, SurahMeta{ID: num("index"), NameAr: attrs["name"], NameEn: attrs["ename"], NameTransliteration: attrs["tname"],
			RevelationType: attrs["type"], RevelationOrder: num("order"), AyahCount: num("ayas"), Rukus: num("rukus")})
	}
	return out
}

// SplitBasmala separates the basmala that Tanzil prepends to the first verse
// of every surah except al-Fatihah and at-Tawbah. It returns the basmala (or
// "") and the verse text without it.
func (c Corpus) SplitBasmala(k Key) (string, string) {
	verse := c[k]
	if k.Ayah != 1 || k.Surah == 1 || k.Surah == 9 {
		return "", verse
	}
	ref := strings.Fields(c[Key{1, 1}])
	words := strings.Fields(verse)
	if len(ref) == 0 || len(words) <= len(ref) {
		return "", verse
	}
	for i, w := range ref {
		if words[i] != w {
			return "", verse
		}
	}
	return strings.Join(words[:len(ref)], " "), strings.Join(words[len(ref):], " ")
}
