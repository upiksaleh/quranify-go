package quranify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/upiksaleh/quranify-go/internal/mp3quran"
)

func testCatalog() *Catalog {
	return &Catalog{
		Reciters: []Reciter{
			{ID: 92, Name: "Yasser Al-Dosari", InMainIndex: true, Moshafs: []Moshaf{{ID: 92, Name: "Hafs", Server: "https://media.quranify.pro/audio/reciter_audios/92/92",
				SurahList: []SurahEntry{{SurahID: 5108, SurahNumber: 108}, {SurahID: 5001, SurahNumber: 1}}}}},
			{ID: 1030, Name: "Umair Shamim", Access: "stream_collection", CollectionTracks: []CollectionTrack{{Title: "Al-Mulk", SurahNumber: 67, AudioURL: "https://media.quranify.pro/c/1.mp3"}}},
			{ID: 1009, Name: "Reciter 1009", Access: "no_audio", Reason: "no public audio", NameIsPlaceholder: true},
		},
		Surahs: []Surah{{ID: 1}},
		SurahCollections: []SurahCollection{{Slug: "sleep-mode", Title: "Sleep Mode", Tracks: []CollectionTrack{
			{Title: "Al-Mulk", SurahNumber: 67, AudioURL: "https://media.quranify.pro/x.mp3", ReciterID: 92, ReciterName: "Yasser Al-Dosari"},
			{Title: "Ayatul Kursi", SurahNumber: 2, IsClipOrSpecial: true}}}},
		AudioStories: []Story{{ID: 4, Title: "Yunus (A.S.)", Slug: "prophet-yunus", IsFree: true, FreeAudioURLs: map[string]string{"en": "https://media.quranify.pro/s/en.mp3", "ar": "https://media.quranify.pro/s/ar.mp3"}},
			{ID: 5, Title: "Salih (A.S.)"}},
	}
}

func TestResolve(t *testing.T) {
	c := testCatalog()
	ctx := context.Background()
	r := c.ResolveReciter(ctx, "yasser", []int{108, 2}, 0)
	if !r.OK() || len(r.Tracks) != 1 || r.Tracks[0].Source != "https://media.quranify.pro/audio/reciter_audios/92/92/5108.mp3" || len(r.Missing) != 1 {
		t.Fatalf("%+v", r)
	}
	if r := c.ResolveReciter(ctx, "umair", nil, 0); !r.OK() || r.Tracks[0].Surah != 67 {
		t.Fatalf("collection reciter: %+v", r)
	}
	if r := c.ResolveReciter(ctx, "1009", nil, 0); r.OK() || r.Message != "no public audio" {
		t.Fatalf("no audio: %+v", r)
	}
	if r := c.ResolveCollection(ctx, "sleep"); !r.OK() || len(r.Tracks) != 1 {
		t.Fatalf("collection: %+v", r)
	}
	if r := c.ResolveStory(ctx, "yunus", "ar"); !r.OK() || !strings.HasSuffix(r.Tracks[0].Source, "ar.mp3") {
		t.Fatalf("story: %+v", r)
	}
	if r := c.ResolveStory(ctx, "salih", "en"); r.Status != Gated {
		t.Fatalf("gated story: %+v", r)
	}
}

