package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const doubleClick = 400 * time.Millisecond

func (m *Model) hitAt(x, y int) (hit, bool) {
	for i := len(m.hits) - 1; i >= 0; i-- {
		if m.hits[i].r.Contains(x, y) {
			return m.hits[i], true
		}
	}
	return hit{}, false
}

// listByID returns the scroll state of a list.
func (m *Model) listByID(id int) *listState {
	if id >= 0 && id < int(browseCount) {
		return &m.b(BrowseID(id)).List
	}
	switch id {
	case listQari:
		return &m.qari.list
	case listMP3Surah:
		return &m.sur.list
	case listCatalog:
		return &m.catList
	case listQueue:
		return &m.playList
	case listDownloads:
		return &m.dl.list
	case listSettings:
		return &m.setList
	case listDrawer:
		return &m.drawer
	case listPalette:
		return &m.pal.list
	}
	return nil
}

func (m *Model) onMouse(e tea.MouseMsg) {
	me := tea.MouseEvent(e)
	switch {
	case me.Action == tea.MouseActionMotion:
		if m.dragging {
			m.seekToX(me.X)
		}
		return
	case me.Action == tea.MouseActionRelease:
		m.dragging = false
		return
	case me.Button == tea.MouseButtonWheelUp || me.Button == tea.MouseButtonWheelDown:
		d := 3
		if me.Button == tea.MouseButtonWheelUp {
			d = -3
		}
		m.wheel(me.X, me.Y, d)
		return
	case me.Action != tea.MouseActionPress || me.Button != tea.MouseButtonLeft:
		return
	}
	h, ok := m.hitAt(me.X, me.Y)
	if !ok {
		if m.overlay != OverlayNone && m.overlay != OverlayDrawer {
			m.overlay = OverlayNone
		}
		return
	}
	now := time.Now()
	double := m.lastClick.key == h.key && now.Sub(m.lastClick.at) < doubleClick
	m.lastClick.key, m.lastClick.at = h.key, now
	switch h.key.kind {
	case hSection:
		m.overlay = OverlayNone
		m.setSection(Section(h.key.idx))
	case hSubtab:
		if m.sec == SecCollections {
			m.colSub = h.key.idx
			if m.colSub == ColMP3 {
				m.ensureMP3()
			}
		} else if m.sec == SecLibrary {
			m.libSub = h.key.idx
		}
	case hClose:
		if m.overlay == OverlayTheme {
			m.themeKey("esc")
		}
		m.overlay = OverlayNone
	case hProgress:
		m.dragging = true
		m.progressRect = h.r
		m.seekToX(me.X)
	case hAction:
		m.button(h.key.idx)
	case hRow:
		m.clickRow(h.key.list, h.key.idx, double)
	}
}

func (m *Model) seekToX(x int) {
	r := m.progressRect
	if r.W <= 0 || m.ctl == nil || !m.status.HasDur {
		return
	}
	ratio := float64(min(max(x-r.X, 0), r.W)) / float64(r.W)
	m.ctl.Engine.SeekTo(ratio * m.status.Duration)
	m.status = m.ctl.Engine.Status()
}

func (m *Model) wheel(x, y, d int) {
	h, ok := m.hitAt(x, y)
	if !ok || h.key.kind != hRow {
		return
	}
	switch h.key.list {
	case listReading:
		m.scrollReading(d)
	case listHelp:
		m.helpScroll = max(m.helpScroll+d, 0)
	case listTheme:
		if d > 0 {
			m.themeKey("down")
		} else {
			m.themeKey("up")
		}
	default:
		if l := m.listByID(h.key.list); l != nil {
			l.scroll(d)
		}
	}
}

// focusFor moves keyboard focus to the pane that owns a list.
func (m *Model) focusFor(list int) {
	switch BrowseID(list) {
	case BRecList, BSurList, BColList, BGrpList:
		m.setFocus(FocusList)
	case BRecDetail, BSurDetail, BColDetail, BGrpDetail:
		m.setFocus(FocusDetail)
	}
	switch list {
	case listQari:
		m.setFocus(FocusList)
	case listMP3Surah:
		m.setFocus(FocusDetail)
	}
}

