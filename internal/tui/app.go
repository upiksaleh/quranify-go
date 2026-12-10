package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/upiksaleh/quranify-go/internal/media"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/download"
	"github.com/upiksaleh/quranify-go/internal/library"
	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/rtl"
	"github.com/upiksaleh/quranify-go/internal/text"
	"github.com/upiksaleh/quranify-go/internal/theme"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// Tab is a main section or the full-screen reader.
type Tab int

// Tabs.
const (
	TabHome Tab = iota
	TabReciter
	TabSurah
	TabKoleksi
	TabPustaka
	TabSettings
	TabNowPlaying
	TabReading
)

// sections are the tabs of the top bar and bottom navigation (1–6, F1–F6).
var sections = []Tab{TabHome, TabReciter, TabSurah, TabKoleksi, TabPustaka, TabSettings}

func (t Tab) label() string {
	switch t {
	case TabHome:
		return tr("Beranda", "Home")
	case TabReciter:
		return "Reciter"
	case TabSurah:
		return "Surah"
	case TabKoleksi:
		return tr("Koleksi", "Collections")
	case TabPustaka:
		return tr("Pustaka", "Library")
	case TabSettings:
		return tr("Setelan", "Settings")
	case TabReading:
		return tr("Baca", "Read")
	}
	return tr("Sedang diputar", "Now playing")
}

func (t Tab) short() string {
	switch t {
	case TabHome:
		return tr("Bnd", "Home")
	case TabReciter:
		return "Rec"
	case TabSurah:
		return "Sur"
	case TabKoleksi:
		return tr("Kol", "Col")
	case TabPustaka:
		return tr("Pus", "Lib")
	case TabSettings:
		return "Set"
	case TabNowPlaying:
		return "♪"
	}
	return t.label()
}

func (t Tab) isReader() bool { return t == TabReading || t == TabNowPlaying }

func (t Tab) index() int {
	for i, s := range sections {
		if s == t {
			return i
		}
	}
	return 6
}

// Focus is the pane of a list–detail section.
type Focus int

// Panes.
const (
	FocusList Focus = iota
	FocusDetail
)

// Overlay is a layer above the sections.
type Overlay int

// Overlays.
const (
	OverlayNone Overlay = iota
	OverlayDrawer
	OverlayPalette
	OverlayHelp
	OverlayThemePicker
	OverlayAmbient
)

// Sub-tabs of Collections.
var kolSubtabs = []string{"koleksi", "grup", "cerita", "mp3quran", "katalog"}

const (
	kolKoleksi = iota
	kolGrup
	kolCerita
	kolMP3
	kolKatalog
)

// Sub-tabs of Library.
var pusSubtabs = []string{"pustaka", "antrean", "unduhan"}

const (
	pusLibrary = iota
	pusQueue
	pusDownloads
)

// BrowseID names a browse pane.
type BrowseID int

// Browse panes.
const (
	BHome BrowseID = iota
	BRecList
	BRecDetail
	BSurList
	BSurDetail
	BColList
	BColDetail
	BGrpList
	BGrpDetail
	BStories
	BLibrary
	browseCount
)

func (id BrowseID) initialView() View {
	switch id {
	case BRecList:
		return View{Kind: ViewReciters}
	case BRecDetail:
		return View{Kind: ViewReciter, ID: 92}
	case BSurList:
		return View{Kind: ViewSurahs}
	case BSurDetail:
		return View{Kind: ViewSurah, ID: 1}
	case BColList:
		return View{Kind: ViewCollections}
	case BColDetail:
		return View{Kind: ViewCollection}
	case BGrpList:
		return View{Kind: ViewGroups}
	case BGrpDetail:
		return View{Kind: ViewGroup}
	case BStories:
		return View{Kind: ViewStories}
	case BLibrary:
		return View{Kind: ViewFavorites}
	}
	return View{Kind: ViewHome}
}

type recSelKind int

const (
	selAll recSelKind = iota
	selFromSurah
	selTrack
	selSingleSurah
)

type reciterSelection struct {
	kind recSelKind
	n    int
}

// Enqueue says how resolved tracks join the queue.
type Enqueue int

// Enqueue modes.
const (
	// EnqReplace replaces the queue and plays.
	EnqReplace Enqueue = iota
	// EnqPlayNow plays the pick while keeping the prepared queue.
	EnqPlayNow
	// EnqOne appends the picked track.
	EnqOne
	// EnqAll appends every track.
	EnqAll
)

type recentEntry struct {
	kind  string
	id    any
	title string
	surah int
}

type (
	mp3Msg struct {
		cat *mp3quran.Catalog
		err error
	}
	versesMsg struct {
		surah   int
		verses  []text.Verse
		basmala string
		err     error
	}
	resolvedMsg struct {
		res     quranify.Resolution
		start   int
		shuffle bool
		recent  *recentEntry
		enqueue Enqueue
	}
	dlEventMsg download.Event
	dlDoneMsg  download.Counts
	tickMsg    time.Time
)

// QueueItem is a download in Library › Downloads.
type QueueItem struct {
	Name     string
	Status   string
	Bytes    int64
	Expected int64
}

type dlQueue struct {
	items    []QueueItem
	running  bool
	cancel   context.CancelFunc
	counts   *download.Counts
	selected int
}

type qariState struct {
	query        string
	completeOnly bool
	marked       map[int64]bool
	selected     int
}

type surahState struct {
	reciter   int64
	moshafIdx int
	marked    map[int]bool
	selected  int
}

// textState is the reading pane.
type textState struct {
	surah      int
	scroll     int
	loading    bool
	err        string
	follow     bool
	showArabic bool
	showID     bool
	showEN     bool
	cursor     int // -1 when no ayah is picked by hand
	viewScroll int
}

// InputKind is what a text prompt edits.
type InputKind int

// Prompt targets.
const (
	InputFilter InputKind = iota
	InputQariSearch
	InputSurahSpec
	InputAmbientFile
	InputSetting
)

type inputTarget struct {
	kind    InputKind
	browse  BrowseID
	setting int
}

type inputState struct {
	target inputTarget
	buffer string
	prompt string
}

type paletteState struct {
	query    string
	selected int
}

var settingKeys = []string{"ui_lang", "theme", "theme_auto", "mouse", "media_controls", "rtl_mode",
	"arabic_script", "show_harakat", "ayah_marker", "lang", "out_dir", "workers", "min_free_gb"}

