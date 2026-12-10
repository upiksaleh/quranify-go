package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/player"
)

// keyEv is a key press: code is a single character or a named key ("up",
// "enter", "esc", "backtab", "f1", …).
type keyEv struct {
	code  string
	ctrl  bool
	shift bool
	// media is a terminal media key (see media.FromKey); code is empty then.
	media string
}

func key(c string) keyEv { return keyEv{code: c} }

// isChar reports whether the key is one printable character.
// Modifiers are ignored here, as in the reference implementation: Ctrl+A in
// a text field types "a".
func (k keyEv) isChar() bool { return len([]rune(k.code)) == 1 }

func (m *Model) markStatusStale() { m.lastStatus = time.Now().Add(-time.Second) }

func (m *Model) onKey(k keyEv) {
	if k.ctrl {
		switch k.code {
		case "c", "q":
			m.quit = true
			return
		case "p", "k":
			m.openPalette("")
			return
		case "t", "T":
			step := 1
			if k.shift || k.code == "T" {
				step = -1
			}
			if m.overlay == OverlayThemePicker {
				m.pickerMove(step)
			} else {
				m.cycleTheme(step)
			}
			return
		}
	}
	if k.media != "" {
		m.mediaKey(k.media)
		return
	}
	if m.input != nil {
		inp := m.input
		m.input = nil
		m.inputKey(inp, k)
		return
	}
	switch m.overlay {
	case OverlayPalette:
		m.paletteKey(k)
		return
	case OverlayAmbient:
		m.ambientKey(k.code)
		return
	case OverlayThemePicker:
		switch k.code {
		case "esc", "q":
			m.pickerCancel()
		case "enter":
			m.pickerConfirm()
		case "up", "k", "backtab":
			m.pickerMove(-1)
		case "down", "j", "tab":
			m.pickerMove(1)
		case "home":
			m.pickerSelect(0)
		case "end":
			m.pickerSelect(max(len(m.themes.Themes)-1, 0))
		}
		return
	case OverlayHelp:
		switch k.code {
		case "down", "j":
			m.helpScroll++
		case "up", "k":
			m.helpScroll = max(m.helpScroll-1, 0)
		case "pgdown":
			m.helpScroll += 10
		case "pgup":
			m.helpScroll = max(m.helpScroll-10, 0)
		default:
			m.overlay = OverlayNone
		}
		return
	case OverlayDrawer:
		if m.drawerKey(k) {
			return
		}
	}
	switch k.code {
	case "Q":
		m.quit = true
		return
	case "?":
		m.overlay = OverlayHelp
		m.helpScroll = 0
		return
	case "q":
		if m.overlay == OverlayDrawer {
			m.overlay = OverlayNone
		} else {
			m.overlay = OverlayDrawer
		}
		m.playSel = 0
		if m.ctl != nil {
			m.playSel = m.ctl.Playlist.Index
		}
		return
	case "n":
		if m.tab == TabNowPlaying {
			m.closeNowPlaying()
		} else {
			m.setTab(TabNowPlaying)
		}
		return
	case "B":
		m.playerCmd(CtrlAmbient)
		return
	case "L":
		m.toggleLang()
		return
	case "1", "2", "3", "4", "5", "6":
		m.overlay = OverlayNone
		m.setTab(sections[int(k.code[0]-'1')])
		return
	case "f1", "f2", "f3", "f4", "f5", "f6":
		m.overlay = OverlayNone
		m.setTab(sections[int(k.code[1]-'1')])
		return
	case "tab", "backtab":
		if m.hasPanes() {
			if m.curFocus() == FocusList {
				m.setFocus(FocusDetail)
			} else {
				m.setFocus(FocusList)
			}
		} else if !m.tab.isReader() {
			i, n := m.tab.index(), len(sections)
			j := (i + 1) % n
			if k.code == "backtab" {
				j = (i + n - 1) % n
			}
			m.setTab(sections[j])
		}
		return
	}
	if m.tabKey(k) {
		m.syncDetails()
		return
	}
	m.playerKey(k)
}

// hasPanes reports whether the section has a list and a detail pane.
func (m *Model) hasPanes() bool {
	switch m.tab {
	case TabReciter, TabSurah:
		return true
	case TabKoleksi:
		return m.kolSub == kolKoleksi || m.kolSub == kolGrup || m.kolSub == kolMP3
	}
	return false
}

func (m *Model) openPalette(q string) {
	m.overlay = OverlayPalette
	m.palette.query = q
	m.palette.selected = 0
}

