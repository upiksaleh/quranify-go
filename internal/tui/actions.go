package tui

import (
	"context"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ohp1x/saleh-cli/internal/cache"
	"github.com/ohp1x/saleh-cli/internal/download"
	"github.com/ohp1x/saleh-cli/internal/httpx"
	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/mp3quran"
	"github.com/ohp1x/saleh-cli/internal/player"
	"github.com/ohp1x/saleh-cli/internal/quran"
	"github.com/ohp1x/saleh-cli/internal/quranify"
	"github.com/ohp1x/saleh-cli/internal/text"
	"github.com/ohp1x/saleh-cli/internal/track"
)

// ---- messages ----

type tickMsg time.Time

type catalogMsg struct {
	cat   *quranify.Catalog
	stale bool
	err   error
}

type mp3Msg struct {
	cat *mp3quran.Catalog
	err error
}

type versesMsg struct {
	surah   int
	verses  []text.Verse
	basmala string
	err     error
}

type resolvedMsg struct {
	res     quranify.Resolution
	start   int
	shuffle bool
	recent  *recentEntry
	enqueue Enqueue
	single  bool
}

type recentEntry struct {
	kind  string
	id    any
	title string
	surah int
}

type dlEventMsg download.Event

type dlDoneMsg download.Counts

func tick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func loadCatalog(refresh bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cat, info, err := quranify.Load(ctx, refresh)
		return catalogMsg{cat: cat, stale: info.Stale, err: err}
	}
}

// ---- background work ----

func (m *Model) ensureMP3() {
	if m.mp3 == nil && !m.mp3Loading {
		m.loadMP3()
	}
}

func (m *Model) loadMP3() tea.Cmd {
	m.mp3Loading = true
	m.mp3Status = t("tui.loading")
	lang := m.settings.Lang
	send := m.send
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cat, _, err := mp3quran.Load(ctx, lang, mp3quran.LoadOptions{})
		send(mp3Msg{cat: cat, err: err})
	}()
	return nil
}

func (m *Model) script() string { return string(m.rtl.Script) }

func (m *Model) requestVerses(n int) {
	if n < 1 || n > 114 {
		return
	}
	if _, ok := m.verses[n]; ok || m.text.loading {
		return
	}
	m.text.loading = true
	m.text.err = ""
	script := m.script()
	out := m.settings.OutPath()
	send := m.send
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		text.Default.AddRoot(out)
		vs, err := text.Default.Surah(ctx, n, script)
		msg := versesMsg{surah: n, verses: vs, err: err}
		if err == nil && len(vs) > 0 {
			if corpus, err := text.Default.Script(ctx, script); err == nil {
				b, rest := corpus.SplitBasmala(text.Key{Surah: n, Ayah: 1})
				if b != "" {
					msg.basmala = b
					vs[0].Arabic = rest
				}
			}
		}
		send(msg)
	}()
}

// ---- row actions ----

func (m *Model) runAction(from BrowseID, a Action, play bool) {
	switch a.Kind {
	case ActGoto:
		m.openView(a.View)
	case ActOpenReciter:
		if play {
			m.playReciter(a.ID, selAll, 0, false, m.moshafFor(a.ID))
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
			r := &m.cat.Reciters[i]
			if r.Playable() && r.HasSurah(n) {
				m.playSurahAllReciters(n, r.ID)
				return
			}
		}
		m.flash(t("tui.noStreams"))
	case ActOpenCollection:
		if play {
			m.playCollection(a.Slug, 0, false)
		} else {
			m.showCollection(a.Slug)
		}
	case ActOpenGroup:
		m.showGroup(a.Slug)
	case ActPlayReciterSurah:
		sel := selFrom
		prev := m.enqueue
		if from == BSurDetail {
			sel = selSingle
			if prev == EnqReplace {
				m.enqueue = EnqPlayNow
			}
		}
		m.playReciter(a.ID, sel, a.N, false, m.moshafFor(a.ID))
		m.enqueue = prev
	case ActPlayReciterTrack:
		m.playReciter(a.ID, selTrack, a.N, false, m.moshafFor(a.ID))
	case ActPlayCollection:
		m.playCollection(a.Slug, a.N, false)
	case ActPlayStory:
		m.playStory(a.ID)
	}
}

