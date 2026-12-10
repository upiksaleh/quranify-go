package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings are the persistent user preferences stored in settings.json.
type Settings struct {
	OutDir        string   `json:"out_dir"`
	Workers       int      `json:"workers"`
	MinFreeGB     float64  `json:"min_free_gb"`
	Lang          string   `json:"lang"`
	RTLShaping    bool     `json:"rtl_shaping"`
	RTLMode       string   `json:"rtl_mode"`
	ArabicScript  string   `json:"arabic_script"`
	ShowHarakat   bool     `json:"show_harakat"`
	AyahMarker    string   `json:"ayah_marker"`
	UILang        string   `json:"ui_lang"`
	Mouse         bool     `json:"mouse"`
	MediaControls bool     `json:"media_controls"`
	Theme         string   `json:"theme"`
	ThemeAuto     bool     `json:"theme_auto"`
	ThemeLight    string   `json:"theme_light"`
	ThemeDark     string   `json:"theme_dark"`
	Volume        int      `json:"volume"`
	AmbientVolume int      `json:"ambient_volume"`
	Translations  []string `json:"translations"`
}

// Defaults.
const (
	DefaultTheme      = "malam-madinah"
	DefaultThemeLight = "fajar"
	DefaultWorkers    = 4
	DefaultMinFreeGB  = 5.0
	DefaultVolume     = 70
	DefaultAmbientVol = 15
)

// Default returns the default settings.
func Default() Settings {
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	return Settings{
		OutDir:        filepath.Join(wd, "quran-data"),
		Workers:       DefaultWorkers,
		MinFreeGB:     DefaultMinFreeGB,
		Lang:          "eng",
		RTLShaping:    true,
		ArabicScript:  "simple",
		ShowHarakat:   true,
		AyahMarker:    "paren",
		UILang:        "en",
		Mouse:         true,
		MediaControls: true,
		Theme:         DefaultTheme,
		ThemeLight:    DefaultThemeLight,
		ThemeDark:     DefaultTheme,
		Volume:        DefaultVolume,
		AmbientVolume: DefaultAmbientVol,
		Translations:  []string{"id.indonesian", "en.sahih"},
	}
}

func truthyValue(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case float64:
		return x != 0, true
	case string:
		return Truthy(x), true
	}
	return false, false
}

func numberValue(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// countValue reads a non-negative whole number (or a string holding one);
// anything else is ignored.
func countValue(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, x >= 0 && x == math.Trunc(x)
	case string:
		n, err := strconv.ParseUint(strings.TrimSpace(x), 10, 32)
		return float64(n), err == nil
	}
	return 0, false
}

func clampInt(v float64, lo, hi int) int {
	return int(math.Max(float64(lo), math.Min(float64(hi), v)))
}

// Merge applies values from a decoded JSON object leniently: values of the
// wrong type are ignored and numbers are clamped to sensible ranges.
func (s *Settings) Merge(m map[string]any) {
	str := func(key string, dst *string, allowEmpty bool) {
		if v, ok := m[key].(string); ok && (allowEmpty || strings.TrimSpace(v) != "") {
			*dst = strings.TrimSpace(v)
		}
	}
	boolean := func(key string, dst *bool) {
		if v, ok := truthyValue(m[key]); ok {
			*dst = v
		}
	}
	str("out_dir", &s.OutDir, false)
	if n, ok := countValue(m["workers"]); ok {
		s.Workers = clampInt(n, 1, 16)
	}
	if n, ok := numberValue(m["min_free_gb"]); ok {
		s.MinFreeGB = math.Max(0, n)
	}
	str("lang", &s.Lang, false)
	boolean("rtl_shaping", &s.RTLShaping)
	str("rtl_mode", &s.RTLMode, true)
	str("arabic_script", &s.ArabicScript, false)
	boolean("show_harakat", &s.ShowHarakat)
	str("ayah_marker", &s.AyahMarker, false)
	str("ui_lang", &s.UILang, false)
	boolean("mouse", &s.Mouse)
	boolean("media_controls", &s.MediaControls)
	str("theme", &s.Theme, false)
	str("theme_light", &s.ThemeLight, false)
	str("theme_dark", &s.ThemeDark, false)
	boolean("theme_auto", &s.ThemeAuto)
	if n, ok := numberValue(m["volume"]); ok {
		s.Volume = clampInt(n, 0, 100)
	}
	if n, ok := numberValue(m["ambient_volume"]); ok {
		s.AmbientVolume = clampInt(n, 0, 100)
	}
	if arr, ok := m["translations"].([]any); ok {
		var out []string
		for _, v := range arr {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		s.Translations = out
	}
}

func readObject(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// LoadFrom reads settings from path. A missing or malformed file yields the
// defaults; the error is only returned for malformed files so callers can
// warn about them.
func LoadFrom(path string) (Settings, error) {
	s := Default()
	m, err := readObject(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return s, nil
		}
		return s, err
	}
	s.Merge(m)
	return s, nil
}

// Load reads the settings file, importing quranify settings on first run.
func Load() (Settings, error) {
	path := SettingsPath()
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		importLegacy()
	}
	return LoadFrom(path)
}

// SaveTo writes settings to path atomically, preserving unknown keys.
func (s Settings) SaveTo(path string) error {
	base, err := readObject(path)
	if err != nil || base == nil {
		base = map[string]any{}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var mine map[string]any
	if err := json.Unmarshal(raw, &mine); err != nil {
		return err
	}
	for k, v := range mine {
		base[k] = v
	}
	out, err := json.MarshalIndent(base, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(out, '\n'), 0o644)
}

// Save writes the settings file.
func (s Settings) Save() error { return s.SaveTo(SettingsPath()) }

// OutPath is the download directory with "~" expanded.
func (s Settings) OutPath() string { return ExpandTilde(s.OutDir) }

// WriteFileAtomic writes data to a temporary file and renames it into place.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// importLegacy copies quranify's settings (except the interface language,
// whose default differs) and library into the quranify-go config directory.
func importLegacy() {
	legacy := LegacyConfigDir()
	if m, err := readObject(filepath.Join(legacy, "settings.json")); err == nil {
		delete(m, "ui_lang")
		s := Default()
		s.Merge(m)
		_ = s.Save()
	}
	if _, err := os.Stat(LibraryPath()); errors.Is(err, fs.ErrNotExist) {
		if raw, err := os.ReadFile(filepath.Join(legacy, "library.json")); err == nil && json.Valid(raw) {
			_ = WriteFileAtomic(LibraryPath(), raw, 0o644)
		}
	}
	if _, err := os.Stat(ThemesDir()); errors.Is(err, fs.ErrNotExist) {
		entries, err := os.ReadDir(filepath.Join(legacy, "themes"))
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".toml") {
				continue
			}
			if raw, err := os.ReadFile(filepath.Join(legacy, "themes", e.Name())); err == nil {
				_ = WriteFileAtomic(filepath.Join(ThemesDir(), e.Name()), raw, 0o644)
			}
		}
	}
}
