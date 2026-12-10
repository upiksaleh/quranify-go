package config

import (
	"os"
	"strings"
)

// Env returns the value of SALEH_<name>, falling back to QURANIFY_<name> so
// existing quranify environments keep working.
func Env(name string) (string, bool) {
	for _, prefix := range []string{"SALEH_", "QURANIFY_"} {
		if v, ok := os.LookupEnv(prefix + name); ok {
			return v, true
		}
	}
	return "", false
}

// Truthy interprets a flag value: 0/false/no/off/tidak/n are false, anything
// else is true.
func Truthy(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no", "off", "tidak", "n":
		return false
	}
	return true
}

// EnvFlag reads a boolean SALEH_<name> variable.
func EnvFlag(name string) (value, ok bool) {
	raw, ok := Env(name)
	if !ok {
		return false, false
	}
	return Truthy(raw), true
}

// Resolve applies the usual precedence for an on/off feature: a disabling
// command-line flag wins, then the environment, then the stored setting.
func Resolve(cliOff bool, envName string, setting bool) bool {
	if cliOff {
		return false
	}
	if v, ok := EnvFlag(envName); ok {
		return v
	}
	return setting
}
