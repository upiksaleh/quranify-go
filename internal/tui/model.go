package tui

import (
	"context"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ohp1x/saleh-cli/internal/config"
	"github.com/ohp1x/saleh-cli/internal/download"
	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/library"
	"github.com/ohp1x/saleh-cli/internal/mp3quran"
	"github.com/ohp1x/saleh-cli/internal/player"
	"github.com/ohp1x/saleh-cli/internal/quranify"
	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/text"
	"github.com/ohp1x/saleh-cli/internal/theme"
	"github.com/ohp1x/saleh-cli/internal/track"
)

// Section is a top-level screen.
type Section int

// Sections; the first six are reachable with 1–6.
const (
	SecHome Section = iota
	SecReciter
	SecSurah
	SecCollections
	SecLibrary
	SecSettings
	SecNowPlaying
	SecReading
)

var sections = []Section{SecHome, SecReciter, SecSurah, SecCollections, SecLibrary, SecSettings}

func (s Section) key() string {
	return []string{"home", "reciter", "surah", "collections", "library", "settings", "nowPlaying", "reading"}[s]
}

// Label is the localised section name.
func (s Section) Label() string { return t("tab." + s.key()) }

// Short is the abbreviated name for narrow screens.
func (s Section) Short() string { return t("tab.short." + s.key()) }

func (s Section) isReader() bool { return s == SecNowPlaying || s == SecReading }

// Focus is the active pane of a two-pane section.
type Focus int

// Panes.
const (
	FocusList Focus = iota
	FocusDetail
)

// Overlay is a layer drawn above the screen.
type Overlay int

// Overlays.
const (
	OverlayNone Overlay = iota
	OverlayDrawer
	OverlayPalette
	OverlayHelp
	OverlayTheme
	OverlayAmbient
)

// Collections sub-tabs.
const (
	ColCollections = iota
	ColGroups
	ColStories
	ColMP3
	ColCatalog
	colSubCount
)

// Library sub-tabs.
const (
	LibLibrary = iota
	LibQueue
	LibDownloads
	libSubCount
)

// BrowseID names the browse lists.
type BrowseID int

// Browse lists.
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