func (m *Model) inputKey(inp *inputState, k keyEv) {
	switch {
	case k.code == "esc":
		if inp.target.kind == InputFilter {
			id := inp.target.browse
			m.b(id).Query = ""
			m.rebuild(id)
			m.b(id).SelectFirstActionable()
			m.syncDetails()
		}
		if inp.target.kind == InputQariSearch {
			m.qari.query = ""
		}
	case k.code == "enter":
		m.submitInput(inp)
	case k.code == "up" || k.code == "down":
		if inp.target.kind == InputFilter {
			d := 1
			if k.code == "up" {
				d = -1
			}
			m.b(inp.target.browse).MoveSel(d)
			m.syncDetails()
		} else if inp.target.kind == InputQariSearch {
			listNav(k.code, &m.qari.selected, len(m.qariList()))
		}
		m.input = inp
	case k.code == "backspace":
		if r := []rune(inp.buffer); len(r) > 0 {
			inp.buffer = string(r[:len(r)-1])
		}
		m.input = inp
		m.inputChanged()
	case k.isChar():
		inp.buffer += k.code
		m.input = inp
		m.inputChanged()
	default:
		m.input = inp
	}
}

func (m *Model) submitInput(inp *inputState) {
	switch inp.target.kind {
	case InputAmbientFile:
		m.ambientFile(inp.buffer)
	case InputSurahSpec:
		v, err := names.ParseSurahSpec(inp.buffer)
		if err != nil {
			m.flash(err.Error())
			return
		}
		m.surah.marked = map[int]bool{}
		for _, n := range v {
			m.surah.marked[n] = true
		}
		m.flash(fmt.Sprintf("%d surah %s", len(m.surah.marked), t("selected")))
	case InputSetting:
		buf := strings.TrimSpace(inp.buffer)
		if settingKeys[inp.target.setting] == "out_dir" {
			if buf != "" {
				m.settings.OutDir = buf
			}
		} else if v, err := strconv.ParseFloat(buf, 64); err == nil {
			m.settings.MinFreeGB = max(v, 0)
		}
		m.applySettings()
	}
}

func (m *Model) inputChanged() {
	inp := m.input
	if inp == nil {
		return
	}
	switch inp.target.kind {
	case InputFilter:
		id := inp.target.browse
		m.b(id).Query = inp.buffer
		m.rebuild(id)
		m.b(id).SelectFirstActionable()
		m.syncDetails()
	case InputQariSearch:
		m.qari.query = inp.buffer
		m.qari.selected = 0
	}
}

func (m *Model) startFilter(id BrowseID) {
	m.input = &inputState{target: inputTarget{kind: InputFilter, browse: id}, buffer: m.b(id).Query, prompt: t("search")}
}

func (m *Model) paletteKey(k keyEv) {
	switch {
	case k.code == "esc":
		m.overlay = OverlayNone
	case k.code == "up":
		m.palette.selected = max(m.palette.selected-1, 0)
	case k.code == "down" || k.code == "tab":
		n := len(m.paletteItems(m.palette.query))
		m.palette.selected = min(m.palette.selected+1, max(n-1, 0))
	case k.code == "pgdown":
		n := len(m.paletteItems(m.palette.query))
		m.palette.selected = min(m.palette.selected+8, max(n-1, 0))
	case k.code == "pgup":
		m.palette.selected = max(m.palette.selected-8, 0)
	case k.code == "enter":
		m.runPalette(m.palette.selected)
	case k.code == "backspace":
		if r := []rune(m.palette.query); len(r) > 0 {
			m.palette.query = string(r[:len(r)-1])
		}
		m.palette.selected = 0
	case k.isChar():
		m.palette.query += k.code
		m.palette.selected = 0
	}
}

func (m *Model) runPalette(i int) {
	items := m.paletteItems(m.palette.query)
	if i < 0 || i >= len(items) {
		return
	}
	it := items[i].kind
	m.overlay = OverlayNone
	switch it.kind {
	case palReciter:
		m.showReciter(it.id)
	case palSurah:
		m.showSurah(it.n)
	case palCollection:
		m.showCollection(it.slug)
	case palGroup:
		m.showGroup(it.slug)
	case palStory:
		m.showKol(kolCerita)
		b := m.b(BStories)
		for p, r := range b.Rows {
			if r.Action.Kind == ActPlayStory && r.Action.ID == it.id {
				b.Selected = p
				break
			}
		}
		m.playStory(it.id)
	case palSection:
		m.setTab(it.tab)
	case palRead:
		m.openReading(it.n, it.ayah)
	case palTheme:
		m.chooseTheme(it.theme)
	case palCmd:
		switch it.cmd {
		case "play":
			m.playerCmd(CtrlPlay)
		case "next":
			m.playerCmd(CtrlNext)
		case "prev":
			m.playerCmd(CtrlPrev)
		case "stop":
			m.playerCmd(CtrlStop)
		case "repeat":
			m.cycleRepeat()
		case "shuffle":
			m.shuffleQueue()
		case "mute":
			m.playerCmd(CtrlMute)
		case "speed":
			m.playerCmd(CtrlSpeed)
		case "sleep":
			m.playerCmd(CtrlSleep)
		case "ambient":
			m.playerCmd(CtrlAmbient)
		case "drawer":
			m.overlay = OverlayDrawer
		case "nowplaying":
			m.setTab(TabNowPlaying)
		case "continue":
			m.continueLast()
		case "lang":
			m.toggleLang()
		case "help":
			m.overlay = OverlayHelp
		case "theme":
			m.openThemePicker()
		case "theme_next":
			m.cycleTheme(1)
		case "theme_prev":
			m.cycleTheme(-1)
		case "theme_reload":
			m.reloadThemes()
		case "quit":
			m.quit = true
		}
	}
}

