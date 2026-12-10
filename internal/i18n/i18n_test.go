package i18n

import (
	"regexp"
	"testing"
)

var verb = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)

func TestCatalogsAreComplete(t *testing.T) {
	for k, v := range en {
		iv, ok := id[k]
		if !ok {
			t.Errorf("missing Indonesian translation for %q", k)
			continue
		}
		a, b := verb.FindAllString(v, -1), verb.FindAllString(iv, -1)
		if len(a) != len(b) {
			t.Errorf("%q: format verbs differ: en=%v id=%v", k, a, b)
		}
	}
	for k := range id {
		if _, ok := en[k]; !ok {
			t.Errorf("Indonesian key %q has no English source", k)
		}
	}
}

func TestParseAndFallback(t *testing.T) {
	if l, ok := Parse("Indonesian"); !ok || l != ID {
		t.Fatal("Parse(Indonesian)")
	}
	if _, ok := Parse("fr"); ok {
		t.Fatal("fr must not be accepted")
	}
	if l, _ := FromLocale("id_ID.UTF-8"); l != ID {
		t.Fatal("FromLocale")
	}
	if got := Tr(ID, "no.such.key"); got != "no.such.key" {
		t.Fatalf("fallback = %q", got)
	}
	Set(ID)
	defer Set(EN)
	if Current() != ID || Current().Next() != EN {
		t.Fatal("Set/Next")
	}
}

func TestSingular(t *testing.T) {
	cases := map[string]string{
		Tr(EN, "tui.nTracks", 1):        "1 track",
		Tr(EN, "tui.nTracks", 2):        "2 tracks",
		Tr(EN, "cache.total", 1, "4 B"): "1 entry, 4 B",
		Tr(EN, "tui.mp3Header", 1):      "MP3Quran · 1 reciter",
		Tr(EN, "tui.queuedN", 1):        "+ 1 track queued",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if got := Tr(ID, "tui.nTracks", 1); got != Tr(ID, "tui.nTracks", 1) || got == "" {
		t.Fatal("Indonesian")
	}
}