func (id BrowseID) initial() View {
	switch id {
	case BRecList:
		return View{Kind: ViewReciters}
	case BRecDetail:
		return View{Kind: ViewReciter}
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

// Enqueue says how resolved tracks join the queue.
type Enqueue int

// Enqueue modes.
const (
	EnqReplace Enqueue = iota
	EnqPlayNow
	EnqOne
	EnqAll
)

// SettingKeys are the editable settings, in display order.
var SettingKeys = []string{"ui_lang", "theme", "theme_auto", "mouse", "media_controls", "rtl_mode",
	"arabic_script", "show_harakat", "ayah_marker", "lang", "out_dir", "workers", "min_free_gb"}

// CatalogTypes are the catalog lists shown in Collections › Catalog.
var CatalogTypes = []string{"reciters", "collections", "reciter-collections", "stories", "surahs", "languages"}

type qariState struct {
	query    string
	complete bool
	marked   map[int64]bool
	list     listState
}

type surahState struct {
	reciter  int64
	moshafIx int
	marked   map[int]bool
	list     listState
}

type textState struct {
	surah                  int
	scroll                 int
	viewScroll             int
	loading                bool
	err                    string
	follow                 bool
	showAR, showID, showEN bool
	cursor                 int // -1 when unset
}

type dlItem struct {
	name     string
	status   string
	bytes    atomic.Int64
	expected atomic.Int64
	done     bool
	failed   bool
}

type dlState struct {
	items   []*dlItem
	running bool
	cancel  context.CancelFunc
	counts  *download.Counts
	list    listState
}

type inputTarget int

const (
	inFilter inputTarget = iota
	inQariSearch
	inSurahSpec
	inAmbientFile
	inSetting
)

type inputState struct {
	target  inputTarget
	browse  BrowseID
	setting int
	buffer  string
	prompt  string
}

type paletteState struct {
	query string
	list  listState
}

type themePick struct {
	original *theme.Theme
	list     listState
}

// Options configure the interface.
type Options struct {
	Settings      config.Settings
	Overrides     rtl.Overrides
	RTL           rtl.Options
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

// Model is the Bubble Tea model of the interface.
type Model struct {
	opt Options

	w, h       int
	sec, prev  Section
	focus      [6]Focus
	colSub     int
	libSub     int
	overlay    Overlay
	pal        paletteState
	helpScroll int
	ambSel     int
	drawer     listState

	settings config.Settings
	rtl      rtl.Options
	lib      *library.Library

	cat        *quranify.Catalog
	catLoading bool
	catErr     string
	catStale   bool

	browses [browseCount]*Browse

	mp3        *mp3quran.Catalog
	mp3Status  string
	mp3Loading bool
	qari       qariState
	sur        surahState

	text    textState
	verses  map[int][]text.Verse
	basmala map[int]string

	catType int
	catList listState

	dl dlState

	setList listState
	input   *inputState

	toast   string
	toastAt time.Time

	eng      *player.Engine
	ctl      *player.Controller
	status   player.Status
	playList listState

	hits      []hit
	mouse     bool
	media     mediaControls
	themes    *theme.Catalog
	pick      *themePick
	homeCols  int
	lastClick struct {
		key hitKey
		at  time.Time
	}
	dragging     bool
	progressRect Rect
	enqueue      Enqueue
	sleepUntil   time.Time
	quitting     bool
	pendingCmd   tea.Cmd

	send func(tea.Msg)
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
	m := &Model{
		opt:      o,
		settings: o.Settings,
		rtl:      o.RTL,
		lib:      library.LoadFrom(o.LibraryPath),
		cat:      &quranify.Catalog{},
		verses:   map[int][]text.Verse{},
		basmala:  map[int]string{},
		mouse:    o.Mouse,
		themes:   o.Themes,
		homeCols: 1,
		send:     func(tea.Msg) {},
	}
	m.qari.marked = map[int64]bool{}
	m.sur.marked = map[int]bool{}
	m.text = textState{surah: 1, follow: true, showAR: true, cursor: -1}
	m.defaultDisplay()
	for i := range m.browses {
		m.browses[i] = &Browse{View: BrowseID(i).initial()}
	}
	m.refreshAll()
	if o.MediaControls {
		m.media = startMedia(m)
	}
	return m
}

func (m *Model) defaultDisplay() {
	m.text.showAR = true
	m.text.showID = i18n.Current() == i18n.ID
	m.text.showEN = !m.text.showID
}

func (m *Model) ctx() browseCtx { return browseCtx{cat: m.cat, lib: m.lib, rtl: m.rtl} }

func (m *Model) b(id BrowseID) *Browse { return m.browses[id] }

func (m *Model) openIn(id BrowseID, v View, push bool) { m.b(id).Open(v, m.ctx(), push) }

func (m *Model) rebuild(id BrowseID) {
	b := m.b(id)
	sel := b.List.Sel
	b.Rebuild(m.ctx())
	b.List.Sel = min(sel, max(len(b.Rows)-1, 0))
	if b.List.Sel < len(b.Rows) && b.Rows[b.List.Sel].Section {
		b.Move(1)
	}
}

func (m *Model) refreshAll() {
	for i := range m.browses {
		m.rebuild(BrowseID(i))
	}
}

func (m *Model) flash(msg string) {
	m.toast = msg
	m.toastAt = time.Now()
}

func (m *Model) activeToast() string {
	if m.toast != "" && time.Since(m.toastAt) < 8*time.Second {
		return m.toast
	}
	return ""
}

// ---- navigation ----

func (m *Model) setSection(s Section) {
	if s.isReader() {
		if !m.sec.isReader() {
			m.prev = m.sec
		}
		m.sec = s
		m.text.follow = s == SecNowPlaying
		if s == SecNowPlaying {
			if tr, ok := m.current(); ok && tr.Surah >= 1 && tr.Surah <= 114 && tr.Surah != m.text.surah {
				m.text.surah, m.text.scroll, m.text.cursor = tr.Surah, 0, -1
			}
		}
		m.requestVerses(m.text.surah)
		return
	}
	m.sec = s
	if s == SecCollections && m.colSub == ColMP3 {
		m.ensureMP3()
	}
	if s == SecSurah {
		m.requestVerses(m.surSelected())
	}
}

func (m *Model) closeReader() {
	if m.sec.isReader() {
		m.sec = m.prev
	}
}

func (m *Model) curFocus() Focus {
	if int(m.sec) < len(m.focus) {
		return m.focus[m.sec]
	}
	return FocusList
}

func (m *Model) setFocus(f Focus) {
	if int(m.sec) < len(m.focus) {
		m.focus[m.sec] = f
	}
}

func (m *Model) showCol(sub int) {
	m.setSection(SecCollections)
	m.colSub = min(max(sub, 0), colSubCount-1)
	if m.colSub == ColMP3 {
		m.ensureMP3()
	}
}

// activeBrowse is the browse list that has the keyboard.
func (m *Model) activeBrowse() (BrowseID, bool) {
	detail := m.curFocus() == FocusDetail
	pick := func(list, det BrowseID) BrowseID {
		if detail {
			return det
		}
		return list
	}
	switch m.sec {
	case SecHome:
		return BHome, true
	case SecReciter:
		return pick(BRecList, BRecDetail), true
	case SecSurah:
		return pick(BSurList, BSurDetail), true
	case SecCollections:
		switch m.colSub {
		case ColCollections:
			return pick(BColList, BColDetail), true
		case ColGroups:
			return pick(BGrpList, BGrpDetail), true
		case ColStories:
			return BStories, true
		}
	case SecLibrary:
		if m.libSub == LibLibrary {
			return BLibrary, true
		}
	}
	return 0, false
}

func (m *Model) recSelected() (int64, bool) {
	v := m.b(BRecDetail).View
	return v.ID, v.Kind == ViewReciter && v.ID != 0
}

func (m *Model) surSelected() int {
	v := m.b(BSurDetail).View
	if v.Kind == ViewSurah && v.ID > 0 {
		return int(v.ID)
	}
	return 1
}

// syncDetails keeps detail panes in step with their list selection.
func (m *Model) syncDetails() {
	pairs := [][2]BrowseID{{BRecList, BRecDetail}, {BSurList, BSurDetail}, {BColList, BColDetail}, {BGrpList, BGrpDetail}}
	for _, p := range pairs {
		a := m.b(p[0]).Current()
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
			if want.Kind == ViewSurah && m.sec == SecSurah {
				m.requestVerses(int(want.ID))
			}
		}
	}
}

func (m *Model) selectInList(list BrowseID, a Action) {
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
		b.Query, b.Filters = "", Filters{}
		m.rebuild(list)
	}
	if i := find(); i >= 0 {
		m.b(list).List.select_(i)
	}
}

func (m *Model) showReciter(id int64) {
	m.setSection(SecReciter)
	m.selectInList(BRecList, Action{Kind: ActOpenReciter, ID: id})
	if cur, _ := m.recSelected(); cur != id {
		m.openIn(BRecDetail, View{Kind: ViewReciter, ID: id}, false)
	}
	m.focus[SecReciter] = FocusDetail
}

func (m *Model) showSurah(n int) {
	m.setSection(SecSurah)
	m.selectInList(BSurList, Action{Kind: ActOpenSurah, ID: int64(n)})
	if m.surSelected() != n || m.b(BSurDetail).View.Kind != ViewSurah {
		m.openIn(BSurDetail, View{Kind: ViewSurah, ID: int64(n)}, false)
	}
	m.focus[SecSurah] = FocusDetail
	m.requestVerses(n)
}

func (m *Model) showCollection(slug string) {
	m.showCol(ColCollections)
	m.selectInList(BColList, Action{Kind: ActOpenCollection, Slug: slug})
	m.openIn(BColDetail, View{Kind: ViewCollection, Slug: slug}, false)
	m.focus[SecCollections] = FocusDetail
}

func (m *Model) showGroup(slug string) {
	m.showCol(ColGroups)
	m.selectInList(BGrpList, Action{Kind: ActOpenGroup, Slug: slug})
	m.openIn(BGrpDetail, View{Kind: ViewGroup, Slug: slug}, false)
	m.focus[SecCollections] = FocusDetail
}

func (m *Model) openView(v View) {
	switch v.Kind {
	case ViewHome:
		m.setSection(SecHome)
	case ViewReciters:
		m.setSection(SecReciter)
		m.focus[SecReciter] = FocusList
	case ViewReciter:
		m.showReciter(v.ID)
	case ViewSurahs:
		m.setSection(SecSurah)
		m.focus[SecSurah] = FocusList
	case ViewSurah:
		m.showSurah(int(v.ID))
	case ViewCollections:
		m.showCol(ColCollections)
	case ViewCollection:
		m.showCollection(v.Slug)
	case ViewGroups:
		m.showCol(ColGroups)
	case ViewGroup:
		m.showGroup(v.Slug)
	case ViewStories:
		m.showCol(ColStories)
	case ViewFavorites:
		m.setSection(SecLibrary)
		m.libSub = LibLibrary
	}
}

// ---- playback state ----

func (m *Model) current() (track.Track, bool) {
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

func (m *Model) controller() *player.Controller {
	if m.ctl == nil {
		vol := m.settings.Volume
		if vol <= 0 {
			vol = config.DefaultVolume
		}
		m.eng = player.NewEngine(m.opt.Backend, m.opt.AO, vol)
		m.eng.SetAmbientVolume(m.settings.AmbientVolume)
		m.ctl = &player.Controller{Engine: m.eng}
	}
	return m.ctl
}

func (m *Model) repeatMode() player.RepeatMode {
	if m.ctl == nil {
		return player.Continuous
	}
	return m.ctl.Playlist.Mode
}
