package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ohp1x/saleh-cli/internal/names"
	"github.com/ohp1x/saleh-cli/internal/player"
	"github.com/ohp1x/saleh-cli/internal/quran"
)

func (m *Model) onKey(k tea.KeyMsg) tea.Cmd {
	// Keys that arrive in one read (fast typing, key macros) come as one
	// multi-rune message; outside text input each rune is its own command.
	if k.Type == tea.KeyRunes && len(k.Runes) > 1 && !k.Paste && m.input == nil && m.overlay != OverlayPalette {
		for _, r := range k.Runes {
			m.onKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: k.Alt})
		}
		return nil
	}
	key := k.String()
	if key == "ctrl+c" || key == "ctrl+q" {
		m.quitting = true
		return nil
	}
	if m.input != nil {
		m.inputKey(k)
		return nil
	}
	switch m.overlay {
	case OverlayPalette:
		m.paletteKey(k)
		return nil
	case OverlayHelp:
		m.helpKey(key)
		return nil
	case OverlayTheme:
		m.themeKey(key)
		return nil
	case OverlayAmbient:
		m.ambientKey(key)
		return nil
	case OverlayDrawer:
		if m.drawerKey(key) {
			return nil
		}
	}
	if m.sectionKey(key) {
		return nil
	}
	if !m.globalKey(key) && key == "R" && m.catErr != "" {
		m.refreshCatalog()
	}
	return nil
}

func (m *Model) globalKey(key string) bool {
	switch key {
	case "Q":
		m.quitting = true
	case "ctrl+p":
		m.openPalette()
	case "?":
		m.overlay, m.helpScroll = OverlayHelp, 0
	case "1", "2", "3", "4", "5", "6":
		m.overlay = OverlayNone
		i, _ := strconv.Atoi(key)
		m.setSection(sections[i-1])
	case "f1", "f2", "f3", "f4", "f5", "f6":
		m.overlay = OverlayNone
		m.setSection(sections[int(key[1]-'1')])
	case "n":
		if m.sec == SecNowPlaying {
			m.closeReader()
		} else {
			m.setSection(SecNowPlaying)
		}
	case "q":
		if m.overlay == OverlayDrawer {
			m.overlay = OverlayNone
		} else {
			m.overlay = OverlayDrawer
			if m.ctl != nil {
				m.drawer.select_(m.ctl.Playlist.Index)
			}
		}
	case "L":
		m.toggleLang()
	case "ctrl+t":
		m.stepTheme(1)
	case " ":
		m.togglePause()
	case "left", "right", "shift+left", "shift+right", ",", ".":
		d := 10.0
		if strings.HasPrefix(key, "shift") {
			d = 30
		}
		if key == "left" || key == "shift+left" || key == "," {
			d = -d
		}
		m.seek(d)
	case "<":
		m.prevTrack()
	case ">":
		m.next()
	case "+", "=":
		m.adjustVolume(5)
	case "-", "_":
		m.adjustVolume(-5)
	case "M":
		m.toggleMute()
	case "B":
		m.overlay = OverlayAmbient
	case "V":
		m.cycleSpeed()
	case "T":
		m.cycleSleep()
	case "r":
		m.cycleRepeat()
	case "s":
		m.shuffleQueue()
	case "S":
		m.stop()
	case "esc":
		if m.overlay != OverlayNone {
			m.overlay = OverlayNone
		} else if m.sec.isReader() {
			m.closeReader()
		}
	default:
		return false
	}
	return true
}

// listMove applies navigation keys to a list of n rows.
func listMove(l *listState, key string, n, page int) bool {
	switch key {
	case "up", "k":
		l.select_(max(l.Sel-1, 0))
	case "down", "j":
		l.select_(min(l.Sel+1, max(n-1, 0)))
	case "pgup":
		l.select_(max(l.Sel-max(page, 1), 0))
	case "pgdown":
		l.select_(min(l.Sel+max(page, 1), max(n-1, 0)))
	case "home", "g":
		l.select_(0)
	case "end", "G":
		l.select_(max(n-1, 0))
	default:
		return false
	}
	return true
}

func (m *Model) page() int { return max(m.h-12, 3) }