var catalogTypes = []string{"reciters", "collections", "reciter-collections", "stories", "surahs", "languages"}

// Options configure the interface.
type Options struct {
	Settings      config.Settings
	Overrides     rtl.Overrides
	RTL           rtl.Options
	Catalog       *quranify.Catalog
	Themes        *theme.Catalog
	ThemeSource   theme.Source
	Backend       string
	AO            string
	Mouse         bool
	MediaControls bool
	// Notices are shown once at start, such as theme file warnings.
	Notices []string
	// SettingsPath and LibraryPath default to the config directory.
	SettingsPath string
	LibraryPath  string
}

// Model is the interface state.
type Model struct {
	opt Options

	tab         Tab
	prevTab     Tab
	focus       [6]Focus
	kolSub      int
	pusSub      int
	overlay     Overlay
	palette     paletteState
	helpScroll  int
	ambientSel  int
	settings    config.Settings
	rtl         rtl.Options
	cat         *quranify.Catalog
	browses     [browseCount]*Browse
	library     *library.Library
	mp3         *mp3quran.Catalog
	mp3Status   string
	mp3Loading  bool
	qari        qariState
	surah       surahState
	text        textState
	catalogType int
	catalogSel  int
	queue       dlQueue
	settingsSel int
	input       *inputState
	message     string
	messageAt   time.Time
	ctl         *player.Controller
	status      *player.Status
	playSel     int
	verses      map[int][]text.Verse
	basmala     map[int]string
	quit        bool
	hits        *Hits
	mouse       bool
	mediaWant   bool
	bridge      *media.Bridge
	bridgeOn    bool
	mediaStatus media.Status
	kbMedia     bool
	themes      *theme.Catalog
	themeID     string
	themePick   *themePick
	homeCols    int
	width       int
	height      int
	lastStatus  time.Time
	lastClick   *lastClick
	dragProg    bool
	enqueue     Enqueue
	lastMsgSeen string
	hover       *[2]int
	pressed     *[2]int
	sleepUntil  time.Time

	send func(tea.Msg)
}

type lastClick struct {
	list ListID
	row  int
	at   time.Time
}

// New builds the model.
func New(o Options) *Model {
	if o.SettingsPath == "" {
		o.SettingsPath = config.SettingsPath()
	}
	if o.LibraryPath == "" {
		o.LibraryPath = library.Path()
	}
	if o.Themes == nil {
		o.Themes = theme.BuiltinCatalog()
	}
	if o.Catalog == nil {
		o.Catalog = &quranify.Catalog{}
	}
	m := &Model{
		opt:        o,
		settings:   o.Settings,
		rtl:        o.RTL,
		cat:        o.Catalog,
		library:    library.LoadFrom(o.LibraryPath),
		verses:     map[int][]text.Verse{},
		basmala:    map[int]string{},
		hits:       newHits(),
		mouse:      o.Mouse,
		themes:     o.Themes,
		themeID:    theme.Current().ID,
		homeCols:   4,
		width:      140,
		height:     42,
		lastStatus: time.Now().Add(-5 * time.Second),
		messageAt:  time.Now(),
		send:       func(tea.Msg) {},
	}
	m.mediaWant = o.MediaControls
	m.bridge = media.NewOff()
	m.qari.marked = map[int64]bool{}
	m.surah.marked = map[int]bool{}
	m.text = textState{surah: 1, follow: true, showArabic: true, showID: true, cursor: -1}
	setUILang(o.Settings.UILang)
	for i := range m.browses {
		m.browses[i] = &Browse{}
	}
	for id := BrowseID(0); id < browseCount; id++ {
		m.openIn(id, id.initialView(), false)
	}
	m.syncDetails()
	if len(o.Notices) > 0 {
		if more := len(o.Notices) - 1; more > 0 {
			m.flash(fmt.Sprintf("%s (+%d %s · quranify themes)", o.Notices[0], more, tr("peringatan", "warnings")))
		} else {
			m.flash(o.Notices[0])
		}
	}
	return m
}

func (m *Model) ctx() Ctx { return Ctx{Cat: m.cat, Lib: m.library, RTL: m.rtl} }

func (m *Model) b(id BrowseID) *Browse { return m.browses[id] }

func (m *Model) openIn(id BrowseID, v View, push bool) { m.browses[id].Open(v, m.ctx(), push) }

func (m *Model) rebuild(id BrowseID) {
	b := m.browses[id]
	sel := b.Selected
	b.Rebuild(m.ctx())
	b.Selected = min(sel, max(len(b.Rows)-1, 0))
	if b.Selected < len(b.Rows) && b.Rows[b.Selected].Section {
		b.MoveSel(1)
	}
}

func (m *Model) refreshAll() {
	for id := BrowseID(0); id < browseCount; id++ {
		m.rebuild(id)
	}
}

// openView shows a Quranify view in its section.
func (m *Model) openView(v View) {
	switch v.Kind {
	case ViewHome:
		m.setTab(TabHome)
	case ViewReciters:
		m.setTab(TabReciter)
		m.focus[1] = FocusList
	case ViewReciter:
		m.showReciter(v.ID)
	case ViewSurahs:
		m.setTab(TabSurah)
		m.focus[2] = FocusList
	case ViewSurah:
		m.showSurah(int(v.ID))
	case ViewCollections:
		m.showKol(kolKoleksi)
	case ViewCollection:
		m.showCollection(v.Slug)
	case ViewGroups:
		m.showKol(kolGrup)
	case ViewGroup:
		m.showGroup(v.Slug)
	case ViewStories:
		m.showKol(kolCerita)
	case ViewFavorites:
		m.setTab(TabPustaka)
		m.pusSub = pusLibrary
	}
}

func (m *Model) flash(msg string) {
	m.message = msg
	m.messageAt = time.Now()
}

// toast is the transient message while it is fresh (8 seconds).
func (m *Model) toast() string {
	if m.message != "" && time.Since(m.messageAt) < 8*time.Second {
		return m.message
	}
	return ""
}

func (m *Model) setTab(tab Tab) {
	if tab.isReader() {
		if !m.tab.isReader() {
			m.prevTab = m.tab
		}
		m.tab = tab
		m.text.follow = tab == TabNowPlaying
		if tab == TabNowPlaying {
			if t, ok := m.currentTrack(); ok && t.Surah >= 1 && t.Surah <= 114 && t.Surah != m.text.surah {
				m.text.surah = t.Surah
				m.text.scroll = 0
				m.text.cursor = -1
			}
		}
		m.requestVerses(m.text.surah)
		return
	}
	m.tab = tab
	if tab == TabKoleksi && m.kolSub == kolMP3 {
		m.ensureMP3()
	}
	if tab == TabSurah {
		m.requestVerses(m.surSelected())
	}
}