func (m *Model) clickRow(list, idx int, double bool) {
	if list < int(browseCount) {
		id := BrowseID(list)
		b := m.b(id)
		if idx >= len(b.Rows) || b.Rows[idx].Section {
			return
		}
		again := b.List.Sel == idx && m.focusOwns(list)
		m.focusFor(list)
		b.List.select_(idx)
		m.syncDetails()
		if double || again {
			switch id {
			case BRecList, BSurList, BColList, BGrpList:
				m.setFocus(FocusDetail)
			case BHome, BLibrary:
				a := b.Current()
				m.runAction(id, a, a.Kind == ActPlayStory || a.Kind == ActPlayReciterSurah)
			default:
				m.activate(id, true)
			}
		}
		return
	}
	switch list {
	case listPalette:
		m.pal.list.select_(idx)
		m.paletteKeyEnter()
	case listTheme:
		if m.pick != nil {
			m.pick.list.select_(idx)
			m.themeKey("")
			if double {
				m.themeKey("enter")
			}
		}
	case listAmbient:
		m.ambSel = idx
		m.chooseAmbient(idx)
	case listCatTypes:
		m.catType, m.catList = idx, listState{}
	case listSettings:
		again := m.setList.Sel == idx
		m.setList.select_(idx)
		if again || double {
			m.activateSetting(1)
		}
	default:
		l := m.listByID(list)
		if l == nil {
			return
		}
		again := l.Sel == idx
		m.focusFor(list)
		l.select_(idx)
		if !again && !double {
			return
		}
		switch list {
		case listQari:
			m.mp3Key("enter")
		case listMP3Surah:
			m.mp3Key("enter")
		case listCatalog:
			m.catalogKey("enter")
		case listQueue, listDrawer:
			m.playIndex(idx)
		}
	}
}

func (m *Model) focusOwns(list int) bool {
	switch BrowseID(list) {
	case BRecList, BSurList, BColList, BGrpList:
		return m.curFocus() == FocusList
	case BRecDetail, BSurDetail, BColDetail, BGrpDetail:
		return m.curFocus() == FocusDetail
	}
	return true
}

func (m *Model) paletteKeyEnter() {
	items := m.paletteItems()
	if i := m.pal.list.Sel; i < len(items) && items[i].run != nil {
		m.overlay = OverlayNone
		items[i].run(m)
	}
}

// button runs a clickable control.
func (m *Model) button(id int) {
	detail, hasDetail := m.detailBrowse()
	switch id {
	case btnPlay:
		m.togglePause()
	case btnPrev:
		m.prevTrack()
	case btnNext:
		m.next()
	case btnStop:
		m.stop()
	case btnRepeat:
		m.cycleRepeat()
	case btnShuffle:
		m.shuffleQueue()
	case btnMute:
		m.toggleMute()
	case btnAmbient:
		m.overlay = OverlayAmbient
	case btnSpeed:
		m.cycleSpeed()
	case btnSleep:
		m.cycleSleep()
	case btnNowPlaying:
		m.setSection(SecNowPlaying)
	case btnDrawer:
		m.overlay = OverlayDrawer
	case btnRead:
		m.openReading(m.surSelected())
	case btnListen:
		m.showSurah(m.surSelected())
	case btnFilterAll, btnFilterGroup, btnFilterCountry, btnFilterRiwayah:
		m.clickFilter(id - btnFilterAll)
	case btnHelp:
		m.overlay = OverlayHelp
	case btnPalette:
		m.openPalette()
	case btnMoshaf:
		if m.sec == SecCollections && m.colSub == ColMP3 {
			m.mp3Key("m")
		} else {
			m.cycleMoshaf()
		}
	case btnDownload:
		m.setFocus(FocusDetail)
		m.mp3Key("D")
	case btnPlayAll, btnShufflePlay, btnAddAll, btnFavorite:
		if m.sec == SecCollections && m.colSub == ColMP3 {
			m.setFocus(FocusDetail)
			switch id {
			case btnPlayAll:
				m.mp3Key("p")
			case btnAddAll:
				m.mp3Key("A")
			}
			return
		}
		if !hasDetail {
			return
		}
		switch id {
		case btnPlayAll:
			m.playAll(detail, false)
		case btnShufflePlay:
			m.playAll(detail, true)
		case btnAddAll:
			m.addToQueue(detail, true)
		case btnFavorite:
			m.toggleFavorite(detail)
		}
	}
}

// detailBrowse is the detail pane of the current section.
func (m *Model) detailBrowse() (BrowseID, bool) {
	switch m.sec {
	case SecReciter:
		return BRecDetail, true
	case SecSurah:
		return BSurDetail, true
	case SecCollections:
		switch m.colSub {
		case ColCollections:
			return BColDetail, true
		case ColGroups:
			return BGrpDetail, true
		}
	}
	return 0, false
}