// browseMove handles navigation keys in a browse list.
func (m *Model) browseMove(id BrowseID, key string) bool {
	b := m.b(id)
	switch key {
	case "up", "k":
		b.Move(-1)
	case "down", "j":
		b.Move(1)
	case "pgup":
		b.Move(-m.page())
	case "pgdown":
		b.Move(m.page())
	case "home":
		b.SelectFirst()
	case "end":
		b.Move(len(b.Rows))
	default:
		return false
	}
	m.syncDetails()
	return true
}

func (m *Model) startFilter(id BrowseID) {
	m.input = &inputState{target: inFilter, browse: id, buffer: m.b(id).Query, prompt: t("tui.filter")}
}

func (m *Model) sectionKey(key string) bool {
	switch m.sec {
	case SecHome:
		return m.homeKey(key)
	case SecReciter, SecSurah:
		return m.panesKey(key)
	case SecCollections:
		return m.collectionsKey(key)
	case SecLibrary:
		return m.libraryKey(key)
	case SecSettings:
		return m.settingsKey(key)
	case SecNowPlaying, SecReading:
		return m.readingKey(key)
	}
	return false
}

func (m *Model) homeKey(key string) bool {
	b := m.b(BHome)
	switch key {
	case "left", "h":
		b.Move(-1)
	case "right", "l":
		b.Move(1)
	case "up", "k":
		m.homeVertical(-1)
	case "down", "j":
		m.homeVertical(1)
	case "home":
		b.SelectFirst()
	case "enter":
		a := b.Current()
		m.runAction(BHome, a, a.Kind == ActPlayStory || a.Kind == ActPlayReciterSurah)
	case "p":
		m.activate(BHome, true)
	case "P":
		m.playAll(BHome, false)
	case "x":
		m.playAll(BHome, true)
	case "a":
		m.addToQueue(BHome, false)
	case "A":
		m.addToQueue(BHome, true)
	case "f":
		m.toggleFavorite(BHome)
	case "c":
		m.continueLast()
	case "t":
		m.openReading(m.surSelected())
	case "d":
		m.showSurah(m.surSelected())
	case "/":
		m.openPalette()
	default:
		return false
	}
	return true
}

func (m *Model) panesKey(key string) bool {
	list, detail := BRecList, BRecDetail
	if m.sec == SecSurah {
		list, detail = BSurList, BSurDetail
	}
	if m.curFocus() == FocusList {
		if m.browseMove(list, key) {
			return true
		}
		switch key {
		case "enter":
			m.setFocus(FocusDetail)
			if m.sec == SecSurah {
				m.requestVerses(m.surSelected())
			}
		case "tab", "shift+tab":
			m.setFocus(FocusDetail)
		case "/":
			m.startFilter(list)
		case "g", "o", "w":
			if m.sec != SecReciter {
				return false
			}
			m.clickFilter(map[string]int{"g": 1, "o": 2, "w": 3}[key])
		case "F":
			if m.sec != SecReciter {
				return false
			}
			m.clickFilter(0)
		case "t":
			if m.sec != SecSurah {
				return false
			}
			m.openReading(m.surSelected())
		case "p":
			m.activate(list, true)
		case "P":
			m.playAll(detail, false)
		case "x":
			m.playAll(detail, true)
		case "a":
			m.addToQueue(list, false)
		case "A":
			m.addToQueue(detail, true)
		case "f":
			m.toggleFavorite(list)
		case "esc":
			b := m.b(list)
			if b.Query != "" || b.Filters != (Filters{}) {
				b.Query, b.Filters = "", Filters{}
				m.rebuild(list)
				m.syncDetails()
				return true
			}
			return false
		default:
			return false
		}
		return true
	}
	if m.browseMove(detail, key) {
		return true
	}
	switch key {
	case "enter", "p":
		m.activate(detail, true)
	case "tab", "shift+tab", "esc", "backspace":
		m.setFocus(FocusList)
	case "P":
		m.playAll(detail, false)
	case "x":
		m.playAll(detail, true)
	case "a":
		m.addToQueue(detail, false)
	case "A":
		m.addToQueue(detail, true)
	case "f":
		m.toggleFavorite(detail)
	case "m":
		if m.sec != SecReciter {
			return false
		}
		m.cycleMoshaf()
	case "/":
		m.startFilter(detail)
	case "t":
		if m.sec == SecSurah {
			m.openReading(m.surSelected())
		} else if a := m.b(detail).Current(); a.Kind == ActPlayReciterSurah {
			m.openReading(a.N)
		}
	default:
		return false
	}
	return true
}

