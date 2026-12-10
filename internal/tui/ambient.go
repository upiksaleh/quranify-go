package tui

import (
	"strconv"
	"strings"

	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/theme"
)

// ambientFileIndex is the "choose local file" row of the ambient menu.
var ambientFileIndex = len(player.Presets) + 1

func (m *Model) activeAmbientIndex() int {
	src, ok := m.ambientSource()
	switch {
	case !ok:
		return 0
	case src.Preset != "":
		for i, p := range player.Presets {
			if p == src.Preset {
				return i + 1
			}
		}
		return 1
	}
	return ambientFileIndex
}

func (m *Model) openAmbient() {
	m.ambientSel = m.activeAmbientIndex()
	m.overlay = OverlayAmbient
}

func (m *Model) ambientKey(key string) {
	switch key {
	case "esc", "B":
		m.overlay = OverlayNone
	case "up", "k":
		m.ambientSel = max(m.ambientSel-1, 0)
	case "down", "j":
		m.ambientSel = min(m.ambientSel+1, ambientFileIndex)
	case "home":
		m.ambientSel = 0
	case "end":
		m.ambientSel = ambientFileIndex
	case "enter":
		m.pickAmbient(m.ambientSel)
	case "left", "-":
		m.adjustAmbientVolume(-5)
	case "right", "+", "=":
		m.adjustAmbientVolume(5)
	}
}

func (m *Model) adjustAmbientVolume(delta int) {
	e := m.controller().Engine
	e.SetAmbientVolume(m.ambientVolume() + delta)
	if err := e.TakeAmbientError(); err != nil {
		m.flash(m.ambientTitle() + " — " + err.Error())
	}
}

func (m *Model) pickAmbient(index int) {
	m.ambientSel = index
	switch {
	case index == 0:
		m.applyAmbient(player.AmbientSource{})
	case index == ambientFileIndex:
		buffer := ""
		if src, ok := m.ambientSource(); ok && src.File != "" {
			buffer = src.File
		}
		m.input = &inputState{target: inputTarget{kind: InputAmbientFile}, buffer: buffer,
			prompt: tr("Jalur berkas audio", "Audio file path")}
	case index-1 < len(player.Presets):
		m.applyAmbient(player.AmbientSource{Preset: player.Presets[index-1]})
	}
}

func (m *Model) ambientFile(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	src, err := player.LocalAmbient(path)
	if err != nil {
		m.flash(err.Error())
		return
	}
	m.applyAmbient(src)
}

func (m *Model) applyAmbient(src player.AmbientSource) {
	e := m.controller().Engine
	err := e.SetAmbient(src)
	if err == nil {
		err = e.TakeAmbientError()
	}
	if err != nil {
		m.overlay = OverlayNone
		m.flash(m.ambientTitle() + " — " + err.Error())
	}
}

func (m *Model) drawAmbient(buf *Buffer, full Rect, hits *Hits) {
	r := overlayBox(buf, full, 46, 11, max(full.H-11, 0)/2, hits)
	if r.H < 4 || r.W < 8 {
		return
	}
	x, width := r.X+2, r.W-4
	title := on(theme.Gold, theme.Bg2).With(ModBold)
	dim := on(theme.Dim, theme.Bg2)
	put(buf, x, r.Y+1, m.ambientTitle(), title, width)
	active := m.activeAmbientIndex()
	rows := min(r.H-4, ambientFileIndex+1)
	offset := max(m.ambientSel-max(rows-1, 0), 0)
	for row := 0; row < rows && offset+row <= ambientFileIndex; row++ {
		index := offset + row
		y := r.Y + 2 + row
		var label string
		switch {
		case index == 0:
			label = tr("Mati", "Off")
		case index == ambientFileIndex:
			label = tr("Pilih berkas lokal…", "Choose local file…")
			if src, ok := m.ambientSource(); ok && src.File != "" {
				label = src.Label()
			}
		default:
			label = player.Presets[index-1].Label()
		}
		line := Rect{x, y, width, 1}
		st := on(theme.Text, theme.Bg2)
		if m.ambientSel == index {
			st = selected()
		}
		marker := " "
		if active == index {
			marker = "*"
		}
		fill(buf, line, st)
		put(buf, x, y, marker+"  "+label, st, width)
		hits.push(line, Hit{Type: HitCtrl, Ctrl: CtrlAmbientPick, N: index})
	}
	volume := tr("Volume latar", "Background volume") + " " + strconv.Itoa(m.ambientVolume()) + "%"
	y := r.Bottom() - 2
	if width >= 7 {
		put(buf, x, y, "[-]", chipStyle(), 3)
		put(buf, x+4, y, volume, dim, width-7)
		put(buf, r.Right()-5, y, "[+]", chipStyle(), 3)
		hits.push(Rect{x, y, 3, 1}, Hit{Type: HitCtrl, Ctrl: CtrlAmbientVolume, N: -5})
		hits.push(Rect{r.Right() - 5, y, 3, 1}, Hit{Type: HitCtrl, Ctrl: CtrlAmbientVolume, N: 5})
	}
	put(buf, x, r.Bottom()-1, tr("↑↓ Pilih   Enter Terapkan   Esc Tutup", "↑↓ Select   Enter Apply   Esc Close"), dim, width)
}