func (m *Model) activate(id BrowseID, play bool) { m.runAction(id, m.b(id).Current(), play) }

func (m *Model) playAll(id BrowseID, shuffled bool) {
	b := m.b(id)
	switch v := b.View; {
	case v.Kind == ViewReciter && v.ID != 0:
		m.playReciter(v.ID, selAll, 0, shuffled, m.moshafFor(v.ID))
	case v.Kind == ViewCollection && v.Slug != "":
		m.playCollection(v.Slug, 0, shuffled)
	case v.Kind == ViewSurah:
		for _, r := range b.Rows {
			if r.Action.Kind == ActPlayReciterSurah {
				m.playSurahAllReciters(int(v.ID), r.Action.ID)
				if shuffled {
					m.shuffleQueue()
				}
				return
			}
		}
	default:
		a := b.Current()
		switch a.Kind {
		case ActOpenReciter:
			m.playReciter(a.ID, selAll, 0, shuffled, m.moshafFor(a.ID))
		case ActOpenCollection:
			m.playCollection(a.Slug, 0, shuffled)
		default:
			m.runAction(id, a, true)
		}
	}
}

func (m *Model) addToQueue(id BrowseID, all bool) {
	defer func() { m.enqueue = EnqReplace }()
	if all {
		m.enqueue = EnqAll
		m.playAll(id, false)
		return
	}
	m.enqueue = EnqOne
	a := m.b(id).Current()
	switch a.Kind {
	case ActOpenReciter, ActOpenCollection, ActOpenSurah:
		m.enqueue = EnqAll
	}
	m.runAction(id, a, true)
}

func (m *Model) toggleFavorite(id BrowseID) {
	kind, fid, title, ok := m.b(id).FavTarget(m.cat)
	if !ok {
		return
	}
	now := m.lib.ToggleFavorite(kind, fid, title)
	m.saveLibrary()
	if now {
		m.flash(t("tui.favorited", title))
	} else {
		m.flash(t("tui.unfavorited", title))
	}
	m.refreshAll()
}

func (m *Model) saveLibrary() {
	if err := m.lib.SaveTo(m.opt.LibraryPath); err != nil {
		m.flash(t("tui.saveFailed", err))
	}
}

func (m *Model) moshafFor(id int64) int {
	b := m.b(BRecDetail)
	if b.View.Kind == ViewReciter && b.View.ID == id {
		return b.MoshafIx
	}
	return 0
}

func (m *Model) cycleMoshaf() {
	id, ok := m.recSelected()
	if !ok {
		return
	}
	n := 1
	if r := m.cat.Reciter(id); r != nil {
		n = max(len(usableMoshafs(r)), 1)
	}
	b := m.b(BRecDetail)
	b.MoshafIx = (b.MoshafIx + 1) % n
	m.rebuild(BRecDetail)
}

func (m *Model) clickFilter(i int) {
	b := m.b(BRecList)
	switch i {
	case 0:
		b.Filters, b.Query = Filters{}, ""
		b.Rebuild(m.ctx())
		b.SelectFirst()
	case 1:
		b.CycleFilter("group", m.ctx())
	case 2:
		b.CycleFilter("country", m.ctx())
	default:
		b.CycleFilter("riwayah", m.ctx())
	}
	m.syncDetails()
}

// ---- Quranify resolution ----

type reciterSel int

const (
	selAll reciterSel = iota
	selFrom
	selTrack
	selSingle
)