func (m *Model) subtab(cur *int, n int, key string) bool {
	switch key {
	case "]":
		*cur = (*cur + 1) % n
	case "[":
		*cur = (*cur + n - 1) % n
	default:
		return false
	}
	return true
}

func (m *Model) collectionsKey(key string) bool {
	if m.subtab(&m.colSub, colSubCount, key) {
		if m.colSub == ColMP3 {
			m.ensureMP3()
		}
		return true
	}
	switch m.colSub {
	case ColCollections, ColGroups:
		list, detail := BColList, BColDetail
		if m.colSub == ColGroups {
			list, detail = BGrpList, BGrpDetail
		}
		if m.curFocus() == FocusList {
			if m.browseMove(list, key) {
				return true
			}
			switch key {
			case "enter", "tab", "shift+tab":
				m.setFocus(FocusDetail)
			case "/":
				m.startFilter(list)
			case "p":
				m.activate(list, true)
			case "P":
				m.playAll(list, false)
			case "x":
				m.playAll(list, true)
			case "a":
				m.addToQueue(list, false)
			case "A":
				m.addToQueue(list, true)
			case "f":
				m.toggleFavorite(list)
			default:
				return false
			}
			return true
		}
		if m.browseMove(detail, key) {
			return true
		}
		switch key {
		case "enter":
			a := m.b(detail).Current()
			m.runAction(detail, a, a.Kind != ActOpenReciter)
		case "p":
			m.activate(detail, true)
		case "tab", "shift+tab", "esc", "backspace":
			m.setFocus(FocusList)
		case "P":
			m.playAll(detail, false)
		case "x":
			m.playAll(detail, true)
		case "a":
			m.addToQueue(detail, false)
		case "A":
			m.addToQueue(detail, true)
		case "f":
			m.toggleFavorite(detail)
		default:
			return false
		}
		return true
	case ColStories:
		if m.browseMove(BStories, key) {
			return true
		}
		switch key {
		case "enter", "p":
			m.activate(BStories, true)
		case "a":
			m.addToQueue(BStories, false)
		case "f":
			m.toggleFavorite(BStories)
		case "/":
			m.startFilter(BStories)
		default:
			return false
		}
		return true
	case ColMP3:
		return m.mp3Key(key)
	case ColCatalog:
		return m.catalogKey(key)
	}
	return false
}

