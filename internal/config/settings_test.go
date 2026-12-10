package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLenientMergeAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	os.WriteFile(path, []byte(`{"workers":"40","rtl_shaping":"0","ui_lang":"id","mouse":"off","extra":1,"volume":"x"}`), 0o644)
	s, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Workers != 16 || s.RTLShaping || s.UILang != "id" || s.Mouse || s.Volume != DefaultVolume {
		t.Fatalf("unexpected %+v", s)
	}
	s.Workers = 3
	if err := s.SaveTo(path); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	var m map[string]any
	json.Unmarshal(raw, &m)
	if m["workers"].(float64) != 3 || m["extra"].(float64) != 1 {
		t.Fatalf("round trip lost data: %s", raw)
	}
}

func TestMalformedFileFallsBackToDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{broken"), 0o644)
	s, err := LoadFrom(path)
	if err == nil || s.UILang != "en" || s.Theme != DefaultTheme {
		t.Fatalf("got %+v, %v", s, err)
	}
}

func TestImportLegacy(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("QURANIFY_CONFIG_DIR", "")
	legacy := filepath.Join(base, LegacyAppName)
	os.MkdirAll(filepath.Join(legacy, "themes"), 0o755)
	os.WriteFile(filepath.Join(legacy, "settings.json"), []byte(`{"workers":7,"ui_lang":"id","theme":"arang"}`), 0o644)
	os.WriteFile(filepath.Join(legacy, "library.json"), []byte(`{"favorites":[]}`), 0o644)
	os.WriteFile(filepath.Join(legacy, "themes", "x.toml"), []byte("[meta]\n"), 0o644)
	s, err := Load()
	if err != nil || s.Workers != 7 || s.Theme != "arang" || s.UILang != "en" {
		t.Fatalf("got %+v %v", s, err)
	}
	for _, p := range []string{LibraryPath(), filepath.Join(ThemesDir(), "x.toml")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s not imported", p)
		}
	}
}

func TestResolveAndEnv(t *testing.T) {
	t.Setenv("QURANIFY_MOUSE", "")
	os.Unsetenv("QURANIFY_MOUSE")
	t.Setenv("QURANIFY_MOUSE", "0")
	if Resolve(false, "MOUSE", true) {
		t.Fatal("legacy env must disable")
	}
	t.Setenv("QURANIFY_MOUSE", "1")
	if !Resolve(false, "MOUSE", false) || Resolve(true, "MOUSE", true) {
		t.Fatal("precedence")
	}
	if ExpandTilde("~/x") != filepath.Join(Home(), "x") {
		t.Fatal("ExpandTilde")
	}
}

func TestWorkersAcceptOnlyWholeNumbers(t *testing.T) {
	for in, want := range map[any]int{float64(0): 1, float64(40): 16, "8": 8, float64(-2): 4, 2.5: 4, "x": 4, "-1": 4} {
		s := Default()
		s.Merge(map[string]any{"workers": in})
		if s.Workers != want {
			t.Errorf("workers %v = %d, want %d", in, s.Workers, want)
		}
	}
}