func (m *Model) playReciter(id int64, sel reciterSel, arg int, shuffled bool, moshafIx int) {
	r := m.cat.Reciter(id)
	if r == nil {
		return
	}
	ms := usableMoshafs(r)
	var moshafID int64
	if sel == selSingle {
		order := ms
		if moshafIx < len(ms) {
			order = append([]*quranify.Moshaf{ms[moshafIx]}, ms...)
		}
		for _, mo := range order {
			if mo.Server == "" {
				continue
			}
			for _, s := range mo.SurahList {
				if int(s.SurahNumber) == arg {
					moshafID = int64(mo.ID)
					break
				}
			}
			if moshafID != 0 {
				break
			}
		}
	} else if moshafIx < len(ms) {
		moshafID = int64(ms[moshafIx].ID)
	}
	var surahs []int
	if sel == selSingle {
		surahs = []int{arg}
	}
	recent := &recentEntry{kind: "reciter", id: r.ID, title: r.Name}
	if sel == selSingle || sel == selFrom {
		recent.surah = arg
	}
	prepare := func(res *quranify.Resolution) int {
		switch sel {
		case selSingle:
			if len(res.Tracks) > 1 {
				res.Tracks = res.Tracks[:1]
			}
		case selFrom:
			for i, tr := range res.Tracks {
				if tr.Surah == arg {
					return i
				}
			}
		case selTrack:
			return arg
		}
		return 0
	}
	res := m.cat.ResolveWithMoshafs(r, r.Moshafs, surahs, moshafID)
	if res.OK() {
		start := prepare(&res)
		m.startResolution(res, start, shuffled, recent)
		return
	}
	m.flash(t("tui.loading"))
	cat, send, enq := m.cat, m.send, m.enqueue
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res := cat.ResolveReciterTracks(ctx, r, surahs, moshafID)
		start := prepare(&res)
		send(resolvedMsg{res: res, start: start, shuffle: shuffled, recent: recent, enqueue: enq})
	}()
}

func (m *Model) startResolution(res quranify.Resolution, start int, shuffled bool, recent *recentEntry) {
	switch {
	case res.OK():
		if recent != nil && (m.enqueue == EnqReplace || m.enqueue == EnqPlayNow) {
			m.lib.AddRecent(recent.kind, recent.id, recent.title, recent.surah)
			m.saveLibrary()
			m.rebuild(BHome)
			m.rebuild(BLibrary)
		}
		m.playTracks(res.Tracks, start, shuffled)
		if res.Message != "" {
			m.flash(res.Message)
		}
	case res.Status == quranify.Gated:
		m.flash(t("quranify.gated"))
	case res.Message != "":
		m.flash(res.Message)
	default:
		m.flash(t("tui.noStreams"))
	}
}

func (m *Model) playCollection(slug string, idx int, shuffled bool) {
	col := m.cat.Collection(slug)
	if col == nil {
		return
	}
	before := 0
	for _, tr := range col.Tracks[:min(idx, len(col.Tracks))] {
		if tr.AudioURL != "" {
			before++
		}
	}
	tracks, gated := quranify.CollectionTracks(col)
	if len(tracks) == 0 {
		if gated > 0 {
			m.flash(t("quranify.gated"))
		} else {
			m.flash(t("tui.noPublicTracks"))
		}
		return
	}
	if m.enqueue == EnqReplace || m.enqueue == EnqPlayNow {
		m.lib.AddRecent("collection", col.Slug, col.Title, 0)
		m.saveLibrary()
		m.rebuild(BHome)
		m.rebuild(BLibrary)
	}
	m.playTracks(tracks, before, shuffled)
}

func (m *Model) playStory(id int64) {
	for i := range m.cat.AudioStories {
		s := &m.cat.AudioStories[i]
		if s.ID != id {
			continue
		}
		lang := "en"
		if i18n.Current() == i18n.ID {
			lang = "id"
		}
		res := quranify.ResolveStoryPreview(s, lang)
		var recent *recentEntry
		if res.OK() {
			recent = &recentEntry{kind: "story", id: s.ID, title: s.Title}
		}
		m.startResolution(res, 0, false, recent)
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
		m.playReciter(startReciter, selSingle, surah, false, 0)
		return
	}
	if r := m.cat.Reciter(startReciter); r != nil && (m.enqueue == EnqReplace || m.enqueue == EnqPlayNow) {
		m.lib.AddRecent("reciter", r.ID, r.Name, surah)
		m.saveLibrary()
		m.rebuild(BHome)
	}
	m.playTracks(tracks, start, false)
}

func (m *Model) continueLast() {
	if len(m.lib.Recent) == 0 {
		m.flash(t("tui.noHistory"))
		return
	}
	f := m.lib.Recent[0]
	a := libAction(f)
	if a.Kind == ActOpenCollection {
		a = Action{Kind: ActPlayCollection, Slug: a.Slug}
	}
	if f.Kind == "qari" {
		m.continueQari(f)
		return
	}
	m.runAction(BHome, a, true)
}

// ---- queue ----