// openReading opens surah n (at ayah a, 0 for none) in the reader.
func (m *Model) openReading(n, a int) {
	m.text.surah = n
	m.text.scroll = 0
	m.text.cursor = -1
	if a > 0 {
		m.text.cursor = a - 1
	}
	m.setTab(TabReading)
}

func (m *Model) drawerKey(k keyEv) bool {
	if listNav(k.code, &m.playSel, m.queueLen()) {
		return true
	}
	switch k.code {
	case "esc":
		m.overlay = OverlayNone
	case "enter":
		m.playQueueIndex(m.playSel)
	case "x", "delete":
		m.queueRemove(m.playSel)
	case "K":
		m.queueMove(m.playSel, -1)
	case "J":
		m.queueMove(m.playSel, 1)
	case "C":
		m.queueClearUpcoming()
	default:
		return false
	}
	return true
}

func (m *Model) playerCmd(c Ctrl) { m.playerCtrl(c, 0) }

func (m *Model) playerCtrl(c Ctrl, n int) {
	switch c {
	case CtrlPlay:
		idle := true
		if m.ctl != nil {
			s := m.ctl.Engine.Status().State
			idle = s == player.Idle || s == player.Stopped
		}
		if idle && m.queueLen() > 0 {
			i := 0
			if m.ctl != nil {
				i = m.ctl.Playlist.Index
			}
			m.playQueueIndex(i)
		} else if m.ctl != nil {
			m.ctl.Engine.TogglePause()
		}
	case CtrlNext:
		if m.ctl != nil {
			if _, _, err := m.ctl.Next(); err != nil {
				m.flash(err.Error())
			}
		}
		m.afterTrackChange()
	case CtrlPrev:
		if m.ctl != nil {
			if _, err := m.ctl.Prev(); err != nil {
				m.flash(err.Error())
			}
		}
		m.afterTrackChange()
	case CtrlStop:
		if m.ctl != nil {
			m.ctl.Engine.Stop()
		}
	case CtrlShuffle:
		m.shuffleQueue()
	case CtrlRepeat:
		m.cycleRepeat()
	case CtrlVolDown:
		if m.ctl != nil {
			m.ctl.Engine.AdjustVolume(-5)
		}
	case CtrlVolUp:
		if m.ctl != nil {
			m.ctl.Engine.AdjustVolume(5)
		}
	case CtrlQueue:
		if m.overlay == OverlayDrawer {
			m.overlay = OverlayNone
		} else {
			m.overlay = OverlayDrawer
		}
	case CtrlOpen:
		if m.tab == TabNowPlaying {
			m.closeNowPlaying()
		} else {
			m.setTab(TabNowPlaying)
		}
	case CtrlMute:
		m.toggleMute()
	case CtrlSpeed:
		m.cycleSpeed()
	case CtrlSleep:
		m.cycleSleep()
	case CtrlAmbient:
		m.openAmbient()
	case CtrlAmbientPick:
		m.pickAmbient(n)
	case CtrlAmbientVolume:
		m.adjustAmbientVolume(n)
	case CtrlRetry:
		m.retry()
	}
	m.markStatusStale()
}

func (m *Model) seek(secs float64) {
	if m.ctl != nil {
		m.ctl.Engine.Seek(secs)
	}
	m.markStatusStale()
}

// playerKey handles the global player keys.
func (m *Model) playerKey(k keyEv) bool {
	switch k.code {
	case " ":
		m.playerCmd(CtrlPlay)
	case ">":
		m.playerCmd(CtrlNext)
	case "<":
		m.playerCmd(CtrlPrev)
	case "left":
		if k.shift {
			m.seek(-30)
		} else {
			m.seek(-10)
		}
	case "right":
		if k.shift {
			m.seek(30)
		} else {
			m.seek(10)
		}
	case ",":
		m.seek(-10)
	case ".":
		m.seek(10)
	case "+", "=":
		m.playerCmd(CtrlVolUp)
	case "-":
		m.playerCmd(CtrlVolDown)
	case "S":
		m.playerCmd(CtrlStop)
	case "M":
		m.playerCmd(CtrlMute)
	case "V":
		m.playerCmd(CtrlSpeed)
	case "T":
		m.playerCmd(CtrlSleep)
	case "r":
		m.cycleRepeat()
	case "s":
		m.shuffleQueue()
	default:
		return false
	}
	return true
}

