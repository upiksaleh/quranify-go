package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFavoritesAndRecent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	l := LoadFrom(path)
	if !l.ToggleFavorite(KindReciter, 92, "Yasser Al-Dosari") || !l.IsFavorite(KindReciter, 92) {
		t.Fatal("add favorite")
	}
	if l.ToggleFavorite(KindReciter, 92, "x") || l.IsFavorite(KindReciter, 92) {
		t.Fatal("remove favorite")
	}
	l.ToggleFavorite(KindReciter, 92, "Yasser Al-Dosari")
	l.AddRecent(KindReciter, 1030, "Umair Shamim https://media.quranify.pro/x.mp3", 1)
	for i := 0; i < 50; i++ {
		l.AddRecent(KindSurah, i, "s", 0)
	}
	if len(l.Recent) != MaxRecent {
		t.Fatalf("recent = %d", len(l.Recent))
	}
	l.AddRecent(KindSurah, 20, "s", 0)
	if n, _ := l.Recent[0].IntID(); n != 20 || len(l.Recent) != MaxRecent {
		t.Fatal("re-adding should move to the top")
	}
	if err := l.SaveTo(path); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "http") || strings.Contains(string(raw), ".mp3") {
		t.Fatal("media URL stored")
	}
	again := LoadFrom(path)
	if n, ok := again.Favorites[0].IntID(); !ok || n != 92 {
		t.Fatal("reload")
	}
	if Key(KindCollection, "sleep-mode") != "collection:sleep-mode" || Key(KindReciter, 92) != "reciter:92" {
		t.Fatal("Key")
	}
	if err := os.WriteFile(path, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if l := LoadFrom(path); len(l.Favorites) != 0 {
		t.Fatal("malformed file should load empty")
	}
}