func (m *Model) playTracks(tracks []track.Track, start int, shuffled bool) {
	if len(tracks) == 0 {
		m.flash(t("tui.nothingToPlay"))
		return
	}
	start = min(max(start, 0), len(tracks)-1)
	c := m.controller()
	if m.enqueue == EnqPlayNow && m.queueLen() > 0 {
		tr := tracks[start]
		idx := c.Playlist.Index
		if cur, ok := c.Playlist.Current(); !ok || cur != tr {
			st := c.Engine.Status().State
			if st == player.Playing || st == player.Paused {
				idx++
			}
			idx = min(idx, len(c.Playlist.Tracks))
			c.Playlist.Tracks = append(c.Playlist.Tracks[:idx], append([]track.Track{tr}, c.Playlist.Tracks[idx:]...)...)
		}
		m.playIndex(idx)
		return
	}
	if m.enqueue == EnqOne || m.enqueue == EnqAll {
		add := tracks
		if m.enqueue == EnqOne {
			add = []track.Track{tracks[start]}
		}
		if m.queueLen() == 0 {
			c.Load(add, 0, c.Playlist.Mode)
			m.afterTrackChange()
		} else {
			c.Playlist.Append(add...)
		}
		if len(add) == 1 {
			m.flash(t("tui.queued", add[0].Label()))
		} else {
			m.flash(t("tui.queuedN", len(add)))
		}
		return
	}
	if shuffled {
		tracks = append([]track.Track(nil), tracks...)
		rand.Shuffle(len(tracks), func(i, j int) { tracks[i], tracks[j] = tracks[j], tracks[i] })
		start = 0
	}
	c.Load(tracks, start, c.Playlist.Mode)
	m.playIndex(start)
}

func (m *Model) playIndex(i int) {
	c := m.controller()
	tr, err := c.PlayIndex(i)
	if err != nil {
		m.flash(err.Error())
	} else if tr.Source != "" {
		m.flash(glyphPlay() + " " + tr.Label())
	}
	m.status = c.Engine.Status()
	m.afterTrackChange()
}

func (m *Model) afterTrackChange() {
	if m.ctl != nil {
		m.playList.select_(m.ctl.Playlist.Index)
		m.drawer.select_(m.ctl.Playlist.Index)
	}
	m.media.update(m)
	if m.sec == SecReading {
		return
	}
	if tr, ok := m.current(); ok && tr.Surah >= 1 && tr.Surah <= 114 {
		if m.text.surah != tr.Surah {
			m.text.surah, m.text.scroll, m.text.cursor = tr.Surah, 0, -1
		}
		m.requestVerses(tr.Surah)
	}
}

func (m *Model) queueRemove(i int) {
	if m.ctl == nil {
		return
	}
	if m.ctl.Playlist.Remove(i) {
		m.ctl.Engine.Stop()
	}
	m.playList.clampTo(m.queueLen())
	m.drawer.clampTo(m.queueLen())
	m.flash(t("tui.removed"))
}

func (m *Model) queueMove(i, delta int) {
	if m.ctl == nil {
		return
	}
	j := m.ctl.Playlist.Move(i, delta)
	m.playList.select_(j)
	m.drawer.select_(j)
}

func (m *Model) queueClear() {
	if m.ctl == nil {
		return
	}
	m.ctl.Playlist.ClearUpcoming()
	m.playList.clampTo(m.queueLen())
	m.flash(t("tui.upcomingCleared"))
}

func (m *Model) shuffleQueue() {
	if m.ctl == nil || m.queueLen() == 0 {
		return
	}
	m.ctl.Playlist.ShuffleUpcoming()
	m.flash(t("tui.shuffled"))
}

// ---- transport ----

func (m *Model) togglePause() {
	if m.ctl == nil || m.queueLen() == 0 {
		m.flash(t("tui.nothingToPlay"))
		return
	}
	st := m.ctl.Engine.Status().State
	if st == player.Idle || st == player.Stopped || st == player.Errored {
		m.playIndex(m.ctl.Playlist.Index)
		return
	}
	m.ctl.Engine.TogglePause()
	m.status = m.ctl.Engine.Status()
	m.media.update(m)
}

func (m *Model) next() {
	if m.ctl == nil {
		return
	}
	if m.ctl.Playlist.Index+1 < m.queueLen() {
		m.playIndex(m.ctl.Playlist.Index + 1)
	} else {
		m.flash(t("tui.endOfQueue"))
	}
}