func (m *Model) tabKey(k keyEv) bool {
	switch m.tab {
	case TabHome:
		return m.homeKey(k)
	case TabReciter, TabSurah:
		id, _ := m.activeBrowse()
		if m.curFocus() == FocusList {
			switch {
			case k.code == "enter":
				m.setFocus(FocusDetail)
				if m.tab == TabSurah {
					m.requestVerses(m.surSelected())
				}
				return true
			case (k.code == "g" || k.code == "o" || k.code == "w") && m.tab == TabReciter:
				m.clickFilter(map[string]int{"g": 1, "o": 2, "w": 3}[k.code])
				return true
			case k.code == "t" && m.tab == TabSurah:
				m.openReading(m.surSelected(), 0)
				return true
			case k.code == "p":
				m.activateBrowse(id, true)
				return true
			case k.code == "P":
				d := BSurDetail
				if m.tab == TabReciter {
					d = BRecDetail
				}
				m.playAll(d, false)
				return true
			case k.code == "m" && m.tab == TabReciter:
				m.cycleMoshaf()
				return true
			}
		} else {
			switch {
			case k.code == "esc" || k.code == "backspace":
				m.setFocus(FocusList)
				return true
			case k.code == "m" && m.tab == TabReciter:
				m.cycleMoshaf()
				return true
			case k.code == "t" && m.tab == TabSurah:
				m.openReading(m.surSelected(), 0)
				return true
			}
		}
		return m.browseKey(id, k)
	case TabKoleksi:
		n := len(kolSubtabs)
		switch k.code {
		case "]":
			m.showKol((m.kolSub + 1) % n)
			return true
		case "[":
			m.showKol((m.kolSub + n - 1) % n)
			return true
		}
		switch m.kolSub {
		case kolMP3:
			return m.mp3Key(k)
		case kolKatalog:
			return m.catalogKey(k)
		}
		id, _ := m.activeBrowse()
		if m.hasPanes() {
			if m.curFocus() == FocusList && k.code == "enter" {
				m.setFocus(FocusDetail)
				return true
			}
			if m.curFocus() == FocusDetail && (k.code == "esc" || k.code == "backspace") {
				m.setFocus(FocusList)
				return true
			}
		}
		return m.browseKey(id, k)
	case TabPustaka:
		n := len(pusSubtabs)
		switch k.code {
		case "]":
			m.pusSub = (m.pusSub + 1) % n
			return true
		case "[":
			m.pusSub = (m.pusSub + n - 1) % n
			return true
		}
		switch m.pusSub {
		case pusLibrary:
			return m.browseKey(BLibrary, k)
		case pusQueue:
			return m.drawerKey(k) && k.code != "esc"
		}
		if listNav(k.code, &m.queue.selected, len(m.queue.items)) {
			return true
		}
		if k.code == "x" {
			m.stopDownloads()
			return true
		}
		return false
	case TabSettings:
		if listNav(k.code, &m.settingsSel, len(settingKeys)) {
			return true
		}
		if k.code == "enter" {
			m.activateSetting()
			return true
		}
		return false
	}
	return m.readingKey(k)
}

func filterable(v View) bool {
	switch v.Kind {
	case ViewReciters, ViewSurahs, ViewCollections, ViewSurah:
		return true
	}
	return false
}

// browseKey handles the keys shared by every browse pane.
func (m *Model) browseKey(id BrowseID, k keyEv) bool {
	b := m.b(id)
	switch k.code {
	case "up", "k":
		b.MoveSel(-1)
	case "down", "j":
		b.MoveSel(1)
	case "pgup":
		b.MoveSel(-10)
	case "pgdown":
		b.MoveSel(10)
	case "home":
		b.Selected = 0
		b.MoveSel(0)
	case "end":
		b.Selected = max(len(b.Rows)-1, 0)
		b.MoveSel(0)
	case "enter":
		m.activateBrowse(id, false)
	case "p":
		m.activateBrowse(id, true)
	case "P":
		m.playAll(id, false)
	case "x":
		m.playAll(id, true)
	case "a":
		m.addToQueue(id, false)
	case "A":
		m.addToQueue(id, true)
	case "f":
		m.toggleFavoriteIn(id)
	case "/":
		if filterable(b.View) {
			m.startFilter(id)
		} else {
			m.openPalette("")
		}
	case "esc":
		if b.Query == "" {
			return false
		}
		b.Query = ""
		m.rebuild(id)
	default:
		return false
	}
	return true
}

func (m *Model) homeKey(k keyEv) bool {
	cols := max(m.homeCols, 1)
	switch k.code {
	case "left", "h":
		m.b(BHome).MoveSel(-1)
	case "right", "l":
		m.b(BHome).MoveSel(1)
	case "up", "k":
		m.homeVertical(-1, cols)
	case "down", "j":
		m.homeVertical(1, cols)
	case "t":
		m.clickAction(ActReadSurah, 0)
	case "d":
		m.clickAction(ActListenSurah, 0)
	case "c":
		m.continueLast()
	case "/":
		m.openPalette("")
	default:
		return m.browseKey(BHome, k)
	}
	return true
}

// homeVertical moves up or down in the card grid: rows within a section,
// then into the neighbouring section.
func (m *Model) homeVertical(dir, cols int) {
	b := m.b(BHome)
	groups := homeGroups(b.Rows)
	sel := b.Selected
	gi := -1
	for i, g := range groups {
		if sel >= g[0] && sel < g[1] {
			gi = i
			break
		}
	}
	if gi < 0 {
		return
	}
	s, e := groups[gi][0], groups[gi][1]
	col := (sel - s) % cols
	target := sel
	if dir > 0 {
		switch {
		case sel+cols < e:
			target = sel + cols
		case (sel-s)/cols < (e-s-1)/cols:
			target = e - 1
		case gi+1 < len(groups):
			target = min(groups[gi+1][0]+col, groups[gi+1][1]-1)
		}
	} else {
		switch {
		case sel >= s+cols:
			target = sel - cols
		case gi > 0:
			ps, pe := groups[gi-1][0], groups[gi-1][1]
			lastRowStart := ps + ((pe-ps-1)/cols)*cols
			target = min(lastRowStart+col, pe-1)
		}
	}
	b.Selected = target
}

