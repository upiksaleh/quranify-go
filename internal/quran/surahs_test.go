package quran

import "testing"

func TestTable(t *testing.T) {
	total := 0
	for i, s := range All() {
		if s.Number != i+1 || s.Name == "" || s.Arabic == "" || s.MeaningEN == "" {
			t.Fatalf("bad row %+v", s)
		}
		total += s.Verses
	}
	if total != TotalVerses {
		t.Fatalf("verses = %d", total)
	}
	if _, ok := Get(115); ok {
		t.Fatal("Get(115)")
	}
}
