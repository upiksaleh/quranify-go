// Package i18n holds the user-facing strings in English and Indonesian.
//
// Messages are looked up by key. English is the default language and the
// fallback for any key missing from another catalog.
package i18n

import (
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
)

// Lang is a supported interface language.
type Lang string

// Supported languages.
const (
	EN Lang = "en"
	ID Lang = "id"
)

// All lists the supported languages in display order.
var All = []Lang{EN, ID}

var current atomic.Value

func init() { current.Store(EN) }

// Parse maps user input ("en", "english", "id", "indonesian", "bahasa", ...)
// to a language. ok is false when the input is not recognised.
func Parse(s string) (Lang, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "en", "eng", "english", "en_us", "en-us", "en_gb", "en-gb":
		return EN, true
	case "id", "ind", "indonesian", "indonesia", "bahasa", "id_id", "id-id", "in":
		return ID, true
	}
	return EN, false
}

// FromLocale picks a language from a POSIX locale such as "id_ID.UTF-8".
func FromLocale(locale string) (Lang, bool) {
	l := strings.ToLower(locale)
	if i := strings.IndexAny(l, "_.-@"); i >= 0 {
		l = l[:i]
	}
	if l == "id" || l == "in" {
		return ID, true
	}
	if l == "en" {
		return EN, true
	}
	return EN, false
}

// Set changes the process-wide language.
func Set(l Lang) {
	if l != ID {
		l = EN
	}
	current.Store(l)
}

// Current returns the process-wide language.
func Current() Lang { return current.Load().(Lang) }

// Next returns the other language (used by the interface toggle).
func (l Lang) Next() Lang {
	if l == ID {
		return EN
	}
	return ID
}

// Name is the native name of the language.
func (l Lang) Name() string {
	if l == ID {
		return "Bahasa Indonesia"
	}
	return "English"
}

// T translates key in the current language, formatting args with fmt.Sprintf
// when given.
func T(key string, args ...any) string { return Tr(Current(), key, args...) }

// Tr translates key in language l.
func Tr(l Lang, key string, args ...any) string {
	msg, ok := "", false
	if l == ID {
		msg, ok = id[key]
	}
	if !ok {
		msg, ok = en[key]
	}
	if !ok {
		return key
	}
	if len(args) > 0 {
		if l != ID && isOne(args[0]) {
			msg = singular(msg)
		}
		return fmt.Sprintf(msg, args...)
	}
	return msg
}

// pluralNoun matches the first format verb when it is a count followed by an
// English plural noun, as in "%d tracks".
var pluralNoun = regexp.MustCompile(`^([^%]*%d )([a-z]+?)(ies|s)\b`)

func isOne(v any) bool {
	switch n := v.(type) {
	case int:
		return n == 1
	case int64:
		return n == 1
	}
	return false
}

// singular rewrites "%d tracks" to "%d track" so a count of one reads
// naturally in English. Indonesian nouns do not inflect for number.
func singular(msg string) string {
	m := pluralNoun.FindStringSubmatchIndex(msg)
	if m == nil {
		return msg
	}
	stem := msg[m[4]:m[5]]
	suffix := ""
	if msg[m[6]:m[7]] == "ies" {
		suffix = "y"
	}
	return msg[:m[4]] + stem + suffix + msg[m[1]:]
}

// Has reports whether key exists in the English catalog.
func Has(key string) bool { _, ok := en[key]; return ok }

// Keys returns all keys of the English catalog (used by tests).
func Keys() []string {
	out := make([]string, 0, len(en))
	for k := range en {
		out = append(out, k)
	}
	return out
}