func (m *Model) closeNowPlaying() {
	if m.tab.isReader() {
		m.tab = m.prevTab
	}
}

func (m *Model) curFocus() Focus {
	if i := m.tab.index(); i < 6 {
		return m.focus[i]
	}
	return FocusList
}

func (m *Model) setFocus(f Focus) {
	if i := m.tab.index(); i < 6 {
		m.focus[i] = f
	}
}

func (m *Model) showKol(sub int) {
	m.setTab(TabKoleksi)
	m.kolSub = min(sub, len(kolSubtabs)-1)
	if m.kolSub == kolMP3 {
		m.ensureMP3()
	}
}

// activeBrowse is the pane receiving list keys.
func (m *Model) activeBrowse() (BrowseID, bool) {
	detail := m.curFocus() == FocusDetail
	pick := func(l, d BrowseID) (BrowseID, bool) {
		if detail {
			return d, true
		}
		return l, true
	}
	switch m.tab {
	case TabHome:
		return BHome, true
	case TabReciter:
		return pick(BRecList, BRecDetail)
	case TabSurah:
		return pick(BSurList, BSurDetail)
	case TabKoleksi:
		switch m.kolSub {
		case kolKoleksi:
			return pick(BColList, BColDetail)
		case kolGrup:
			return pick(BGrpList, BGrpDetail)
		case kolCerita:
			return BStories, true
		}
	case TabPustaka:
		if m.pusSub == pusLibrary {
			return BLibrary, true
		}
	}
	return 0, false
}

func (m *Model) recSelected() (int64, bool) {
	v := m.b(BRecDetail).View
	return v.ID, v.Kind == ViewReciter
}

func (m *Model) surSelected() int {
	if v := m.b(BSurDetail).View; v.Kind == ViewSurah {
		return int(v.ID)
	}
	return 1
}

// syncDetails makes each detail pane follow its list selection.
func (m *Model) syncDetails() {
	pairs := [][2]BrowseID{{BRecList, BRecDetail}, {BSurList, BSurDetail}, {BColList, BColDetail}, {BGrpList, BGrpDetail}}
	for _, p := range pairs {
		a := m.b(p[0]).CurrentAction()
		var want View
		switch a.Kind {
		case ActOpenReciter:
			want = View{Kind: ViewReciter, ID: a.ID}
		case ActOpenSurah:
			want = View{Kind: ViewSurah, ID: a.ID}
		case ActOpenCollection:
			want = View{Kind: ViewCollection, Slug: a.Slug}
		case ActOpenGroup:
			want = View{Kind: ViewGroup, Slug: a.Slug}
		default:
			continue
		}
		if m.b(p[1]).View != want {
			m.openIn(p[1], want, false)
			if want.Kind == ViewSurah && m.tab == TabSurah {
				m.requestVerses(int(want.ID))
			}
		}
	}
}

func (m *Model) selectInList(list BrowseID, a RowAction) {
	find := func() int {
		for i, r := range m.b(list).Rows {
			if r.Action == a {
				return i
			}
		}
		return -1
	}
	if find() < 0 {
		b := m.b(list)
		b.Query = ""
		b.Filters = Filters{}
		m.rebuild(list)
	}
	if i := find(); i >= 0 {
		m.b(list).Selected = i
	}
}

func (m *Model) showReciter(id int64) {
	m.setTab(TabReciter)
	m.selectInList(BRecList, RowAction{Kind: ActOpenReciter, ID: id})
	if cur, ok := m.recSelected(); !ok || cur != id {
		m.openIn(BRecDetail, View{Kind: ViewReciter, ID: id}, false)
	}
	m.focus[1] = FocusDetail
}

func (m *Model) showSurah(n int) {
	m.setTab(TabSurah)
	m.selectInList(BSurList, RowAction{Kind: ActOpenSurah, ID: int64(n)})
	if m.surSelected() != n {
		m.openIn(BSurDetail, View{Kind: ViewSurah, ID: int64(n)}, false)
	}
	m.focus[2] = FocusDetail
	m.requestVerses(n)
}

func (m *Model) showCollection(slug string) {
	m.showKol(kolKoleksi)
	m.selectInList(BColList, RowAction{Kind: ActOpenCollection, Slug: slug})
	m.openIn(BColDetail, View{Kind: ViewCollection, Slug: slug}, false)
	m.focus[3] = FocusDetail
}

func (m *Model) showGroup(slug string) {
	m.showKol(kolGrup)
	m.selectInList(BGrpList, RowAction{Kind: ActOpenGroup, Slug: slug})
	m.openIn(BGrpDetail, View{Kind: ViewGroup, Slug: slug}, false)
	m.focus[3] = FocusDetail
}

// runAction runs a row action from pane from.
func (m *Model) runAction(from BrowseID, a RowAction, play bool) {
	switch a.Kind {
	case ActGoto:
		m.openView(a.View)
	case ActOpenReciter:
		if play {
			m.playReciter(a.ID, reciterSelection{kind: selAll}, false, m.moshafFor(a.ID))
		} else {
			m.showReciter(a.ID)
		}
	case ActOpenSurah:
		n := int(a.ID)
		if !play {
			m.showSurah(n)
			return
		}
		for i := range m.cat.Reciters {
			if r := &m.cat.Reciters[i]; r.Playable() && r.HasSurah(n) {
				m.playSurahAllReciters(n, r.ID)
				return
			}
		}
	case ActOpenCollection:
		if play {
			m.playCollection(a.Slug, 0, false)
		} else {
			m.showCollection(a.Slug)
		}
	case ActOpenGroup:
		m.showGroup(a.Slug)
	case ActPlayReciterSurah:
		sel := reciterSelection{selFromSurah, a.N}
		if from == BSurDetail {
			sel.kind = selSingleSurah
		}
		prev := m.enqueue
		if from == BSurDetail && prev == EnqReplace {
			m.enqueue = EnqPlayNow
		}
		m.playReciter(a.ID, sel, false, m.moshafFor(a.ID))
		m.enqueue = prev
	case ActPlayReciterTrack:
		m.playReciter(a.ID, reciterSelection{selTrack, a.N}, false, m.moshafFor(a.ID))
	case ActPlayCollection:
		m.playCollection(a.Slug, a.N, false)
	case ActPlayStory:
		m.playStory(a.ID)
	}
}

