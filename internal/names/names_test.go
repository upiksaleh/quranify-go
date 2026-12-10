package names

import (
	"reflect"
	"testing"
)

func TestFoldAndMatch(t *testing.T) {
	if Fold("Al-Afaasy") != Fold("alafasi") {
		t.Fatalf("%q != %q", Fold("Al-Afaasy"), Fold("alafasi"))
	}
	for _, q := range []string{"alafasy", "Mishary", "afasi"} {
		if !Match(q, "Mishary Alafasy") {
			t.Errorf("Match(%q) = false", q)
		}
	}
	if !Match("sudais", "Abdulrahman Alsudaes") {
		t.Error("consonant match for sudais")
	}
	if Match("zzz", "Mishary Alafasy") || Match("  ", "x") {
		t.Error("unexpected match")
	}
}

func TestSimilarity(t *testing.T) {
	if s := Similarity("Yasser Al-Dosari", "Yasser Al Dossari"); s < 0.9 {
		t.Errorf("similar names scored %.2f", s)
	}
	if s := Similarity("Mishary Alafasy", "Saad Al-Ghamdi"); s > 0.45 {
		t.Errorf("different names scored %.2f", s)
	}
	if SequenceRatio("abcd", "bcde") != 0.75 {
		t.Error("SequenceRatio")
	}
	if !LastNamesMatch("Saad Al-Ghamdi", "Sa'ad El Ghamdi") {
		t.Error("LastNamesMatch")
	}
}

func TestParseSurahSpec(t *testing.T) {
	got, err := ParseSurahSpec("36, 1,5-3, 3")
	if err != nil || !reflect.DeepEqual(got, []int{1, 3, 4, 5, 36}) {
		t.Fatalf("got %v %v", got, err)
	}
	for _, bad := range []string{"", ",", "0", "115", "a", "1-x", "1-2000"} {
		if _, err := ParseSurahSpec(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestStyleAndSlug(t *testing.T) {
	cases := map[string]string{
		"Rewayat Hafs A'n Assem - Murattal": StyleMurattal,
		"Mojawwad":                          StyleMojawwad,
		"Almusshaf Al Mo'lim":               StyleMolim,
		"Something":                         StyleOther,
	}
	for in, want := range cases {
		if got := StyleOf(in); got != want {
			t.Errorf("StyleOf(%q) = %q", in, got)
		}
	}
	if !IsHafsMurattal("Rewayat Hafs A'n Assem - Murattal", 1) || IsHafsMurattal("Murattal", 2) {
		t.Error("IsHafsMurattal")
	}
	if Slugify("Mishary Ráshid  Alafasy!", "x") != "mishary-rashid-alafasy" || Slugify("--", "x") != "x" {
		t.Error("Slugify")
	}
}