func (m *Model) mp3Key(key string) bool {
	if m.curFocus() == FocusList {
		qs := m.qariList()
		if listMove(&m.qari.list, key, len(qs), m.page()) {
			return true
		}
		switch key {
		case "enter", "tab", "shift+tab":
			if len(qs) == 0 {
				if key == "enter" && m.mp3 == nil {
					m.loadMP3()
				}
				return true
			}
			if key == "enter" {
				m.pickQari(qs[min(m.qari.list.Sel, len(qs)-1)])
			} else if m.surahReciter() != nil {
				m.setFocus(FocusDetail)
			}
		case "/":
			m.input = &inputState{target: inQariSearch, buffer: m.qari.query, prompt: t("tui.search")}
		case " ":
			if len(qs) > 0 {
				id := qs[min(m.qari.list.Sel, len(qs)-1)].ID
				if m.qari.marked[id] {
					delete(m.qari.marked, id)
				} else {
					m.qari.marked[id] = true
				}
				m.qari.list.select_(min(m.qari.list.Sel+1, len(qs)-1))
			}
		case "l":
			m.qari.complete = !m.qari.complete
			m.qari.list = listState{}
		case "d":
			var picks []pick
			for id := range m.qari.marked {
				picks = append(picks, pick{reciter: id})
			}
			if len(picks) == 0 && len(qs) > 0 {
				picks = []pick{{reciter: qs[min(m.qari.list.Sel, len(qs)-1)].ID}}
			}
			m.startDownloads(picks)
		case "R":
			m.mp3 = nil
			m.loadMP3()
		case "esc":
			if m.qari.query != "" {
				m.qari.query = ""
				return true
			}
			return false
		default:
			return false
		}
		return true
	}
	mo := m.surahMoshaf()
	var list []int
	if mo != nil {
		list = mo.SurahList
	}
	if listMove(&m.sur.list, key, len(list), m.page()) {
		return true
	}
	selected := func() int {
		if len(list) == 0 {
			return 0
		}
		return list[min(m.sur.list.Sel, len(list)-1)]
	}
	markedList := func() []int {
		var out []int
		for _, s := range list {
			if m.sur.marked[s] {
				out = append(out, s)
			}
		}
		return out
	}
	switch key {
	case "enter":
		if len(list) > 0 {
			m.playMP3(list, min(m.sur.list.Sel, len(list)-1))
		}
	case "p":
		if mk := markedList(); len(mk) > 0 {
			m.playMP3(mk, 0)
		} else if len(list) > 0 {
			m.playMP3(list, min(m.sur.list.Sel, len(list)-1))
		}
	case "a":
		if len(list) > 0 {
			m.enqueue = EnqOne
			m.playMP3([]int{selected()}, 0)
			m.enqueue = EnqReplace
		}
	case "A":
		m.enqueue = EnqAll
		if mk := markedList(); len(mk) > 0 {
			m.playMP3(mk, 0)
		} else {
			m.playMP3(list, 0)
		}
		m.enqueue = EnqReplace
	case " ":
		if len(list) > 0 {
			s := selected()
			if m.sur.marked[s] {
				delete(m.sur.marked, s)
			} else {
				m.sur.marked[s] = true
			}
			m.sur.list.select_(min(m.sur.list.Sel+1, len(list)-1))
		}
	case "e":
		m.input = &inputState{target: inSurahSpec, prompt: t("tui.rangePrompt")}
	case "m":
		if r := m.surahReciter(); r != nil && len(r.Moshafs) > 1 {
			cur := m.surahMoshaf()
			idx := 0
			for i := range r.Moshafs {
				if &r.Moshafs[i] == cur {
					idx = i
				}
			}
			m.sur.moshafIx = (idx + 1) % len(r.Moshafs)
			m.sur.marked = map[int]bool{}
			m.sur.list = listState{}
			if mo := m.surahMoshaf(); mo != nil {
				m.flash(mo.Name)
			}
		}
	case "d":
		if r := m.surahReciter(); r != nil {
			mk := markedList()
			if len(mk) == 0 && len(list) > 0 {
				mk = []int{selected()}
			}
			m.startDownloads([]pick{{reciter: r.ID, surahs: mk}})
		}
	case "D":
		if r := m.surahReciter(); r != nil {
			m.startDownloads([]pick{{reciter: r.ID}})
		}
	case "t":
		if len(list) > 0 {
			m.openReading(selected())
		}
	case "tab", "shift+tab", "esc", "backspace":
		m.setFocus(FocusList)
	default:
		return false
	}
	return true
}

func (m *Model) catalogKey(key string) bool {
	items := m.catalogItems()
	if listMove(&m.catList, key, len(items), m.page()) {
		return true
	}
	switch key {
	case "}", "right":
		m.catType = (m.catType + 1) % len(CatalogTypes)
		m.catList = listState{}
	case "{", "left":
		m.catType = (m.catType + len(CatalogTypes) - 1) % len(CatalogTypes)
		m.catList = listState{}
	case "enter":
		if len(items) > 0 {
			a := items[min(m.catList.Sel, len(items)-1)].action
			m.runAction(BHome, a, a.Kind == ActPlayStory)
		}
	default:
		return false
	}
	return true
}