func (m *Model) prevTrack() {
	if m.ctl == nil || m.queueLen() == 0 {
		return
	}
	if m.status.HasPos && m.status.Position > 5 {
		m.ctl.Engine.SeekTo(0)
		return
	}
	m.playIndex(max(m.ctl.Playlist.Index-1, 0))
}

func (m *Model) seek(secs float64) {
	if m.ctl != nil {
		m.ctl.Engine.Seek(secs)
		m.status = m.ctl.Engine.Status()
	}
}

func (m *Model) stop() {
	if m.ctl != nil {
		m.ctl.Engine.Stop()
		m.status = m.ctl.Engine.Status()
		m.media.update(m)
	}
}

func (m *Model) adjustVolume(d int) {
	c := m.controller()
	c.Engine.AdjustVolume(d)
	m.settings.Volume = c.Engine.Volume()
	m.status = c.Engine.Status()
	m.flash(t("tui.volume", m.settings.Volume))
}

func (m *Model) toggleMute() {
	c := m.controller()
	c.Engine.ToggleMute()
	m.status = c.Engine.Status()
	if c.Engine.Muted() {
		m.flash(t("tui.muted"))
	} else {
		m.flash(t("tui.unmuted"))
	}
}

func (m *Model) cycleRepeat() {
	c := m.controller()
	c.Playlist.Mode = c.Playlist.Mode.Next()
	m.flash(t("tui.mode", c.Playlist.Mode.Label()))
}

func (m *Model) cycleSpeed() {
	c := m.controller()
	if !c.Engine.SupportsSpeed() {
		m.flash(t("tui.speedNeedsMPV"))
		return
	}
	s := c.Engine.Speed()
	next := 0.75
	switch {
	case s < 0.9:
		next = 1
	case s < 1.1:
		next = 1.25
	case s < 1.4:
		next = 1.5
	}
	c.Engine.SetSpeed(next)
	m.flash(t("tui.speed", speedLabel(next)))
}

func speedLabel(s float64) string {
	if s == float64(int(s)) {
		return fmt.Sprintf("%.1f×", s)
	}
	return fmt.Sprintf("%g×", s)
}

func (m *Model) sleepMinutes() int {
	if m.sleepUntil.IsZero() {
		return 0
	}
	left := time.Until(m.sleepUntil)
	return max(int((left+time.Minute-1)/time.Minute), 1)
}

func (m *Model) cycleSleep() {
	next := 0
	switch cur := m.sleepMinutes(); {
	case cur == 0:
		next = 15
	case cur <= 15:
		next = 30
	case cur <= 30:
		next = 60
	}
	if next == 0 {
		m.sleepUntil = time.Time{}
		m.flash(t("tui.sleepOff"))
		return
	}
	m.sleepUntil = time.Now().Add(time.Duration(next) * time.Minute)
	m.flash(t("tui.sleepIn", next))
}

func (m *Model) setAmbient(src player.AmbientSource) {
	c := m.controller()
	if err := c.Engine.SetAmbient(src); err != nil {
		m.flash(err.Error())
		return
	}
	if src.IsZero() {
		m.flash(t("tui.ambientOff"))
	} else {
		m.flash(t("tui.ambientOn", src.Label()))
	}
}

func (m *Model) adjustAmbientVolume(d int) {
	c := m.controller()
	_, v := c.Engine.Ambient()
	c.Engine.SetAmbientVolume(v + d)
	_, v = c.Engine.Ambient()
	m.settings.AmbientVolume = v
	m.flash(t("tui.ambientVolume", v))
}

// ---- reading ----

func isMark(r rune) bool { return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) }

func ayahWeights(vs []text.Verse) []float64 {
	w := make([]float64, len(vs))
	for i, v := range vs {
		n := 0
		for _, r := range v.Arabic {
			if unicode.IsLetter(r) && !isMark(r) {
				n++
			}
		}
		w[i] = float64(n) + 6
	}
	return w
}

func introWeight(surah int) float64 {
	if surah == 1 || surah == 9 {
		return 0
	}
	return 45
}

