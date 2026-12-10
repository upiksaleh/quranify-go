package policy

import "testing"

func TestHosts(t *testing.T) {
	yes := []string{
		"https://media.quranify.pro/audio/reciter_audios/92/92/1.mp3",
		"https://QURANIFY.pro/en", "https://x.quranify.com/a.mp3", "https://hls.quranify.pro:443/a.m3u8",
		"https://pub-1.r2.dev/quranify/a.mp3",
	}
	for _, u := range yes {
		if !IsQuranifyMedia(u) {
			t.Errorf("%s should be Quranify media", u)
		}
	}
	for _, u := range []string{"https://server8.mp3quran.net/afs/001.mp3", "https://notquranify.pro/x", "not a url"} {
		if IsQuranifyMedia(u) {
			t.Errorf("%s should not be Quranify media", u)
		}
	}
	if !IsQuranifyAPI("https://quranify.pro/api/reciters") || !IsQuranifyAPI("https://quranify.pro/api") ||
		!IsQuranifyAPI("https://api-web.quranify.pro/x") || IsQuranifyAPI("https://quranify.pro/en/reciters") {
		t.Error("IsQuranifyAPI")
	}
	if CheckPlayable("https://media.quranify.pro/a.mp3", true) != nil || CheckPlayable("https://media.quranify.pro/a.mp3", false) == nil {
		t.Error("CheckPlayable")
	}
}