// activateBrowse is Enter or a click (play false) or p (play true).
func (m *Model) activateBrowse(id BrowseID, play bool) {
	m.runAction(id, m.b(id).CurrentAction(), play)
}

// playAll is P (play all) or x/s (shuffle) in a browse pane.
func (m *Model) playAll(id BrowseID, shuffled bool) {
	v := m.b(id).View
	switch {
	case v.Kind == ViewReciter:
		m.playReciter(v.ID, reciterSelection{kind: selAll}, shuffled, m.moshafFor(v.ID))
	case v.Kind == ViewCollection && v.Slug != "":
		m.playCollection(v.Slug, 0, shuffled)
	case v.Kind == ViewSurah:
		for _, r := range m.b(id).Rows {
			if r.Section {
				continue
			}
			if r.Action.Kind == ActPlayReciterSurah {
				m.playSurahAllReciters(int(v.ID), r.Action.ID)
				if shuffled {
					m.shuffleQueue()
				}
			}
			break
		}
	default:
		a := m.b(id).CurrentAction()
		switch a.Kind {
		case ActOpenReciter:
			m.playReciter(a.ID, reciterSelection{kind: selAll}, shuffled, m.moshafFor(a.ID))
		case ActOpenCollection:
			m.playCollection(a.Slug, 0, shuffled)
		default:
			m.runAction(id, a, true)
		}
	}
}

// addToQueue is a (the row) or A (everything).
func (m *Model) addToQueue(id BrowseID, all bool) {
	if all {
		m.enqueue = EnqAll
		m.playAll(id, false)
	} else {
		m.enqueue = EnqOne
		a := m.b(id).CurrentAction()
		switch a.Kind {
		case ActOpenReciter, ActOpenCollection, ActOpenSurah:
			m.enqueue = EnqAll
		}
		m.runAction(id, a, true)
	}
	m.enqueue = EnqReplace
}

func (m *Model) saveLibrary() { _ = m.library.SaveTo(m.opt.LibraryPath) }

func (m *Model) toggleFavoriteIn(id BrowseID) {
	ft, ok := m.b(id).FavoriteTarget(m.ctx())
	if !ok {
		return
	}
	now := m.library.ToggleFavorite(ft.kind, ft.id, ft.title)
	m.saveLibrary()
	if now {
		m.flash(t("favorite") + ": " + ft.title)
	} else {
		m.flash(t("unfavorite") + ": " + ft.title)
	}
	m.refreshAll()
}

// moshafFor is the riwayah chosen for reciter id in the detail pane.
func (m *Model) moshafFor(id int64) int {
	b := m.b(BRecDetail)
	if b.View.Kind == ViewReciter && b.View.ID == id {
		return b.MoshafIdx
	}
	return 0
}

func (m *Model) setMoshaf(idx int) {
	id, ok := m.recSelected()
	if !ok {
		return
	}
	n := 1
	if r := m.cat.Reciter(id); r != nil {
		n = max(len(usableMoshafs(r)), 1)
	}
	m.b(BRecDetail).MoshafIdx = idx % n
	m.rebuild(BRecDetail)
}

func (m *Model) cycleMoshaf() { m.setMoshaf(m.b(BRecDetail).MoshafIdx + 1) }

// clickFilter handles the reciter filter chips: 0 all, 1 group, 2 country, 3 riwayah.
func (m *Model) clickFilter(i int) {
	b := m.b(BRecList)
	switch i {
	case 0:
		b.Filters = Filters{}
		b.Query = ""
		b.Rebuild(m.ctx())
		b.SelectFirstActionable()
	case 1:
		b.CycleFilter("group", m.ctx())
	case 2:
		b.CycleFilter("country", m.ctx())
	default:
		b.CycleFilter("riwayah", m.ctx())
	}
	m.syncDetails()
}

// ---- background work ----

func (m *Model) ensureMP3() {
	if m.mp3 == nil && !m.mp3Loading {
		m.loadMP3()
	}
}

func (m *Model) loadMP3() {
	m.mp3Loading = true
	m.mp3Status = t("loading")
	lang, send := m.settings.Lang, m.send
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cat, _, err := mp3quran.Load(ctx, lang, mp3quran.LoadOptions{})
		send(mp3Msg{cat: cat, err: err})
	}()
}

func (m *Model) requestVerses(n int) {
	if n < 1 || n > 114 {
		return
	}
	if _, ok := m.verses[n]; ok || m.text.loading {
		return
	}
	m.text.loading = true
	script := string(m.rtl.Script)
	out, send := m.settings.OutPath(), m.send
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		text.Default.AddRoot(out)
		vs, err := text.Default.Surah(ctx, n, script)
		send(versesMsg{surah: n, verses: vs, err: err})
	}()
}

// handleMsg applies a background result.
func (m *Model) handleMsg(msg tea.Msg) {
	switch msg := msg.(type) {
	case mp3Msg:
		m.mp3Loading = false
		if msg.err != nil {
			m.mp3Status = tr("MP3Quran gagal: ", "MP3Quran failed: ") + msg.err.Error()
			return
		}
		m.mp3 = msg.cat
		m.mp3Status = fmt.Sprintf("MP3Quran: %d reciter", len(msg.cat.Reciters))
	case versesMsg:
		m.text.loading = false
		if msg.err != nil {
			m.text.err = msg.err.Error()
			return
		}
		m.verses[msg.surah] = msg.verses
		m.text.err = ""
	case resolvedMsg:
		prev := m.enqueue
		m.enqueue = msg.enqueue
		m.startResolution(msg.res, msg.start, msg.shuffle, msg.recent)
		m.enqueue = prev
	case dlEventMsg:
		m.onProgress(download.Event(msg))
	case dlDoneMsg:
		c := download.Counts(msg)
		m.queue.running = false
		m.flash(fmt.Sprintf(tr("Unduhan selesai: %d baru, %d sudah ada, %d gagal, %d dihentikan.",
			"Downloads finished: %d new, %d already there, %d failed, %d stopped."), c.OK, c.Skipped, c.Failed, c.Stopped))
		m.queue.counts = &c
	}
}