func (m *Model) libraryKey(key string) bool {
	if m.subtab(&m.libSub, libSubCount, key) {
		return true
	}
	switch m.libSub {
	case LibLibrary:
		if m.browseMove(BLibrary, key) {
			return true
		}
		switch key {
		case "enter":
			m.activate(BLibrary, false)
		case "p":
			m.activate(BLibrary, true)
		case "a":
			m.addToQueue(BLibrary, false)
		case "f":
			m.toggleFavorite(BLibrary)
		case "x":
			b := m.b(BLibrary)
			if i := b.List.Sel; i < len(b.Rows) && !b.Rows[i].Section {
				m.removeLibraryRow(i)
			}
		case "C":
			m.lib.ClearRecent()
			m.saveLibrary()
			m.refreshAll()
			m.flash(t("tui.historyCleared"))
		default:
			return false
		}
		return true
	case LibQueue:
		n := m.queueLen()
		if listMove(&m.playList, key, n, m.page()) {
			return true
		}
		switch key {
		case "enter", "p":
			if n > 0 {
				m.playIndex(m.playList.Sel)
			}
		case "x", "delete":
			m.queueRemove(m.playList.Sel)
		case "K":
			m.queueMove(m.playList.Sel, -1)
		case "J":
			m.queueMove(m.playList.Sel, 1)
		case "C":
			m.queueClear()
		default:
			return false
		}
		return true
	case LibDownloads:
		if listMove(&m.dl.list, key, len(m.dl.items), m.page()) {
			return true
		}
		if key == "x" {
			m.stopDownloads()
			return true
		}
	}
	return false
}

// removeLibraryRow deletes a favorite or history entry.
func (m *Model) removeLibraryRow(i int) {
	b := m.b(BLibrary)
	section := 0
	idx := -1
	for j := 0; j <= i; j++ {
		if b.Rows[j].Section {
			section++
			idx = -1
			continue
		}
		idx++
	}
	if section == 1 && idx < len(m.lib.Favorites) {
		f := m.lib.Favorites[idx]
		m.lib.Favorites = append(m.lib.Favorites[:idx], m.lib.Favorites[idx+1:]...)
		m.flash(t("tui.unfavorited", f.Title))
	} else if section == 2 && idx < len(m.lib.Recent) {
		m.lib.Recent = append(m.lib.Recent[:idx], m.lib.Recent[idx+1:]...)
		m.flash(t("tui.removed"))
	}
	m.saveLibrary()
	m.refreshAll()
}

func (m *Model) settingsKey(key string) bool {
	if listMove(&m.setList, key, len(SettingKeys), m.page()) {
		return true
	}
	switch key {
	case "enter", "right", "l", " ":
		m.activateSetting(1)
	case "left", "h":
		m.activateSetting(-1)
	default:
		return false
	}
	return true
}

func (m *Model) readingKey(key string) bool {
	n := len(m.verses[m.text.surah])
	switch key {
	case "esc", "backspace":
		m.closeReader()
	case "down", "j":
		m.scrollReading(1)
	case "up", "k":
		m.scrollReading(-1)
	case "pgdown":
		m.scrollReading(12)
	case "pgup":
		m.scrollReading(-12)
	case "home":
		m.text.follow, m.text.cursor, m.text.scroll = false, -1, 0
	case "[", "]":
		if n == 0 {
			return true
		}
		cur := m.text.cursor
		if cur < 0 {
			cur = max(m.activeAyah(), 0)
			if m.activeAyah() < 0 && key == "]" {
				cur = -1
			}
		}
		next := max(cur-1, 0)
		if key == "]" {
			next = min(cur+1, n-1)
		}
		m.gotoAyah(next)
	case "{", "}":
		s := m.text.surah
		if key == "}" {
			s = s%quran.Count + 1
		} else if s <= 1 {
			s = quran.Count
		} else {
			s--
		}
		m.text.surah, m.text.scroll, m.text.cursor = s, 0, -1
		m.requestVerses(s)
	case "t":
		m.cycleDisplay()
	case "f":
		if m.sec != SecNowPlaying {
			return false
		}
		m.text.follow = !m.text.follow
		if m.text.follow {
			m.text.cursor = -1
			m.flash(t("tui.followOn"))
		} else {
			m.flash(t("tui.followOff"))
		}
	case "p":
		if m.sec == SecReading {
			m.listenTo(m.text.surah)
			return true
		}
		return false
	default:
		return false
	}
	return true
}

// listenTo shows the reciters of a surah.
func (m *Model) listenTo(n int) { m.showSurah(n) }

func (m *Model) scrollReading(d int) {
	m.text.follow = false
	m.text.cursor = -1
	m.text.scroll = max(m.text.viewScroll+d, 0)
}

