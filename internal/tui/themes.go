package tui

import (
	"fmt"
	"path/filepath"

	"github.com/upiksaleh/quranify-go/internal/theme"
)

// themePick is the open theme picker.
type themePick struct {
	sel int
	// original is the theme before the picker opened; Esc restores it.
	original *theme.Theme
}

func (m *Model) useTheme(t *theme.Theme) {
	m.themeID = t.ID
	theme.SetCurrent(t)
}

// persistTheme saves the theme choice to settings.json.
func (m *Model) persistTheme(id string) {
	m.settings.Theme = id
	autoOff := m.settings.ThemeAuto
	m.settings.ThemeAuto = false
	if err := m.settings.SaveTo(m.opt.SettingsPath); err != nil {
		m.flash(tr("Gagal menyimpan tema: ", "Could not save the theme: ") + err.Error())
		return
	}
	t := theme.Current()
	msg := fmt.Sprintf("%s %s %s · Ctrl+T %s", tr("Tema:", "Theme:"), t.Name, t.Kind.Icon(), tr("berikutnya", "next"))
	switch m.opt.ThemeSource {
	case theme.FromFlag:
		msg += tr(" · (--theme tetap menimpa saat start)", " · (--theme still overrides at start)")
	case theme.FromEnv:
		msg += tr(" · (QURANIFY_THEME tetap menimpa saat start)", " · (QURANIFY_THEME still overrides at start)")
	}
	if autoOff {
		msg += tr(" · ikuti terang/gelap terminal dimatikan", " · follow terminal light/dark turned off")
	}
	m.flash(msg)
}

// cycleTheme moves to the next (1) or previous (-1) theme and saves it.
func (m *Model) cycleTheme(step int) {
	next := m.themes.Step(m.themeID, step).Clone()
	m.useTheme(next)
	m.persistTheme(next.ID)
}

// chooseTheme applies and saves a theme by id.
func (m *Model) chooseTheme(id string) bool {
	t, ok := m.themes.Find(id)
	if !ok {
		m.flash(tr("Tema \"", "Theme \"") + id + tr("\" tidak ditemukan", "\" not found"))
		return false
	}
	t = t.Clone()
	m.useTheme(t)
	m.persistTheme(t.ID)
	return true
}

func (m *Model) openThemePicker() {
	sel := max(m.themes.Position(m.themeID), 0)
	m.themePick = &themePick{sel: sel, original: theme.Current().Clone()}
	m.overlay = OverlayThemePicker
}

// pickerMove previews another theme without saving it.
func (m *Model) pickerMove(d int) {
	n := max(len(m.themes.Themes), 1)
	if m.themePick == nil {
		return
	}
	m.themePick.sel = ((m.themePick.sel+d)%n + n) % n
	m.pickerPreview()
}

func (m *Model) pickerSelect(i int) {
	if i >= len(m.themes.Themes) {
		return
	}
	if m.themePick != nil {
		m.themePick.sel = i
	}
	m.pickerPreview()
}

func (m *Model) pickerPreview() {
	if m.themePick == nil {
		return
	}
	if p := m.themePick.sel; p < len(m.themes.Themes) {
		m.useTheme(m.themes.Themes[p].Clone())
	}
}

// pickerConfirm saves the previewed theme.
func (m *Model) pickerConfirm() {
	p := m.themePick
	m.themePick = nil
	m.overlay = OverlayNone
	if p != nil && p.sel < len(m.themes.Themes) {
		t := m.themes.Themes[p.sel].Clone()
		m.useTheme(t)
		m.persistTheme(t.ID)
	}
}

// pickerCancel restores the theme from before the picker opened.
func (m *Model) pickerCancel() {
	p := m.themePick
	m.themePick = nil
	m.overlay = OverlayNone
	if p != nil {
		m.useTheme(p.original)
	}
}

// reloadThemes rereads themes/*.toml.
func (m *Model) reloadThemes() {
	m.themes = theme.LoadCatalog(m.themesDir())
	if t, ok := m.themes.Find(m.themeID); ok {
		m.useTheme(t.Clone())
	}
	n, w := m.themes.CustomCount(), len(m.themes.Warnings)
	m.flash(tr(fmt.Sprintf("Tema dimuat ulang: %d kustom, %d peringatan", n, w),
		fmt.Sprintf("Themes reloaded: %d custom, %d warnings", n, w)))
}

// themesDir is the custom theme folder beside settings.json.
func (m *Model) themesDir() string { return filepath.Join(filepath.Dir(m.opt.SettingsPath), "themes") }