func (m *Model) onProgress(e download.Event) {
	if e.Kind == download.EventLog {
		m.flash(e.Message)
		return
	}
	if e.Index < 0 || e.Index >= len(m.queue.items) {
		return
	}
	it := &m.queue.items[e.Index]
	switch e.Kind {
	case download.EventBytes:
		it.Bytes += e.Delta
		if e.Expected > 0 {
			it.Expected = e.Expected
		}
	case download.EventStarted:
		it.Status = tr("mengunduh", "downloading")
	case download.EventDone:
		it.Status = download.StatusLabel(e.Status)
		if e.Err != nil {
			it.Status = tr("gagal: ", "failed: ") + e.Err.Error()
		}
	}
}

// tick runs every frame: playback status, end of track, sleep timer.
func (m *Model) tick() {
	if m.message != m.lastMsgSeen {
		m.lastMsgSeen = m.message
		m.messageAt = time.Now()
	}
	if time.Since(m.lastStatus) < 250*time.Millisecond {
		return
	}
	m.lastStatus = time.Now()
	if !m.sleepUntil.IsZero() && !time.Now().Before(m.sleepUntil) {
		m.sleepUntil = time.Time{}
		if m.ctl != nil {
			m.ctl.Engine.SetPause(true)
		}
		m.flash(tr("Timer tidur: pemutaran dijeda", "Sleep timer: playback paused"))
	}
	if m.ctl == nil {
		return
	}
	st := m.ctl.Engine.Status()
	eof := st.State != player.Stopped && st.State != player.Idle && m.ctl.Engine.EOF()
	ambErr := m.ctl.Engine.TakeAmbientError()
	m.status = &st
	if eof {
		t, ok, err := m.ctl.OnEOF()
		switch {
		case err != nil:
			m.flash(err.Error())
		case ok:
			m.flash("▶ " + t.Label())
			m.afterTrackChange()
		}
	}
	if ambErr != nil {
		m.flash(m.ambientTitle() + " — " + ambErr.Error())
	}
}

func (m *Model) afterTrackChange() {
	if m.ctl != nil {
		m.playSel = m.ctl.Playlist.Index
	}
	if m.tab == TabReading {
		return
	}
	if t, ok := m.currentTrack(); ok && t.Surah >= 1 && t.Surah <= 114 {
		if m.text.surah != t.Surah {
			m.text.surah = t.Surah
			m.text.scroll = 0
			m.text.cursor = -1
		}
		m.requestVerses(t.Surah)
	}
}

// sleepRemainingMins is the sleep timer's minutes left, rounded up.
func (m *Model) sleepRemainingMins() (int, bool) {
	if m.sleepUntil.IsZero() {
		return 0, false
	}
	left := int(max(time.Until(m.sleepUntil), 0) / time.Second)
	return max((left+59)/60, 1), true
}

// cycleSleep steps the sleep timer: off, 15, 30, 60 minutes, off.
func (m *Model) cycleSleep() {
	next := 0
	switch mins, ok := m.sleepRemainingMins(); {
	case !ok:
		next = 15
	case mins <= 15:
		next = 30
	case mins <= 30:
		next = 60
	}
	if next == 0 {
		m.sleepUntil = time.Time{}
		m.flash(tr("Timer tidur mati", "Sleep timer off"))
		return
	}
	m.sleepUntil = time.Now().Add(time.Duration(next) * time.Minute)
	m.flash(fmt.Sprintf(tr("Timer tidur: jeda dalam %d menit", "Sleep timer: pause in %d minutes"), next))
}

// cycleSpeed steps 1.0, 1.25, 1.5, 0.75 (mpv only).
func (m *Model) cycleSpeed() {
	if m.ctl == nil {
		return
	}
	e := m.ctl.Engine
	if !e.SupportsSpeed() {
		m.flash(tr("Kecepatan butuh mpv", "Speed needs mpv"))
		return
	}
	s := e.Speed()
	next := 0.75
	switch {
	case s < 0.9:
		next = 1.0
	case s < 1.1:
		next = 1.25
	case s < 1.4:
		next = 1.5
	}
	e.SetSpeed(next)
	m.flash(fmt.Sprintf(tr("Kecepatan %s×", "Speed %s×"), strconv.FormatFloat(next, 'f', -1, 64)))
}

func (m *Model) toggleMute() {
	c := m.controller()
	c.Engine.ToggleMute()
	muted := c.Engine.Muted()
	if m.status != nil {
		m.status.Muted = muted
	}
	if muted {
		m.flash(tr("Bisu", "Muted"))
	} else {
		m.flash(tr("Suara aktif", "Sound on"))
	}
}

// retry redetects the backend and replays the current track after an error.
func (m *Model) retry() {
	if m.ctl == nil {
		return
	}
	m.ctl.Engine.ResetError()
	if m.queueLen() > 0 {
		m.playQueueIndex(m.ctl.Playlist.Index)
	}
}

func (m *Model) currentTrack() (track.Track, bool) {
	if m.ctl == nil {
		return track.Track{}, false
	}
	return m.ctl.Playlist.Current()
}

func (m *Model) queueLen() int {
	if m.ctl == nil {
		return 0
	}
	return len(m.ctl.Playlist.Tracks)
}

func (m *Model) repeatMode() player.RepeatMode {
	if m.ctl == nil {
		return player.Continuous
	}
	return m.ctl.Playlist.Mode
}

func (m *Model) setRepeatMode(r player.RepeatMode) {
	m.controller().Playlist.Mode = r
	label := tr("Beruntun", "Continuous")
	switch r {
	case player.RepeatOne:
		label = tr("Ulang 1 surah", "Repeat 1 surah")
	case player.PlayOnce:
		label = tr("Ulang mati", "Repeat off")
	}
	m.flash("Mode: " + label)
}

func (m *Model) cycleRepeat() { m.setRepeatMode(m.repeatMode().Next()) }

func (m *Model) shuffleQueue() {
	if m.ctl != nil {
		m.ctl.Playlist.ShuffleUpcoming()
		m.flash(tr("Antrean berikutnya diacak", "Upcoming queue shuffled"))
	}
}

func (m *Model) controller() *player.Controller {
	if m.ctl == nil {
		vol := m.settings.Volume
		if vol <= 0 {
			vol = config.DefaultVolume
		}
		m.ctl = &player.Controller{Engine: player.NewEngine(m.opt.Backend, m.opt.AO, vol)}
	}
	return m.ctl
}

// loadPlaylist loads tracks without playing them.
func (m *Model) loadPlaylist(tracks []track.Track, start int) {
	c := m.controller()
	c.Load(tracks, start, player.Continuous)
	m.playSel = start
	m.afterTrackChange()
}

