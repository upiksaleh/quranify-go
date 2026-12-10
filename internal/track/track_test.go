package track

import (
	"strings"
	"testing"
)

func TestLabel(t *testing.T) {
	s := Track{ReciterName: "Alafasy", Surah: 1, SurahName: "Al-Fatihah", Origin: Stream}
	if got := s.Label(); !strings.Contains(got, "001 Al-Fatihah") {
		t.Fatal(got)
	}
	story := Track{ReciterName: "Quranify Stories", SurahName: "Yunus", Origin: Quranify, Source: "https://media.quranify.pro/x.mp3"}
	if got := story.Label(); strings.Contains(got, "000") || !strings.Contains(got, "Yunus") {
		t.Fatal(got)
	}
	if !story.IsQuranify() || s.IsQuranify() {
		t.Fatal("IsQuranify")
	}
}