func (m *Model) mp3Key(k keyEv) bool {
	if m.curFocus() == FocusList {
		list := m.qariList()
		if listNav(k.code, &m.qari.selected, len(list)) {
			return true
		}
		var sel int64
		has := m.qari.selected < len(list)
		if has {
			sel = list[m.qari.selected].ID
		}
		switch k.code {
		case "/":
			m.input = &inputState{target: inputTarget{kind: InputQariSearch}, buffer: m.qari.query, prompt: t("search")}
		case "l":
			m.qari.completeOnly = !m.qari.completeOnly
			m.qari.selected = 0
		case " ", "m":
			if has {
				if m.qari.marked[sel] {
					delete(m.qari.marked, sel)
				} else {
					m.qari.marked[sel] = true
				}
			}
		case "enter":
			if has {
				m.surah.reciter = sel
				m.surah.moshafIdx = 0
				m.setFocus(FocusDetail)
			}
		case "d":
			var ids []int64
			for id := range m.qari.marked {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			if len(ids) == 0 && has {
				ids = append(ids, sel)
			}
			picks := make([]downloadPick, len(ids))
			for i, id := range ids {
				picks[i] = downloadPick{reciter: id}
			}
			m.downloadJobs(picks)
		case "esc":
			m.qari.marked = map[int64]bool{}
		default:
			return false
		}
		return true
	}
	if listNav(k.code, &m.surah.selected, 114) {
		return true
	}
	n := m.surah.selected + 1
	marked := func() []int {
		var v []int
		for s := range m.surah.marked {
			v = append(v, s)
		}
		slices.Sort(v)
		return v
	}
	switch k.code {
	case " ":
		if m.surah.marked[n] {
			delete(m.surah.marked, n)
		} else {
			m.surah.marked[n] = true
		}
	case "e":
		m.input = &inputState{target: inputTarget{kind: InputSurahSpec}, prompt: tr("Surah (mis. 1,36,67-114)", "Surah (e.g. 1,36,67-114)")}
	case "m":
		count := 1
		if r := m.surahReciter(); r != nil {
			count = max(len(r.Moshafs), 1)
		}
		m.surah.moshafIdx = (m.surah.moshafIdx + 1) % count
	case "enter", "p":
		var list []int
		if len(m.surah.marked) == 0 {
			for s := n; s <= 114; s++ {
				list = append(list, s)
			}
		} else {
			list = marked()
		}
		mo := m.surahMoshaf()
		list = slices.DeleteFunc(list, func(s int) bool { return mo == nil || !slices.Contains(mo.SurahList, s) })
		start := max(slices.Index(list, n), 0)
		m.playMP3(list, start)
	case "t":
		m.openReading(n, 0)
	case "d":
		if m.surah.reciter == 0 {
			m.flash(tr("Pilih qari MP3Quran dulu (Enter).", "Pick an MP3Quran reciter first (Enter)."))
			return true
		}
		list := []int{n}
		if len(m.surah.marked) > 0 {
			list = marked()
		}
		m.downloadJobs([]downloadPick{{reciter: m.surah.reciter, surahs: list}})
	case "esc", "backspace":
		if len(m.surah.marked) == 0 {
			m.setFocus(FocusList)
		} else {
			m.surah.marked = map[int]bool{}
		}
	default:
		return false
	}
	return true
}

func (m *Model) catalogKey(k keyEv) bool {
	if listNav(k.code, &m.catalogSel, len(m.catalogRows())) {
		return true
	}
	n := len(catalogTypes)
	switch k.code {
	case "}":
		m.catalogType = (m.catalogType + 1) % n
		m.catalogSel = 0
	case "{":
		m.catalogType = (m.catalogType + n - 1) % n
		m.catalogSel = 0
	case "enter":
		m.openCatalogRow()
	default:
		return false
	}
	return true
}

func (m *Model) openCatalogRow() {
	cat, i := m.cat, m.catalogSel
	switch catalogTypes[m.catalogType] {
	case "reciters":
		if i < len(cat.Reciters) {
			m.showReciter(cat.Reciters[i].ID)
		}
	case "collections":
		if i < len(cat.SurahCollections) {
			m.showCollection(cat.SurahCollections[i].Slug)
		}
	case "reciter-collections":
		if i < len(cat.ReciterCollections) {
			m.showGroup(cat.ReciterCollections[i].Slug)
		}
	case "stories":
		m.showKol(kolCerita)
	case "surahs":
		if i < len(cat.Surahs) {
			m.showSurah(cat.Surahs[i].ID)
		}
	}
}

func (m *Model) readingKey(k keyEv) bool {
	nAyat := len(m.verses[m.text.surah])
	switch k.code {
	case "esc", "backspace":
		m.closeNowPlaying()
	case "down", "j":
		m.scrollReading(1)
	case "up", "k":
		m.scrollReading(-1)
	case "pgdown":
		m.scrollReading(12)
	case "pgup":
		m.scrollReading(-12)
	case "home":
		m.text.follow = false
		m.text.cursor = -1
		m.text.scroll = 0
	case "]", "[":
		if nAyat == 0 {
			return true
		}
		cur := m.text.cursor
		if cur < 0 {
			cur = max(m.activeAyah(), 0)
		}
		next := max(cur-1, 0)
		if k.code == "]" {
			next = min(cur+1, nAyat-1)
		}
		m.gotoAyah(next)
	case "}", "{":
		s := m.text.surah
		n := s - 1
		if k.code == "}" {
			n = s + 1
			if s >= 114 {
				n = 1
			}
		} else if s <= 1 {
			n = 114
		}
		m.text.surah = n
		m.text.scroll = 0
		m.text.cursor = -1
		m.requestVerses(n)
	case "t":
		m.cycleDisplay()
	case "f":
		if m.tab != TabNowPlaying {
			return false
		}
		m.text.follow = !m.text.follow
		if m.text.follow {
			m.text.cursor = -1
			m.flash(tr("Ikuti ayat: aktif", "Follow ayah: on"))
		} else {
			m.flash(tr("Ikuti ayat: mati", "Follow ayah: off"))
		}
	default:
		return false
	}
	return true
}

// scrollReading scrolls the reader by hand, which turns follow off.
func (m *Model) scrollReading(delta int) {
	base := m.text.viewScroll
	m.text.follow = false
	m.text.cursor = -1
	m.text.scroll = max(base+delta, 0)
}

// cycleDisplay steps Arabic+ID → Arabic+ID+EN → Arabic only → ID only.
func (m *Model) cycleDisplay() {
	t := &m.text
	switch {
	case t.showArabic && t.showID && !t.showEN:
		t.showEN = true
	case t.showArabic && t.showID && t.showEN:
		t.showID, t.showEN = false, false
	case t.showArabic && !t.showID && !t.showEN:
		t.showArabic, t.showID = false, true
	default:
		t.showArabic, t.showID, t.showEN = true, true, false
	}
}

// gotoAyah picks an ayah; when the surah is playing it seeks to the
// estimated start.
func (m *Model) gotoAyah(idx int) {
	m.text.cursor = idx
	if !m.readingIsPlaying() {
		m.text.follow = false
		return
	}
	vs, ok := m.verses[m.text.surah]
	if m.status != nil && m.status.HasDur && ok {
		secs := ayahStartSecs(vs, m.text.surah, idx, m.status.Duration)
		if m.ctl != nil {
			m.ctl.Engine.SeekTo(secs)
		}
		m.text.follow = true
		m.markStatusStale()
	}
}

// mouseEv is a mouse event in cell coordinates.
type mouseEv struct {
	x, y   int
	action string // "down", "up", "drag", "move", "wheelup", "wheeldown"
	left   bool
	shift  bool
}

func (m *Model) onMouse(ev mouseEv) {
	if !m.mouse || ev.shift || (m.input != nil && m.input.target.kind == InputAmbientFile) {
		return
	}
	x, y := ev.x, ev.y
	switch ev.action {
	case "down", "drag", "move":
		m.hover = &[2]int{x, y}
	case "up":
		m.pressed = nil
	}
	switch {
	case ev.action == "down" && ev.left:
		m.pressed = &[2]int{x, y}
		m.mouseDown(x, y)
		m.syncDetails()
	case ev.action == "drag" && ev.left:
		if m.dragProg {
			m.seekAt(x)
		}
	case ev.action == "move" && m.dragProg:
		m.seekAt(x)
	case ev.action == "up":
		m.dragProg = false
	case (ev.action == "wheeldown" || ev.action == "wheelup") && m.overlay == OverlayAmbient:
		if ev.action == "wheeldown" {
			m.ambientKey("down")
		} else {
			m.ambientKey("up")
		}
	case ev.action == "wheeldown" || ev.action == "wheelup":
		m.mouseScroll(x, y, ev.action == "wheeldown")
		m.syncDetails()
	}
}

func (m *Model) seekAt(x int) {
	ratio, ok := m.hits.progressRatioAt(x)
	if !ok || m.ctl == nil {
		return
	}
	if st := m.ctl.Engine.Status(); st.HasDur {
		m.ctl.Engine.SeekTo(st.Duration * ratio)
		m.markStatusStale()
	}
}

func (m *Model) mouseDown(x, y int) {
	kind, ok := m.hits.at(x, y)
	if !ok {
		m.dragProg = false
		return
	}
	if kind.Type == HitProgress {
		m.dragProg = true
		m.seekAt(x)
		return
	}
	m.dragProg = false
	switch kind.Type {
	case HitBrand:
		m.overlay = OverlayNone
		m.setTab(TabHome)
	case HitSection:
		if kind.N < len(sections) {
			m.overlay = OverlayNone
			m.setTab(sections[kind.N])
		}
	case HitNowPlaying:
		m.playerCmd(CtrlOpen)
	case HitPalette:
		m.openPalette("")
	case HitLang:
		m.toggleLang()
	case HitSubTab:
		switch {
		case m.tab == TabKoleksi:
			m.showKol(kind.N)
		case m.tab == TabPustaka && kind.N < len(pusSubtabs):
			m.pusSub = kind.N
		}
	case HitFilter:
		if m.tab == TabKoleksi && m.kolSub == kolKatalog {
			if kind.N < len(catalogTypes) {
				m.catalogType = kind.N
				m.catalogSel = 0
			}
		} else {
			m.clickFilter(kind.N)
		}
	case HitRiwayat:
		m.setMoshaf(kind.N)
	case HitAction:
		m.clickAction(kind.Act, kind.N)
	case HitRow:
		m.clickRow(kind.List, kind.Row)
	case HitCtrl:
		m.playerCtrl(kind.Ctrl, kind.N)
	case HitVolume:
		if m.ctl != nil {
			m.ctl.Engine.SetVolume(kind.Level * 100 / max(kind.Max, 1))
			m.markStatusStale()
		}
	case HitQueueRemove:
		m.queueRemove(kind.N)
	case HitQueueUp:
		m.queueMove(kind.N, -1)
	case HitQueueDown:
		m.queueMove(kind.N, 1)
	case HitAbsorb:
		if m.overlay == OverlayThemePicker {
			m.pickerCancel()
		} else {
			m.overlay = OverlayNone
		}
	}
}

func (m *Model) detailForTab() (BrowseID, bool) {
	switch m.tab {
	case TabReciter:
		return BRecDetail, true
	case TabSurah:
		return BSurDetail, true
	case TabKoleksi:
		switch m.kolSub {
		case kolKoleksi:
			return BColDetail, true
		case kolGrup:
			return BGrpDetail, true
		case kolCerita:
			return BStories, true
		}
	case TabHome:
		return BHome, true
	case TabPustaka:
		return BLibrary, true
	}
	return 0, false
}

func (m *Model) clickAction(a Act, n int) {
	d, hasD := m.detailForTab()
	if m.tab == TabKoleksi && m.kolSub == kolMP3 && (a == ActPlayAllBtn || a == ActDownload) {
		// The MP3Quran surah pane buttons act on surahs, not the whole reciter.
		m.setFocus(FocusDetail)
		if a == ActPlayAllBtn {
			m.onKey(key("p"))
		} else {
			m.onKey(key("d"))
		}
		return
	}
	switch a {
	case ActPlayAllBtn:
		if hasD {
			m.playAll(d, false)
		}
	case ActShuffleBtn:
		if hasD {
			m.playAll(d, true)
		}
	case ActAddAll:
		if hasD {
			m.addToQueue(d, true)
		}
	case ActFavorite:
		if hasD {
			m.toggleFavoriteIn(d)
		}
	case ActListenSurah:
		m.showSurah(m.surSelected())
	case ActReadSurah:
		m.openReading(m.surSelected(), 0)
	case ActPlaySelectedQari:
		m.activateBrowse(BSurDetail, true)
	case ActQueueSelectedQari:
		m.addToQueue(BSurDetail, false)
	case ActBack:
		if m.tab.isReader() {
			m.closeNowPlaying()
		} else {
			m.setFocus(FocusList)
		}
	case ActContinue:
		m.continueLast()
	case ActDownload:
		m.onKey(key("d"))
	case ActFollow:
		m.readingKey(key("f"))
	case ActCloseOverlay:
		m.overlay = OverlayNone
	case ActToggleArabic:
		m.text.showArabic = !m.text.showArabic
	case ActToggleID:
		m.text.showID = !m.text.showID
	case ActToggleEN:
		m.text.showEN = !m.text.showEN
	case ActModeContinuous:
		m.setRepeatMode(player.Continuous)
	case ActModeRepeatOne:
		m.setRepeatMode(player.RepeatOne)
	case ActModeOff:
		m.setRepeatMode(player.PlayOnce)
	case ActClearQueue:
		m.queueClearUpcoming()
	case ActSeeAll:
		m.homeSeeAll(n)
	case ActSearch:
		if id, ok := m.activeBrowse(); ok && filterable(m.b(id).View) {
			m.startFilter(id)
			return
		}
		if m.tab == TabKoleksi && m.kolSub == kolMP3 {
			m.setFocus(FocusList)
			m.input = &inputState{target: inputTarget{kind: InputQariSearch}, buffer: m.qari.query, prompt: t("search")}
			return
		}
		m.openPalette("")
	}
}

// homeSeeAll is "See all ›" for the gi-th Home section.
func (m *Model) homeSeeAll(gi int) {
	var titles []string
	for _, r := range m.b(BHome).Rows {
		if r.Section {
			titles = append(titles, cellAt(r.Cells, 0))
		}
	}
	title := ""
	if gi >= 0 && gi < len(titles) {
		title = titles[gi]
	}
	has := func(k string) bool { return strings.Contains(title, t(k)) }
	switch {
	case has("top"):
		m.openView(View{Kind: ViewReciters})
	case has("groups"):
		m.showKol(kolGrup)
	case has("collections"):
		m.showKol(kolKoleksi)
	case has("stories"):
		m.showKol(kolCerita)
	default:
		m.setTab(TabPustaka)
		m.pusSub = pusLibrary
	}
}

func cellAt(cells []string, i int) string {
	if i < len(cells) {
		return cells[i]
	}
	return ""
}

func (m *Model) clickRow(list ListID, index int) {
	already := m.rowSelected(list, index)
	again := m.lastClick != nil && m.lastClick.list == list && m.lastClick.row == index &&
		time.Since(m.lastClick.at).Milliseconds() <= doubleClickMS
	m.selectRow(list, index)
	instant := list == ListSettings || list == ListPalette || list == ListReading
	if already || again || instant {
		m.activateRow(list, index)
		m.lastClick = nil
	} else {
		m.lastClick = &lastClick{list: list, row: index, at: time.Now()}
	}
}

func (m *Model) rowSelected(list ListID, index int) bool {
	if id, ok := browseFromList(list); ok {
		return m.b(id).Selected == index
	}
	switch list {
	case ListQari:
		return m.qari.selected == index
	case ListQariSurah:
		return m.surah.selected == index
	case ListPlayQueue, ListDrawer:
		return m.playSel == index
	case ListCatalog:
		return m.catalogSel == index
	case ListDownloads:
		return m.queue.selected == index
	case ListSettings:
		return m.settingsSel == index
	case ListPalette:
		return m.palette.selected == index
	case ListThemes:
		return m.themePick != nil && m.themePick.sel == index
	}
	return false
}

func (m *Model) selectRow(list ListID, index int) {
	if id, ok := browseFromList(list); ok {
		b := m.b(id)
		if index < len(b.Rows) && !b.Rows[index].Section {
			b.Selected = index
		}
		detail := id == BRecDetail || id == BSurDetail || id == BColDetail || id == BGrpDetail
		if m.tab == TabReciter || m.tab == TabSurah || m.tab == TabKoleksi {
			if detail {
				m.setFocus(FocusDetail)
			} else {
				m.setFocus(FocusList)
			}
		}
		return
	}
	switch {
	case list == ListQari && index < len(m.qariList()):
		m.qari.selected = index
		m.setFocus(FocusList)
	case list == ListQariSurah && index < 114:
		m.surah.selected = index
		m.setFocus(FocusDetail)
	case (list == ListPlayQueue || list == ListDrawer) && index < m.queueLen():
		m.playSel = index
	case list == ListCatalog && index < len(m.catalogRows()):
		m.catalogSel = index
	case list == ListDownloads && index < len(m.queue.items):
		m.queue.selected = index
	case list == ListSettings && index < len(settingKeys):
		m.settingsSel = index
	case list == ListPalette:
		m.palette.selected = index
	case list == ListThemes:
		m.pickerSelect(index)
	}
}

func (m *Model) activateRow(list ListID, index int) {
	if id, ok := browseFromList(list); ok {
		switch id {
		case BRecList, BSurList, BColList, BGrpList:
			m.syncDetails()
			m.setFocus(FocusDetail)
			if id == BSurList {
				m.requestVerses(m.surSelected())
			}
		default:
			m.activateBrowse(id, false)
		}
		return
	}
	switch list {
	case ListQari, ListQariSurah, ListCatalog:
		m.onKey(key("enter"))
	case ListPlayQueue, ListDrawer:
		m.playQueueIndex(index)
	case ListSettings:
		m.activateSetting()
	case ListPalette:
		m.runPalette(index)
	case ListThemes:
		m.pickerConfirm()
	case ListReading:
		m.gotoAyah(index)
	}
}

// mouseScroll scrolls the viewport of the list under the pointer (not the
// focused pane) by wheelRows rows; the selection does not change.
func (m *Model) mouseScroll(x, y int, down bool) {
	list, ok := m.hits.listAt(x, y)
	if !ok {
		return
	}
	step := wheelRows
	if !down {
		step = -wheelRows
	}
	switch list {
	case ListThemes:
		if down {
			m.pickerMove(1)
		} else {
			m.pickerMove(-1)
		}
	case ListReading:
		m.scrollReading(step)
	default:
		m.hits.scrollView(list, step)
	}
}

// listNav moves a list selection with the arrow, page and home/end keys.
func listNav(code string, sel *int, n int) bool {
	const page = 10
	switch code {
	case "up", "k":
		*sel = max(*sel-1, 0)
	case "down", "j":
		*sel = min(*sel+1, max(n-1, 0))
	case "pgup":
		*sel = max(*sel-page, 0)
	case "pgdown":
		*sel = min(*sel+page, max(n-1, 0))
	case "home":
		*sel = 0
	case "end":
		*sel = max(n-1, 0)
	default:
		return false
	}
	return true
}