func (m *Model) playTracks(tracks []track.Track, start int, shuffled bool) {
	if len(tracks) == 0 {
		m.flash(tr("Tidak ada track untuk diputar.", "No tracks to play."))
		return
	}
	start = min(start, len(tracks)-1)
	if m.enqueue == EnqPlayNow && m.queueLen() > 0 {
		t := tracks[start]
		c := m.controller()
		p := &c.Playlist
		index := p.Index
		if cur, ok := p.Current(); !ok || cur != t {
			if st := c.Engine.Status().State; st == player.Playing || st == player.Paused {
				index++
			}
			index = min(index, len(p.Tracks))
			p.Tracks = append(p.Tracks[:index], append([]track.Track{t}, p.Tracks[index:]...)...)
		}
		m.playQueueIndex(index)
		return
	}
	if m.enqueue == EnqOne || m.enqueue == EnqAll {
		add := tracks
		if m.enqueue == EnqOne {
			add = []track.Track{tracks[start]}
		}
		label := add[0].Label()
		if m.queueLen() == 0 {
			m.loadPlaylist(add, 0)
		} else {
			m.controller().Playlist.Append(add...)
		}
		if len(add) == 1 {
			m.flash(tr("+ Antrean: ", "+ Queue: ") + label)
		} else {
			m.flash(fmt.Sprintf(tr("+ %d trek ke antrean", "+ %d tracks to the queue"), len(add)))
		}
		return
	}
	if shuffled {
		names.Shuffle(tracks)
		start = 0
	}
	m.loadPlaylist(tracks, start)
	t, err := m.ctl.PlayIndex(m.ctl.Playlist.Index)
	if err != nil {
		m.flash(err.Error())
	} else {
		m.flash("▶ " + t.Label())
	}
	m.lastStatus = time.Now().Add(-time.Second)
	m.afterTrackChange()
}

func (m *Model) playQueueIndex(i int) {
	if m.ctl != nil {
		if _, err := m.ctl.PlayIndex(i); err != nil {
			m.flash(err.Error())
		}
	}
	m.afterTrackChange()
}

func (m *Model) queueRemove(i int) {
	if m.ctl == nil {
		return
	}
	if m.ctl.Playlist.Remove(i) {
		m.ctl.Engine.Stop()
	}
	m.playSel = min(m.playSel, max(len(m.ctl.Playlist.Tracks)-1, 0))
	m.flash(tr("Dihapus dari antrean", "Removed from the queue"))
}

func (m *Model) queueMove(i, delta int) {
	if m.ctl == nil {
		return
	}
	if j := m.ctl.Playlist.Move(i, delta); j >= 0 {
		m.playSel = j
	}
}

func (m *Model) queueClearUpcoming() {
	if m.ctl != nil {
		m.ctl.Playlist.ClearUpcoming()
		m.flash(tr("Antrean berikutnya dikosongkan", "Upcoming queue cleared"))
	}
}

func (m *Model) startResolution(res quranify.Resolution, start int, shuffled bool, recent *recentEntry) {
	switch {
	case res.Status == quranify.OK:
		if recent != nil && (m.enqueue == EnqReplace || m.enqueue == EnqPlayNow) {
			m.library.AddRecent(recent.kind, recent.id, recent.title, recent.surah)
			m.saveLibrary()
			m.rebuild(BHome)
			m.rebuild(BLibrary)
		}
		m.playTracks(res.Tracks, start, shuffled)
		if res.Message != "" {
			m.flash(res.Message)
		}
	case res.Status == quranify.Gated:
		m.flash(t("gated"))
	case res.Message != "":
		m.flash(res.Message)
	default:
		m.flash(tr("Tidak ada aliran yang bisa diputar.", "No playable stream."))
	}
}

// ---- Quranify playback ----

func (m *Model) playReciter(id int64, sel reciterSelection, shuffled bool, moshafIdx int) {
	rec := m.cat.Reciter(id)
	if rec == nil {
		return
	}
	moshafs := usableMoshafs(rec)
	var moshaf *quranify.Moshaf
	if moshafIdx < len(moshafs) {
		moshaf = moshafs[moshafIdx]
	}
	if sel.kind == selSingleSurah {
		cands := append([]*quranify.Moshaf{moshaf}, moshafs...)
		moshaf = nil
		for _, c := range cands {
			if c == nil || c.Server == "" {
				continue
			}
			found := false
			for _, s := range c.SurahList {
				if int(s.SurahNumber) == sel.n {
					found = true
				}
			}
			if found {
				moshaf = c
				break
			}
		}
	}
	var moshafID int64
	if moshaf != nil {
		moshafID = int64(moshaf.ID)
	}
	var single []int
	if sel.kind == selSingleSurah {
		single = []int{sel.n}
	}
	fromSurah := 0
	if sel.kind == selSingleSurah || sel.kind == selFromSurah {
		fromSurah = sel.n
	}
	prepare := func(res *quranify.Resolution) int {
		switch sel.kind {
		case selSingleSurah:
			if len(res.Tracks) > 1 {
				res.Tracks = res.Tracks[:1]
			}
		case selFromSurah:
			for i, t := range res.Tracks {
				if t.Surah == sel.n {
					return i
				}
			}
		case selTrack:
			return sel.n
		}
		return 0
	}
	res := m.cat.ResolveWithMoshafs(rec, rec.Moshafs, single, moshafID)
	recent := &recentEntry{kind: "reciter", id: rec.ID, title: rec.Name, surah: fromSurah}
	if res.OK() {
		start := prepare(&res)
		m.startResolution(res, start, shuffled, recent)
		return
	}
	m.flash(t("loading"))
	cat, send, enqueue := m.cat, m.send, m.enqueue
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res := cat.ResolveReciterTracks(ctx, rec, single, moshafID)
		start := prepare(&res)
		send(resolvedMsg{res: res, start: start, shuffle: shuffled, recent: recent, enqueue: enqueue})
	}()
}

func (m *Model) playCollection(slug string, idx int, shuffled bool) {
	col := collectionBySlug(m.cat, slug)
	if col == nil {
		return
	}
	before := 0
	for _, t := range col.Tracks[:min(idx, len(col.Tracks))] {
		if t.AudioURL != "" {
			before++
		}
	}
	tracks, gated := quranify.CollectionTracks(col)
	if len(tracks) == 0 {
		if gated > 0 {
			m.flash(t("gated"))
		} else {
			m.flash(tr("Koleksi tidak punya track publik.", "The collection has no public tracks."))
		}
		return
	}
	m.library.AddRecent("collection", col.Slug, col.Title, 0)
	m.saveLibrary()
	m.rebuild(BHome)
	m.playTracks(tracks, before, shuffled)
}