// estimateAyah guesses the verse being recited from the playback position,
// weighting verses by their letter count.
func estimateAyah(vs []text.Verse, surah int, pos, dur float64) int {
	if len(vs) == 0 || dur <= 0 {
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

// ayahStart is the estimated start time of verse idx.
func ayahStart(vs []text.Verse, surah, idx int, dur float64) float64 {
	w := ayahWeights(vs)
	total := introWeight(surah)
	for _, x := range w {
		total += x
	}
	if total <= 0 {
		return 0
	}
	before := introWeight(surah)
	for _, x := range w[:min(idx, len(w))] {
		before += x
	}
	return max(before/total*dur, 0)
}

func (m *Model) readingIsPlaying() bool {
	if m.sec == SecReading {
		return false
	}
	tr, ok := m.current()
	return ok && tr.Surah == m.text.surah
}

func (m *Model) activeAyah() int {
	if !m.readingIsPlaying() || !m.status.HasPos || !m.status.HasDur {
		return -1
	}
	if m.status.State != player.Playing && m.status.State != player.Paused {
		return -1
	}
	return estimateAyah(m.verses[m.text.surah], m.text.surah, m.status.Position, m.status.Duration)
}

func (m *Model) gotoAyah(i int) {
	m.text.cursor = i
	m.text.follow = false
	if m.readingIsPlaying() && m.status.HasDur && m.ctl != nil {
		m.ctl.Engine.SeekTo(ayahStart(m.verses[m.text.surah], m.text.surah, i, m.status.Duration))
		m.text.follow = m.sec == SecNowPlaying
		m.text.cursor = -1
		if m.text.follow {
			m.text.cursor = i
		}
	}
}

func (m *Model) openReading(n int) {
	if n < 1 || n > quran.Count {
		return
	}
	m.text.surah, m.text.scroll, m.text.cursor = n, 0, -1
	m.setSection(SecReading)
}

func (m *Model) cycleDisplay() {
	a, i, e := m.text.showAR, m.text.showID, m.text.showEN
	primaryID := i18n.Current() == i18n.ID
	switch {
	case a && (primaryID && i && !e || !primaryID && e && !i):
		m.text.showAR, m.text.showID, m.text.showEN = true, true, true
	case a && i && e:
		m.text.showAR, m.text.showID, m.text.showEN = true, false, false
	case a && !i && !e:
		m.text.showAR, m.text.showID, m.text.showEN = false, primaryID, !primaryID
	default:
		m.defaultDisplay()
	}
}

// ---- MP3Quran ----

func (m *Model) qariList() []*mp3quran.Reciter {
	if m.mp3 == nil {
		return nil
	}
	var out []*mp3quran.Reciter
	for _, r := range m.mp3.Hits(m.qari.query) {
		if m.qari.complete && !r.HasComplete() {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (m *Model) surahReciter() *mp3quran.Reciter {
	if m.mp3 == nil || m.sur.reciter == 0 {
		return nil
	}
	r, ok := m.mp3.Reciter(m.sur.reciter)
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
	if m.sur.moshafIx < 0 {
		if p := r.Preferred(); p != nil {
			return p
		}
		return &r.Moshafs[0]
	}
	return &r.Moshafs[min(m.sur.moshafIx, len(r.Moshafs)-1)]
}

func (m *Model) pickQari(r *mp3quran.Reciter) {
	if m.sur.reciter != r.ID {
		m.sur = surahState{reciter: r.ID, moshafIx: -1, marked: map[int]bool{}}
	}
	m.focus[SecCollections] = FocusDetail
}

func (m *Model) playMP3(surahs []int, start int) {
	r, mo := m.surahReciter(), m.surahMoshaf()
	if r == nil || mo == nil {
		m.flash(t("tui.pickQari"))
		return
	}
	var tracks []track.Track
	for _, s := range surahs {
		if !mo.Has(s) {
			continue
		}
		tr, err := player.ResolveTrack(r, mo, s, m.settings.OutPath())
		if err != nil {
			m.flash(err.Error())
			return
		}
		tracks = append(tracks, tr)
	}
	if len(tracks) > 0 && (m.enqueue == EnqReplace || m.enqueue == EnqPlayNow) {
		s := 0
		if start < len(tracks) {
			s = tracks[start].Surah
		}
		m.lib.AddRecent("qari", r.ID, r.DisplayName(), s)
		m.saveLibrary()
		m.rebuild(BHome)
		m.rebuild(BLibrary)
	}
	m.playTracks(tracks, start, false)
}

func (m *Model) continueQari(f interface{ IntID() (int, bool) }) {
	m.flash(t("tui.loading"))
	m.ensureMP3()
	id, ok := f.IntID()
	if !ok || m.mp3 == nil {
		m.showCol(ColMP3)
		return
	}
	if r, ok := m.mp3.Reciter(int64(id)); ok {
		m.showCol(ColMP3)
		m.pickQari(r)
		if mo := m.surahMoshaf(); mo != nil {
			surah := 1
			if len(m.lib.Recent) > 0 && m.lib.Recent[0].Surah > 0 {
				surah = m.lib.Recent[0].Surah
			}
			list := mo.SurahList
			for i, s := range list {
				if s == surah {
					m.playMP3(list, i)
					return
				}
			}
			m.playMP3(list, 0)
		}
	}
}

// pick is a reciter and the surahs to fetch (nil = all).
type pick struct {
	reciter int64
	surahs  []int
}

func (m *Model) startDownloads(picks []pick) {
	if m.mp3 == nil {
		m.flash(t("tui.mp3NotLoaded"))
		return
	}
	if m.dl.running {
		m.flash(t("tui.downloadRunning"))
		return
	}
	if cache.Offline() {
		m.flash(t("download.offline"))
		return
	}
	out := m.settings.OutPath()
	var jobs []download.Job
	for _, p := range picks {
		r, ok := m.mp3.Reciter(p.reciter)
		if !ok {
			continue
		}
		mo := r.Preferred()
		if m.sur.reciter == p.reciter {
			mo = m.surahMoshaf()
		}
		if mo == nil {
			continue
		}
		list := p.surahs
		if list == nil {
			list = mo.SurahList
		} else {
			var keep []int
			for _, s := range list {
				if mo.Has(s) {
					keep = append(keep, s)
				}
			}
			list = keep
		}
		j, err := download.Plan(r, mo, list, out)
		if err != nil {
			m.flash(err.Error())
			continue
		}
		jobs = append(jobs, j...)
	}
	jobs = download.Dedup(jobs)
	if len(jobs) == 0 {
		m.flash(t("tui.nothingToDownload"))
		return
	}
	m.dl.items = make([]*dlItem, len(jobs))
	for i, j := range jobs {
		m.dl.items[i] = &dlItem{name: j.Display(), status: t("tui.dl.queued")}
	}
	m.dl.counts = nil
	m.dl.running = true
	m.dl.list = listState{}
	ctx, cancel := context.WithCancel(context.Background())
	m.dl.cancel = cancel
	m.flash(t("tui.downloading", len(jobs), filepath.Join(out, "audio")))
	m.setSection(SecLibrary)
	m.libSub = LibDownloads
	items, send := m.dl.items, m.send
	workers, minFree := m.settings.Workers, m.settings.MinFreeGB
	go func() {
		counts := download.Run(ctx, jobs, download.Options{Workers: workers, MinFreeGB: minFree, Progress: func(e download.Event) {
			if e.Kind == download.EventBytes {
				if e.Index >= 0 && e.Index < len(items) {
					items[e.Index].bytes.Add(e.Delta)
					if e.Expected > 0 {
						items[e.Index].expected.Store(e.Expected)
					}
				}
				return
			}
			send(dlEventMsg(e))
		}})
		send(dlDoneMsg(counts))
	}()
}

func (m *Model) onDownloadEvent(e download.Event) {
	if e.Index < 0 || e.Index >= len(m.dl.items) {
		if e.Kind == download.EventLog && e.Message != "" {
			m.flash(e.Message)
		}
		return
	}
	it := m.dl.items[e.Index]
	switch e.Kind {
	case download.EventStarted:
		it.status = t("tui.dl.downloading")
	case download.EventDone:
		it.done = true
		it.status = download.StatusLabel(e.Status)
		if e.Err != nil {
			it.failed = true
			it.status += ": " + e.Err.Error()
		} else if e.Status == httpx.Failed {
			it.failed = true
		}
	case download.EventLog:
		if e.Message != "" {
			m.flash(e.Message)
		}
	}
}

func (m *Model) stopDownloads() {
	if m.dl.cancel != nil && m.dl.running {
		m.dl.cancel()
		m.flash(t("tui.dl.stopping"))
	}
}
