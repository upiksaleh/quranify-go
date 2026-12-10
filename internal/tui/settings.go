package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ohp1x/saleh-cli/internal/config"
	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/text"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

func onOff(b bool) string {
	if b {
		return t("tui.on")
	}
	return t("tui.off")
}

// settingValue is the displayed value of setting i.
func (m *Model) settingValue(i int) string {
	s := m.settings
	switch SettingKeys[i] {
	case "ui_lang":
		return i18n.Current().Name()
	case "theme":
		th := theme.Current()
		return th.Name + " " + th.Kind.Icon()
	case "theme_auto":
		return onOff(s.ThemeAuto)
	case "mouse":
		return onOff(m.mouse)
	case "media_controls":
		if !s.MediaControls {
			return onOff(false)
		}
		return m.media.label()
	case "rtl_mode":
		return string(m.rtl.Mode)
	case "arabic_script":
		return string(m.rtl.Script)
	case "show_harakat":
		return onOff(m.rtl.Harakat)
	case "ayah_marker":
		return string(m.rtl.Marker)
	case "lang":
		return s.Lang
	case "out_dir":
		return s.OutDir
	case "workers":
		return strconv.Itoa(s.Workers)
	case "min_free_gb":
		return strconv.FormatFloat(s.MinFreeGB, 'g', -1, 64)
	}
	return ""
}

// activateSetting changes setting under the cursor; dir is +1 or -1.
func (m *Model) activateSetting(dir int) {
	i := min(max(m.setList.Sel, 0), len(SettingKeys)-1)
	s := &m.settings
	switch SettingKeys[i] {
	case "ui_lang":
		m.toggleLang()
		return
	case "theme":
		m.openThemePicker()
		return
	case "theme_auto":
		s.ThemeAuto = !s.ThemeAuto
		m.saveSettings()
		if s.ThemeAuto {
			m.flash(t("tui.themeAutoOn"))
		} else {
			m.flash(t("tui.themeAutoOff"))
		}
		return
	case "mouse":
		m.mouse = !m.mouse
		s.Mouse = m.mouse
		m.saveSettings()
		m.flash(t("tui.mouseRestart"))
		return
	case "media_controls":
		s.MediaControls = !s.MediaControls
		if s.MediaControls && m.media == nil {
			m.media = startMedia(m)
		} else if !s.MediaControls && m.media != nil {
			m.media.close()
			m.media = nil
		}
	case "rtl_mode":
		mode := m.rtl.Mode.Next()
		if dir < 0 {
			mode = mode.Next()
		}
		s.RTLMode = string(mode)
		s.RTLShaping = mode != rtl.Off
	case "arabic_script":
		sc := m.rtl.Script.Next()
		if dir < 0 {
			sc = sc.Next()
		}
		s.ArabicScript = string(sc)
	case "show_harakat":
		s.ShowHarakat = !m.rtl.Harakat
	case "ayah_marker":
		if m.rtl.Marker == rtl.Paren {
			s.AyahMarker = string(rtl.Ornament)
		} else {
			s.AyahMarker = string(rtl.Paren)
		}
	case "lang":
		if s.Lang == "eng" {
			s.Lang = "ar"
		} else {
			s.Lang = "eng"
		}
		m.mp3 = nil
		m.mp3Loading = false
		if m.colSub == ColMP3 {
			m.ensureMP3()
		}
	case "workers":
		s.Workers = (s.Workers+dir+15)%16 + 1
	case "out_dir", "min_free_gb":
		m.input = &inputState{target: inSetting, setting: i, buffer: m.settingValue(i), prompt: t("set." + SettingKeys[i])}
		return
	}
	m.applySettings()
}

func (m *Model) commitSetting(i int, value string) {
	value = strings.TrimSpace(value)
	switch SettingKeys[i] {
	case "out_dir":
		if value == "" {
			m.flash(t("tui.invalidValue", SettingKeys[i]))
			return
		}
		m.settings.OutDir = value
	case "min_free_gb":
		v, err := strconv.ParseFloat(value, 64)
		if err != nil || v < 0 {
			m.flash(t("tui.invalidValue", SettingKeys[i]))
			return
		}
		m.settings.MinFreeGB = v
	}
	m.applySettings()
}

func (m *Model) saveSettings() {
	if err := m.settings.SaveTo(m.opt.SettingsPath); err != nil {
		m.flash(t("tui.saveFailed", err))
	}
}

// applySettings re-resolves derived options, saves and redraws.
func (m *Model) applySettings() {
	old := m.script()
	m.rtl = rtl.Resolve(m.opt.Overrides, os.Getenv, m.settings)
	if m.script() != old {
		m.verses = map[int][]text.Verse{}
		m.basmala = map[int]string{}
	}
	m.saveSettings()
	m.flash(t("tui.settingsSaved"))
	m.refreshAll()
	m.requestVerses(m.text.surah)
}

func (m *Model) toggleLang() {
	next := i18n.Current().Next()
	i18n.Set(next)
	m.settings.UILang = string(next)
	m.defaultDisplay()
	m.saveSettings()
	m.refreshAll()
	m.flash(t("tui.language", next.Name()))
}

// ---- themes ----

func (m *Model) applyTheme(th *theme.Theme, persist bool) {
	theme.SetCurrent(th)
	if !persist {
		return
	}
	spec := th.ID
	if th.IsCustom() {
		spec = th.Path
	}
	m.settings.Theme = spec
	m.settings.ThemeAuto = false
	m.saveSettings()
}

func (m *Model) stepTheme(step int) {
	th := m.themes.Step(theme.Current().ID, step)
	if m.overlay == OverlayTheme && m.pick != nil {
		m.pick.list.select_(m.themes.Position(th.ID))
		theme.SetCurrent(th)
		return
	}
	m.applyTheme(th, true)
	m.flash(t("tui.theme", th.Name))
}

func (m *Model) openThemePicker() {
	cur := theme.Current()
	m.pick = &themePick{original: cur}
	m.pick.list.select_(max(m.themes.Position(cur.ID), 0))
	m.overlay = OverlayTheme
}

func (m *Model) themeKey(key string) {
	if m.pick == nil {
		m.overlay = OverlayNone
		return
	}
	n := len(m.themes.Themes)
	switch key {
	case "up", "k":
		m.pick.list.select_((m.pick.list.Sel + n - 1) % n)
	case "down", "j":
		m.pick.list.select_((m.pick.list.Sel + 1) % n)
	case "ctrl+t":
		m.pick.list.select_((m.pick.list.Sel + 1) % n)
	case "enter":
		th := m.themes.Themes[m.pick.list.Sel]
		m.applyTheme(th, true)
		m.overlay, m.pick = OverlayNone, nil
		m.flash(t("tui.theme", th.Name))
		return
	case "esc", "q":
		theme.SetCurrent(m.pick.original)
		m.overlay, m.pick = OverlayNone, nil
		return
	default:
		return
	}
	theme.SetCurrent(m.themes.Themes[m.pick.list.Sel])
}

// reloadThemes rereads custom theme files.
func (m *Model) reloadThemes() {
	cat := theme.LoadCatalog(config.ThemesDir())
	m.themes = cat
	if th, ok := cat.Find(theme.Current().ID); ok {
		theme.SetCurrent(th)
	}
	msg := t("tui.themesReloaded", len(cat.Themes))
	if len(cat.Warnings) > 0 {
		msg += " · " + fmt.Sprint(len(cat.Warnings)) + " " + t("tui.warnings")
	}
	m.flash(msg)
}