func (m *Model) playStory(id int64) {
	for i := range m.cat.AudioStories {
		s := &m.cat.AudioStories[i]
		if s.ID != id {
			continue
		}
		res := quranify.ResolveStoryPreview(s, "en")
		if res.OK() {
			m.library.AddRecent("story", s.ID, s.Title, 0)
			m.saveLibrary()
		}
		m.startResolution(res, 0, false, nil)
		return
	}
}

func (m *Model) playSurahAllReciters(surah int, startReciter int64) {
	var tracks []track.Track
	start := 0
	for i := range m.cat.Reciters {
		r := &m.cat.Reciters[i]
		if !r.Playable() || !r.HasSurah(surah) {
			continue
		}
		res := m.cat.ResolveWithMoshafs(r, r.Moshafs, []int{surah}, 0)
		if len(res.Tracks) > 0 {
			if r.ID == startReciter {
				start = len(tracks)
			}
			tracks = append(tracks, res.Tracks[0])
		}
	}
	if len(tracks) == 0 {
		m.playReciter(startReciter, reciterSelection{selSingleSurah, surah}, false, 0)
		return
	}
	if r := m.cat.Reciter(startReciter); r != nil {
		m.library.AddRecent("reciter", r.ID, r.Name, surah)
		m.saveLibrary()
		m.rebuild(BHome)
	}
	m.playTracks(tracks, start, false)
}

// continueLast replays the newest history item.
func (m *Model) continueLast() {
	if len(m.library.Recent) == 0 {
		m.flash(tr("Belum ada riwayat putar.", "Nothing played yet."))
		return
	}
	f := m.library.Recent[0]
	var a RowAction
	switch f.Kind {
	case "reciter":
		if id, ok := itemInt(f); ok {
			if f.Surah > 0 {
				a = RowAction{Kind: ActPlayReciterSurah, ID: id, N: f.Surah}
			} else {
				a = RowAction{Kind: ActOpenReciter, ID: id}
			}
		}
	case "collection":
		if s, ok := itemString(f); ok {
			a = RowAction{Kind: ActPlayCollection, Slug: s}
		}
	case "story":
		if id, ok := itemInt(f); ok {
			a = RowAction{Kind: ActPlayStory, ID: id}
		}
	}
	m.runAction(BHome, a, true)
}

// ---- MP3Quran ----

