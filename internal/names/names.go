// Package names implements name folding, fuzzy matching and small parsing
// helpers shared by the catalogs.
package names

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/upiksaleh/quranify-go/internal/i18n"
)

func stripMarks(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// Fold reduces a name to lowercase ASCII letters and digits with accents
// removed, "y" treated as "i" and repeated letters collapsed, so that
// transliteration variants compare equal ("Alafasy" == "al-Afaasi").
func Fold(text string) string {
	var b strings.Builder
	var last rune = -1
	for _, r := range stripMarks(text) {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			continue
		}
		if r == 'y' {
			r = 'i'
		}
		if r == last {
			continue
		}
		b.WriteRune(r)
		last = r
	}
	return b.String()
}

// ConsonantKey is Fold without vowels.
func ConsonantKey(text string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case 'a', 'e', 'i', 'o', 'u':
			return -1
		}
		return r
	}, Fold(text))
}

// Match reports whether query matches any candidate as a case-insensitive
// substring, folded substring or consonant skeleton (at least 3 letters).
func Match(query string, candidates ...string) bool {
	q := strings.TrimSpace(query)
	if q == "" {
		return false
	}
	needle := strings.ToLower(q)
	folded := Fold(q)
	cons := ConsonantKey(q)
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if strings.Contains(strings.ToLower(c), needle) {
			return true
		}
		if folded != "" && strings.Contains(Fold(c), folded) {
			return true
		}
		if len([]rune(cons)) >= 3 && strings.Contains(ConsonantKey(c), cons) {
			return true
		}
	}
	return false
}

// SequenceRatio is the Ratcliff/Obershelp similarity of a and b in [0, 1].
func SequenceRatio(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	total := len(ra) + len(rb)
	if total == 0 {
		return 1
	}
	return 2 * float64(matching(ra, rb)) / float64(total)
}

func matching(a, b []rune) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	bi, bj, bk := 0, 0, 0
	prev := make([]int, len(b)+1)
	for i := range a {
		cur := make([]int, len(b)+1)
		for j := range b {
			if a[i] == b[j] {
				cur[j+1] = prev[j] + 1
				if k := cur[j+1]; k > bk {
					bi, bj, bk = i+1-k, j+1-k, k
				}
			}
		}
		prev = cur
	}
	if bk == 0 {
		return 0
	}
	return bk + matching(a[:bi], b[:bj]) + matching(a[bi+bk:], b[bj+bk:])
}

var stopWords = map[string]bool{"al": true, "el": true, "bin": true, "ibn": true, "the": true, "ash": true, "an": true}

func asciiTokens(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r < 'a' || r > 'z' })
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if t := Fold(f); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// Similarity scores how likely two reciter names refer to the same person.
func Similarity(a, b string) float64 {
	fa, fb := Fold(a), Fold(b)
	if fa == "" || fb == "" {
		return 0
	}
	if fa == fb {
		return 1
	}
	best := SequenceRatio(fa, fb)
	ratio := func(x, y string) float64 {
		lx, ly := float64(len([]rune(x))), float64(len([]rune(y)))
		return min(lx, ly) / max(lx, ly)
	}
	if strings.Contains(fa, fb) || strings.Contains(fb, fa) {
		best = max(best, 0.92*ratio(fa, fb))
	}
	ca, cb := ConsonantKey(a), ConsonantKey(b)
	if ca != "" && cb != "" && (strings.Contains(ca, cb) || strings.Contains(cb, ca)) {
		best = max(best, 0.8*ratio(ca, cb))
	}
	set := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, t := range asciiTokens(s) {
			if !stopWords[t] {
				m[t] = true
			}
		}
		return m
	}
	ta, tb := set(a), set(b)
	if len(ta) > 0 && len(tb) > 0 {
		inter := 0
		union := len(tb)
		for t := range ta {
			if tb[t] {
				inter++
			} else {
				union++
			}
		}
		if inter > 0 {
			best = max(best, 0.6+0.4*float64(inter)/float64(union))
		}
	}
	return best
}