func TestParsers(t *testing.T) {
	html := `<script>self.__next_f.push([1,"{\"reciter\":{\"id\":92,\"name\":\"Yasser\",\"moshaf\":[{\"id\":92,\"name\":\"Hafs\",\"server\":\"https:\/\/media.quranify.pro\/audio\/reciter_audios\/92\/92\",\"surah_list\":[{\"surah_id\":5108,\"surah_number\":108}]}]}}"])</script>`
	m, err := ParseReciterPage(html)
	if err != nil || len(m) != 1 || StreamURL(m[0].Server, int64(m[0].SurahList[0].SurahID)) != "https://media.quranify.pro/audio/reciter_audios/92/92/5108.mp3" {
		t.Fatalf("%+v %v", m, err)
	}
	if !IsClipTitle("Al-Baqarah 257-274") || !IsClipTitle("Ayatul Kursi") || IsClipTitle("Al-Mulk") {
		t.Fatal("IsClipTitle")
	}
	if _, err := ParseReciterPage("<p>Sign in to continue</p>"); err != ErrGated {
		t.Fatal("login wall")
	}
	home := `"stories":[{"id":4,"title":"Yunus","is_free":true}],"freeStory":{"id":4,"slug":"prophet-yunus","episodes":[{"tracks":{"en":{"free_audio_url":"https://media.quranify.pro/s/y.mp3"}}}]}`
	s := ParseStoriesFromHome(home)
	if len(s) != 1 || s[0].FreeAudioURLs["en"] == "" || s[0].Slug != "prophet-yunus" {
		t.Fatalf("%+v", s)
	}
	if GuessReciterSlug(&Reciter{Name: "Yasser Al-Dosari", CountryCode: "SA"}, []string{"yasser-al-dosari-sa", "x"}) != "yasser-al-dosari-sa" {
		t.Fatal("GuessReciterSlug")
	}
}

func TestMapping(t *testing.T) {
	mp3 := &mp3quran.Catalog{Reciters: []mp3quran.Reciter{
		{ID: 123, Name: "Mishary Alafasy", NameEN: "Mishary Alafasy", Moshafs: []mp3quran.Moshaf{{ID: 123, Name: "Rewayat Hafs A'n Assem - Murattal", RewayaID: 1, Complete: true, Style: "murattal", Server: "https://server8.mp3quran.net/afs/", SurahList: []int{67}}}},
		{ID: 54, Name: "Abdulrahman Alsudaes", NameEN: "Abdulrahman Alsudaes"},
	}}
	if m := MapReciter(&Reciter{ID: 123, Name: "Mishary Rashid Alafasy"}, mp3); !m.Mapped() || m.MP3ReciterID != 123 {
		t.Fatalf("%+v", m)
	}
	if m := MapReciter(&Reciter{ID: 54, Name: "Abdulrahman Al-Sudais"}, mp3); !m.Mapped() || m.MP3ReciterID != 54 {
		t.Fatalf("%+v", m)
	}
	if m := MapReciter(&Reciter{ID: 7, Name: "Unknown Person"}, mp3); m.Mapped() {
		t.Fatal("false positive")
	}
	maps := map[int64]ReciterMap{1: MapReciter(&Reciter{ID: 123, Name: "Mishary Alafasy"}, mp3)}
	if tm := MapTrack(CollectionTrack{ReciterID: 1, SurahNumber: 67}, "", mp3, maps); !tm.Mapped() || tm.URL != "https://server8.mp3quran.net/afs/067.mp3" {
		t.Fatalf("%+v", tm)
	}
	if tm := MapTrack(CollectionTrack{ReciterID: 1, SurahNumber: 2}, "", mp3, maps); tm.Mapped() {
		t.Fatal("surah outside moshaf must not map")
	}
}

func TestLoadRemoteCatalog(t *testing.T) {
	t.Setenv("QURANIFY_CACHE_DIR", t.TempDir())
	raw, _ := json.Marshal(testCatalog())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(raw) }))
	t.Setenv("QURANIFY_CATALOG_URL", srv.URL)
	c, info, err := Load(context.Background(), true)
	if err != nil || len(c.Reciters) != 3 || info.FromCache {
		t.Fatalf("%v %+v", err, info)
	}
	srv.Close()
	os.Setenv("QURANIFY_OFFLINE", "1")
	defer os.Unsetenv("QURANIFY_OFFLINE")
	c, info, err = Load(context.Background(), true)
	if err != nil || !info.FromCache || len(c.Reciters) != 3 {
		t.Fatalf("offline reload: %v %+v", err, info)
	}
}