func (m *Model) qariList() []*mp3quran.Reciter {
	if m.mp3 == nil {
		return nil
	}
	hits := m.mp3.Hits(m.qari.query)
	if !m.qari.completeOnly {
		return hits
	}
	var out []*mp3quran.Reciter
	for _, r := range hits {
		if r.HasComplete() {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) surahReciter() *mp3quran.Reciter {
	if m.mp3 == nil || m.surah.reciter == 0 {
		return nil
	}
	r, ok := m.mp3.Reciter(m.surah.reciter)
	if !ok {
		return nil
	}
	return r
}

func (m *Model) surahMoshaf() *mp3quran.Moshaf {
	r := m.surahReciter()
	if r == nil || len(r.Moshafs) == 0 {
		return nil
	}
	if m.surah.moshafIdx == 0 {
		if p := r.Preferred(); p != nil {
			return p
		}
	}
	return &r.Moshafs[min(m.surah.moshafIdx, len(r.Moshafs)-1)]
}

func (m *Model) playMP3(surahs []int, start int) {
	rec, mo := m.surahReciter(), m.surahMoshaf()
	if rec == nil || mo == nil {
		m.flash(tr("Pilih qari MP3Quran dulu (Enter).", "Pick an MP3Quran reciter first (Enter)."))
		return
	}
	var tracks []track.Track
	for _, s := range surahs {
		if !mo.Has(s) {
			continue
		}
		t, err := player.ResolveTrack(rec, mo, s, m.settings.OutPath())
		if err != nil {
			m.flash(err.Error())
			return
		}
		tracks = append(tracks, t)
	}
	m.playTracks(tracks, start, false)
}

type downloadPick struct {
	reciter int64
	surahs  []int // nil for the whole moshaf
}

func (m *Model) downloadJobs(picks []downloadPick) {
	if m.mp3 == nil {
		m.flash(tr("Katalog MP3Quran belum dimuat.", "The MP3Quran catalog is not loaded yet."))
		return
	}
	if m.queue.running {
		m.flash(tr("Unduhan masih berjalan (x untuk berhenti).", "Downloads are still running (x to stop)."))
		return
	}
	out := m.settings.OutPath()
	var jobs []download.Job
	for _, p := range picks {
		rec, ok := m.mp3.Reciter(p.reciter)
		if !ok {
			continue
		}
		var mo *mp3quran.Moshaf
		if m.surah.reciter == p.reciter {
			mo = m.surahMoshaf()
		} else {
			mo = rec.Preferred()
		}
		if mo == nil {
			continue
		}
		list := mo.SurahList
		if p.surahs != nil {
			list = nil
			for _, s := range p.surahs {
				if mo.Has(s) {
					list = append(list, s)
				}
			}
		}
		j, err := download.Plan(rec, mo, list, out)
		if err != nil {
			m.flash(err.Error())
			continue
		}
		jobs = append(jobs, j...)
	}
	jobs = download.Dedup(jobs)
	if len(jobs) == 0 {
		m.flash(tr("Tidak ada berkas untuk diunduh.", "Nothing to download."))
		return
	}
	m.queue.items = make([]QueueItem, len(jobs))
	for i, j := range jobs {
		m.queue.items[i] = QueueItem{Name: j.Display(), Status: tr("antre", "queued")}
	}
	m.queue.counts = nil
	m.queue.running = true
	ctx, cancel := context.WithCancel(context.Background())
	m.queue.cancel = cancel
	m.flash(fmt.Sprintf(tr("Mengunduh %d berkas ke %s", "Downloading %d files to %s"), len(jobs), filepath.Join(out, "audio")))
	m.setTab(TabPustaka)
	m.pusSub = pusDownloads
	send := m.send
	workers, minFree := m.settings.Workers, m.settings.MinFreeGB
	go func() {
		counts := download.Run(ctx, jobs, download.Options{Workers: workers, MinFreeGB: minFree,
			Progress: func(e download.Event) { send(dlEventMsg(e)) }})
		send(dlDoneMsg(counts))
	}()
}

func (m *Model) stopDownloads() {
	if m.queue.cancel != nil {
		m.queue.cancel()
		m.flash(tr("Menghentikan unduhan… (.part disimpan untuk dilanjutkan)", "Stopping downloads… (.part files are kept to resume)"))
	}
}

// ---- settings ----

func onOff(b bool) string {
	if b {
		return tr("aktif", "on")
	}
	return tr("mati", "off")
}

func (m *Model) rtlMode() rtl.Mode { return m.rtl.Mode }

func (m *Model) settingValue(i int) string {
	s := &m.settings
	switch settingKeys[i] {
	case "out_dir":
		return s.OutDir
	case "workers":
		return strconv.Itoa(s.Workers)
	case "min_free_gb":
		return strconv.FormatFloat(s.MinFreeGB, 'f', -1, 64)
	case "lang":
		return s.Lang
	case "rtl_mode":
		return string(m.rtlMode())
	case "arabic_script":
		return s.ArabicScript
	case "show_harakat":
		return onOff(s.ShowHarakat)
	case "ayah_marker":
		return s.AyahMarker
	case "mouse":
		return onOff(m.mouse)
	case "theme":
		th := theme.Current()
		return th.Name + " " + th.Kind.Icon()
	case "theme_auto":
		return onOff(s.ThemeAuto)
	case "media_controls":
		if m.mediaWant {
			return m.mediaStatus.Label(isID())
		}
		return onOff(false)
	}
	return s.UILang
}

func (m *Model) applySettings() {
	m.rtl = rtl.Resolve(m.opt.Overrides, os.Getenv, m.settings)
	setUILang(m.settings.UILang)
	if err := m.settings.SaveTo(m.opt.SettingsPath); err != nil {
		m.flash(tr("Gagal menyimpan pengaturan: ", "Could not save settings: ") + err.Error())
	} else {
		m.flash(tr("Setelan disimpan.", "Settings saved."))
	}
	m.verses = map[int][]text.Verse{}
	m.refreshAll()
	m.afterTrackChange()
}

func (m *Model) toggleLang() {
	if isID() {
		m.settings.UILang = "en"
	} else {
		m.settings.UILang = "id"
	}
	m.applySettings()
}

func (m *Model) activateSetting() {
	i := min(m.settingsSel, len(settingKeys)-1)
	s := &m.settings
	switch settingKeys[i] {
	case "mouse":
		m.mouse = !m.mouse
		s.Mouse = m.mouse
		m.applySettings()
		return
	case "theme":
		m.openThemePicker()
		return
	case "theme_auto":
		s.ThemeAuto = !s.ThemeAuto
		_ = s.SaveTo(m.opt.SettingsPath)
		if s.ThemeAuto {
			m.flash(tr("Ikuti terang/gelap terminal: aktif (berlaku saat start berikutnya)", "Follow terminal light/dark: on (applies on next start)"))
		} else {
			m.flash(tr("Ikuti terang/gelap terminal: mati", "Follow terminal light/dark: off"))
		}
		return
	case "media_controls":
		m.mediaWant = !m.mediaWant
		s.MediaControls = m.mediaWant
		m.applySettings()
		return
	case "out_dir", "min_free_gb":
		m.input = &inputState{target: inputTarget{kind: InputSetting, setting: i}, buffer: m.settingValue(i), prompt: settingKeys[i]}
		return
	case "workers":
		if s.Workers >= 16 {
			s.Workers = 1
		} else {
			s.Workers++
		}
	case "lang":
		if s.Lang == "eng" {
			s.Lang = "ar"
		} else {
			s.Lang = "eng"
		}
	case "rtl_mode":
		next := m.rtlMode().Next()
		s.RTLMode = string(next)
		s.RTLShaping = next != rtl.Off
	case "arabic_script":
		sc, ok := rtl.ParseScript(s.ArabicScript)
		if !ok {
			sc = rtl.Simple
		}
		s.ArabicScript = string(sc.Next())
	case "show_harakat":
		s.ShowHarakat = !s.ShowHarakat
	case "ayah_marker":
		if mk, _ := rtl.ParseMarker(s.AyahMarker); mk == rtl.Paren {
			s.AyahMarker = "ornament"
		} else {
			s.AyahMarker = "paren"
		}
	default:
		if s.UILang == "en" {
			s.UILang = "id"
		} else {
			s.UILang = "en"
		}
	}
	m.applySettings()
}

// shutdown stops downloads and the player.
func (m *Model) shutdown() {
	m.closeMedia()
	if m.queue.cancel != nil {
		m.queue.cancel()
	}
	if m.ctl != nil {
		m.ctl.Engine.Close()
	}
}

// ---- ayah estimate ----

func introWeight(surah int) float64 {
	if surah == 1 || surah == 9 {
		return 0
	}
	return 45
}

func ayahWeights(vs []text.Verse) []float64 {
	w := make([]float64, len(vs))
	for i, v := range vs {
		n := 0
		for _, r := range v.Arabic {
			if unicode.IsLetter(r) && !rtl.IsMark(r) {
				n++
			}
		}
		w[i] = float64(n) + 6
	}
	return w
}

// estimateAyah guesses the active ayah from the position, weighting each
// ayah by its Arabic letters plus a fixed pause and a basmala intro.
func estimateAyah(vs []text.Verse, surah int, pos, dur float64, hasPos bool) int {
	if len(vs) == 0 || dur <= 0 || !hasPos {
		return -1
	}
	w := ayahWeights(vs)
	total := introWeight(surah)
	for _, x := range w {
		total += x
	}
	target := min(max(pos/dur, 0), 1)*total - introWeight(surah)
	if target < 0 {
		return 0
	}
	acc := 0.0
	for i, x := range w {
		acc += x
		if target < acc {
			return i
		}
	}
	return len(vs) - 1
}

// ayahStartSecs is the estimated start of ayah idx.
func ayahStartSecs(vs []text.Verse, surah, idx int, dur float64) float64 {
	w := ayahWeights(vs)
	total := introWeight(surah)
	for _, x := range w {
		total += x
	}
	if total <= 0 {
		return 0
	}
	before := introWeight(surah)
	for i := 0; i < idx && i < len(w); i++ {
		before += w[i]
	}
	return max(before/total*dur, 0)
}
