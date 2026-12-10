package mp3quran

import (
	"strconv"
	"strings"
	"testing"
)

func sample(t *testing.T) *Catalog {
	t.Helper()
	all := make([]string, 114)
	for i := range all {
		all[i] = strconv.Itoa(i + 1)
	}
	list := strings.Join(all, ",")
	raw := `{"reciters":[
	 {"id":123,"name":"Mishary Alafasy","letter":"M","moshaf":[
	  {"id":123,"name":"Rewayat Hafs A'n Assem - Murattal","rewaya_id":1,"server":"https://server8.mp3quran.net/afs/","surah_total":114,"surah_list":"` + list + `"},
	  {"id":999,"name":"Rewayat Hafs A'n Assem - Mojawwad","rewaya_id":1,"server":"https://server8.mp3quran.net/afs/mj/","surah_total":3,"surah_list":"1,2,3"}]},
	 {"id":54,"name":"Abdulrahman Alsudaes","moshaf":[
	  {"id":54,"name":"Rewayat Hafs A'n Assem - Murattal","rewaya_id":"1","server":"https://server11.mp3quran.net/sds/","surah_total":114,"surah_list":"` + list + `"}]},
	 {"id":92,"name":"Yasser Al-Dosari","moshaf":[]}]}`
	riw := ParseRiwayat([]byte(`{"riwayat":[{"id":1,"name":"Rewayat Hafs A'n Assem"}]}`))
	recs, err := ParseReciters([]byte(raw), riw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &Catalog{Lang: "eng", Riwayat: riw, Reciters: recs}
}

func TestParse(t *testing.T) {
	c := sample(t)
	a := c.Reciters[0]
	if !a.Moshafs[0].Complete || a.Moshafs[1].Complete || a.Moshafs[0].Riwayah != "Rewayat Hafs A'n Assem" ||
		a.Moshafs[1].Style != "mojawwad" || c.Reciters[1].Moshafs[0].RewayaID != 1 || !a.Moshafs[1].Has(2) {
		t.Fatalf("%+v", a)
	}
}

func TestMatchAndSelect(t *testing.T) {
	c := sample(t)
	if len(c.Hits("alafasy")) != 1 || c.Hits("54")[0].Name != "Abdulrahman Alsudaes" {
		t.Fatal("Hits")
	}
	found, errs := c.MatchReciters([]string{"alafasy", "sudais", "zzz", "alafasy"})
	if len(found) != 2 || len(errs) != 1 {
		t.Fatalf("found=%d errs=%v", len(found), errs)
	}
	picked, note := SelectMoshafs(found[0], nil, false)
	if len(picked) != 1 || picked[0].ID != 123 || note == "" {
		t.Fatal("auto select")
	}
	if p, _ := SelectMoshafs(found[0], []int64{999}, false); p[0].ID != 999 {
		t.Fatal("explicit select")
	}
	if p, note := SelectMoshafs(found[0], []int64{5}, false); len(p) != 0 || !strings.Contains(note, "123, 999") {
		t.Fatal("missing moshaf note")
	}
	if p, _ := SelectMoshafs(found[0], nil, true); len(p) != 2 {
		t.Fatal("all")
	}
	if found[0].Preferred().ID != 123 {
		t.Fatal("Preferred")
	}
}