func (m *Model) drawerKey(key string) bool {
	n := m.queueLen()
	if listMove(&m.drawer, key, n, m.page()) {
		return true
	}
	switch key {
	case "enter":
		if n > 0 {
			m.playIndex(m.drawer.Sel)
		}
	case "x", "delete":
		m.queueRemove(m.drawer.Sel)
	case "K":
		m.queueMove(m.drawer.Sel, -1)
	case "J":
		m.queueMove(m.drawer.Sel, 1)
	case "C":
		m.queueClear()
	case "q", "esc":
		m.overlay = OverlayNone
	default:
		return false
	}
	return true
}

func (m *Model) helpKey(key string) {
	switch key {
	case "up", "k":
		m.helpScroll = max(m.helpScroll-1, 0)
	case "down", "j":
		m.helpScroll++
	case "pgup":
		m.helpScroll = max(m.helpScroll-10, 0)
	case "pgdown", " ":
		m.helpScroll += 10
	case "esc", "?", "q", "enter":
		m.overlay = OverlayNone
	case "Q":
		m.quitting = true
	}
}

// ambientChoices are the entries of the background sound menu.
func ambientChoices() []player.AmbientSource {
	out := []player.AmbientSource{{}}
	for _, p := range player.Presets {
		out = append(out, player.AmbientSource{Preset: p})
	}
	return out
}

func (m *Model) ambientKey(key string) {
	n := len(ambientChoices()) + 1
	switch key {
	case "up", "k":
		m.ambSel = (m.ambSel + n - 1) % n
	case "down", "j":
		m.ambSel = (m.ambSel + 1) % n
	case "left", "-", "[":
		m.adjustAmbientVolume(-5)
	case "right", "+", "=", "]":
		m.adjustAmbientVolume(5)
	case "enter", " ":
		m.chooseAmbient(m.ambSel)
	case "esc", "B", "q":
		m.overlay = OverlayNone
	}
}

func (m *Model) chooseAmbient(i int) {
	choices := ambientChoices()
	if i >= len(choices) {
		m.input = &inputState{target: inAmbientFile, prompt: t("tui.ambientFile")}
		return
	}
	m.setAmbient(choices[i])
	m.overlay = OverlayNone
}

func (m *Model) inputKey(k tea.KeyMsg) {
	in := m.input
	switch k.Type {
	case tea.KeyEsc:
		if in.target == inFilter {
			m.b(in.browse).Query = ""
			m.rebuild(in.browse)
			m.syncDetails()
		}
		if in.target == inQariSearch {
			m.qari.query = ""
		}
		m.input = nil
		return
	case tea.KeyEnter:
		m.input = nil
		m.commitInput(in)
		return
	case tea.KeyBackspace:
		if r := []rune(in.buffer); len(r) > 0 {
			in.buffer = string(r[:len(r)-1])
		}
	case tea.KeyCtrlU:
		in.buffer = ""
	case tea.KeyUp, tea.KeyDown:
		if in.target == inFilter {
			m.input = nil
			m.browseMove(in.browse, k.String())
			return
		}
		if in.target == inQariSearch {
			m.input = nil
			listMove(&m.qari.list, k.String(), len(m.qariList()), m.page())
			return
		}
	case tea.KeySpace:
		in.buffer += " "
	case tea.KeyRunes:
		in.buffer += string(k.Runes)
	}
	switch in.target {
	case inFilter:
		b := m.b(in.browse)
		b.Query = in.buffer
		b.Rebuild(m.ctx())
		b.SelectFirst()
		m.syncDetails()
	case inQariSearch:
		m.qari.query = in.buffer
		m.qari.list = listState{}
	}
}

func (m *Model) commitInput(in *inputState) {
	switch in.target {
	case inSurahSpec:
		surahs, err := names.ParseSurahSpec(in.buffer)
		if err != nil {
			m.flash(err.Error())
			return
		}
		m.sur.marked = map[int]bool{}
		for _, s := range surahs {
			m.sur.marked[s] = true
		}
		m.flash(t("tui.marked", len(surahs)))
	case inAmbientFile:
		src, err := player.LocalAmbient(strings.TrimSpace(in.buffer))
		if err != nil {
			m.flash(err.Error())
			return
		}
		m.setAmbient(src)
		m.overlay = OverlayNone
	case inSetting:
		m.commitSetting(in.setting, in.buffer)
	}
}
