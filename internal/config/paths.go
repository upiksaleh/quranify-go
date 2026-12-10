// Package config resolves directories, environment variables and the
// persistent settings file.
package config

import (
	"os"
	"path/filepath"
	"strings"
)

// AppName is the directory name used below the user config and cache dirs.
const AppName = "quranify-go"

// LegacyAppName is the directory used by quranify-rs; its settings and library
// are imported on first run.
const LegacyAppName = "quranify-dl"

func envDir(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return ""
}

// Home returns the user's home directory or ".".
func Home() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

func configBase() string {
	if d := envDir("XDG_CONFIG_HOME"); d != "" {
		return d
	}
	if d, err := os.UserConfigDir(); err == nil {
		return d
	}
	return filepath.Join(Home(), ".config")
}

func cacheBase() string {
	if d := envDir("XDG_CACHE_HOME"); d != "" {
		return d
	}
	if d, err := os.UserCacheDir(); err == nil {
		return d
	}
	return filepath.Join(Home(), ".cache")
}

// ConfigDir is $XDG_CONFIG_HOME/quranify-go (or the platform equivalent). It can be
// overridden with QURANIFY_CONFIG_DIR.
func ConfigDir() string {
	if d := envDir("QURANIFY_CONFIG_DIR"); d != "" {
		return d
	}
	return filepath.Join(configBase(), AppName)
}

// CacheDir is $XDG_CACHE_HOME/quranify-go (or the platform equivalent). It can be
// overridden with QURANIFY_CACHE_DIR.
func CacheDir() string {
	if d := envDir("QURANIFY_CACHE_DIR"); d != "" {
		return d
	}
	return filepath.Join(cacheBase(), AppName)
}

// LegacyConfigDir is the quranify configuration directory.
func LegacyConfigDir() string { return filepath.Join(configBase(), LegacyAppName) }

// LegacyCacheDir is the quranify cache directory.
func LegacyCacheDir() string { return filepath.Join(cacheBase(), LegacyAppName) }

// SettingsPath is the settings file.
func SettingsPath() string { return filepath.Join(ConfigDir(), "settings.json") }

// LibraryPath is the favourites and history file.
func LibraryPath() string { return filepath.Join(ConfigDir(), "library.json") }

// ThemesDir holds custom TOML themes.
func ThemesDir() string { return filepath.Join(ConfigDir(), "themes") }

// ExpandTilde expands a leading "~" to the home directory.
func ExpandTilde(p string) string {
	if p == "~" {
		return Home()
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~"+string(filepath.Separator)) {
		return filepath.Join(Home(), p[2:])
	}
	return p
}
