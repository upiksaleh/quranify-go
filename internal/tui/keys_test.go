package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestKeyEventsFromBubbleTea(t *testing.T) {
	cases := []struct {
		in   tea.Key
		want keyEv
	}{
		{tea.Key{Code: 'a', Text: "a"}, keyEv{code: "a"}},
		{tea.Key{Code: 't', ShiftedCode: 'T', Text: "T", Mod: tea.ModShift}, keyEv{code: "T", shift: true}},
		{tea.Key{Code: 't', Mod: tea.ModCtrl}, keyEv{code: "t", ctrl: true}},
		{tea.Key{Code: 't', Mod: tea.ModCtrl | tea.ModShift}, keyEv{code: "T", ctrl: true, shift: true}},
		{tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}, keyEv{code: "backtab"}},
		{tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift}, keyEv{code: "left", shift: true}},
		{tea.Key{Code: tea.KeySpace, Text: " "}, keyEv{code: " "}},
		{tea.Key{Code: tea.KeyEnter}, keyEv{code: "enter"}},
		{tea.Key{Code: tea.KeyF3}, keyEv{code: "f3"}},
		{tea.Key{Code: 'x', Mod: tea.ModAlt}, keyEv{code: "x"}},
		{tea.Key{Code: tea.KeyMediaPlayPause}, keyEv{media: "playpause"}},
		{tea.Key{Code: tea.KeyMediaNext}, keyEv{media: "next"}},
		{tea.Key{Code: tea.KeyMute}, keyEv{media: "mute"}},
	}
	for _, c := range cases {
		got := keyEvents(c.in)
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%+v -> %+v, want %+v", c.in, got, c.want)
		}
	}
	if got := keyEvents(tea.Key{Code: tea.KeyExtended, Text: "ab"}); len(got) != 2 || got[1].code != "b" {
		t.Errorf("text burst -> %+v", got)
	}
}

func TestCtrlShiftTCyclesThemeBack(t *testing.T) {
	m := testModel(t, "en")
	start := m.themeID
	m.onKey(keyEv{code: "t", ctrl: true})
	next := m.themeID
	if next == start {
		t.Fatal("Ctrl+T should change the theme")
	}
	m.onKey(keyEv{code: "T", ctrl: true, shift: true})
	if m.themeID != start {
		t.Fatalf("Ctrl+Shift+T went to %s, want %s", m.themeID, start)
	}
}

func TestOtherCtrlKeysActAsPlainKeys(t *testing.T) {
	m := testModel(t, "en")
	m.onKey(keyEv{code: "p", ctrl: true})
	if m.overlay != OverlayPalette {
		t.Fatal("Ctrl+P opens the palette")
	}
	m.onKey(keyEv{code: "a", ctrl: true})
	if m.palette.query != "a" {
		t.Fatalf("Ctrl+A in the palette typed %q, want \"a\"", m.palette.query)
	}
}

func TestTerminalMediaKeysNeedKeyboardProtocol(t *testing.T) {
	m := testModel(t, "en")
	m.onKey(keyEv{media: "mute"})
	if m.ctl != nil {
		t.Fatal("media keys are ignored while the kitty protocol is off")
	}
	m.kbMedia = true
	m.onKey(keyEv{media: "record"})
	if m.ctl != nil {
		t.Fatal("record has no command")
	}
}