// LastNameKey returns the last significant token of a name.
func LastNameKey(text string) string {
	toks := asciiTokens(text)
	for i := len(toks) - 1; i >= 0; i-- {
		t := toks[i]
		if !stopWords[t] && t != "sr" && t != "jr" {
			return t
		}
	}
	return ""
}

// LastNamesMatch compares the last significant tokens of two names.
func LastNamesMatch(a, b string) bool {
	la, lb := LastNameKey(a), LastNameKey(b)
	if la == "" || lb == "" {
		return false
	}
	return strings.Contains(la, lb) || strings.Contains(lb, la)
}

// Slugify turns text into a lowercase ASCII slug of at most 80 characters.
func Slugify(text, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range stripMarks(text) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 80 {
		s = strings.Trim(s[:80], "-")
	}
	if s == "" {
		return fallback
	}
	return s
}

// ErrEmptySpec is returned for an empty surah list.
var ErrEmptySpec = errors.New("empty surah list")

// ParseSurahSpec parses lists such as "1,36,67-114" into sorted unique surah
// numbers. Reversed ranges ("5-1") are accepted.
func ParseSurahSpec(spec string) ([]int, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, errors.New(i18n.T("surah.empty"))
	}
	seen := map[int]bool{}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if l, r, ok := strings.Cut(part, "-"); ok {
			a, e1 := strconv.Atoi(strings.TrimSpace(l))
			b, e2 := strconv.Atoi(strings.TrimSpace(r))
			if e1 != nil || e2 != nil {
				return nil, errors.New(i18n.T("surah.badRange", part))
			}
			if a > b {
				a, b = b, a
			}
			if b-a > 1000 {
				return nil, errors.New(i18n.T("surah.badRange", part))
			}
			for n := a; n <= b; n++ {
				seen[n] = true
			}
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, errors.New(i18n.T("surah.badNumber", part))
		}
		seen[n] = true
	}
	out := make([]int, 0, len(seen))
	var bad []int
	for n := range seen {
		if n < 1 || n > 114 {
			bad = append(bad, n)
		} else {
			out = append(out, n)
		}
	}
	if len(bad) > 0 {
		sort.Ints(bad)
		return nil, errors.New(i18n.T("surah.outOfRange", fmt.Sprint(bad)))
	}
	if len(out) == 0 {
		return nil, errors.New(i18n.T("surah.empty"))
	}
	sort.Ints(out)
	return out, nil
}

// Recitation styles derived from MP3Quran moshaf names.
const (
	StyleMurattal = "murattal"
	StyleMojawwad = "mojawwad"
	StyleMolim    = "mo'lim"
	StyleOther    = "other"
)

// StyleOf classifies a moshaf name.
func StyleOf(moshafName string) string {
	n := strings.ToLower(moshafName)
	for _, k := range []string{"mo'lim", "molim", "muallim", "moalim"} {
		if strings.Contains(n, k) {
			return StyleMolim
		}
	}
	switch {
	case strings.Contains(n, "mojawwad"), strings.Contains(n, "mujawwad"):
		return StyleMojawwad
	case strings.Contains(n, "murattal"):
		return StyleMurattal
	}
	return StyleOther
}

// IsHafsMurattal reports whether a moshaf is a plain Hafs murattal recitation.
func IsHafsMurattal(name string, rewayaID int) bool {
	n := strings.ToLower(name)
	if rewayaID != 0 && rewayaID != 1 {
		return false
	}
	return strings.Contains(n, "murattal") && !strings.Contains(n, "mojawwad") &&
		!strings.Contains(n, "mo'lim") && (rewayaID == 1 || strings.Contains(n, "hafs"))
}

// Shuffle randomly permutes s in place.
func Shuffle[T any](s []T) {
	rand.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
}
