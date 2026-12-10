package tui

// ListID names a list that can be clicked or scrolled.
type ListID int

// Lists.
const (
	ListHome ListID = iota
	ListRecList
	ListRecDetail
	ListSurList
	ListSurDetail
	ListColList
	ListColDetail
	ListGrpList
	ListGrpDetail
	ListStories
	ListQari
	ListQariSurah
	ListCatalog
	ListLibrary
	ListPlayQueue
	ListDownloads
	ListSettings
	ListReading
	ListDrawer
	ListPalette
	ListThemes
)

var browseLists = [browseCount]ListID{ListHome, ListRecList, ListRecDetail, ListSurList, ListSurDetail,
	ListColList, ListColDetail, ListGrpList, ListGrpDetail, ListStories, ListLibrary}

func (id BrowseID) list() ListID { return browseLists[id] }

func browseFromList(l ListID) (BrowseID, bool) {
	for i, x := range browseLists {
		if x == l {
			return BrowseID(i), true
		}
	}
	return 0, false
}

// Act is a button in a header or pane.
type Act int

// Buttons.
const (
	ActReadSurah Act = iota
	ActListenSurah
	ActPlaySelectedQari
	ActQueueSelectedQari
	ActPlayAllBtn
	ActShuffleBtn
	ActAddAll
	ActFavorite
	ActBack
	ActContinue
	ActDownload
	ActFollow
	ActCloseOverlay
	ActToggleArabic
	ActToggleID
	ActToggleEN
	ActModeContinuous
	ActModeRepeatOne
	ActModeOff
	ActClearQueue
	// ActSeeAll is "See all ›" on Home; Hit.N is the home section.
	ActSeeAll
	ActSearch
)

// Ctrl is a player control.
type Ctrl int

// Player controls.
const (
	CtrlPrev Ctrl = iota
	CtrlPlay
	CtrlNext
	CtrlStop
	CtrlShuffle
	CtrlRepeat
	CtrlVolDown
	CtrlVolUp
	CtrlQueue
	CtrlOpen
	CtrlMute
	CtrlSpeed
	CtrlSleep
	CtrlAmbient
	// CtrlAmbientPick picks ambient choice Hit.N.
	CtrlAmbientPick
	// CtrlAmbientVolume changes the ambient volume by Hit.N.
	CtrlAmbientVolume
	CtrlRetry
)

// HitType is the kind of a clickable region.
type HitType int

// Region kinds.
const (
	HitBrand HitType = iota
	HitSection
	HitNowPlaying
	HitPalette
	HitLang
	HitSubTab
	HitFilter
	HitRiwayat
	HitAction
	HitTable
	HitRow
	HitArea
	HitCtrl
	HitProgress
	HitVolume
	HitQueueRemove
	HitQueueUp
	HitQueueDown
	HitAbsorb
)

// Hit is a clickable region's meaning. N is an index or amount; for tables
// the other fields describe the rows.
type Hit struct {
	Type       HitType
	N          int
	Act        Act
	Ctrl       Ctrl
	List       ListID
	Offset     int
	HeaderRows int
	Border     bool
	RowH       int
	Rows       int
	Skip       []int
	Max        int
}

func (h Hit) same(o Hit) bool {
	return h.Type == o.Type && h.N == o.N && h.Act == o.Act && h.Ctrl == o.Ctrl && h.List == o.List &&
		h.Offset == o.Offset && h.HeaderRows == o.HeaderRows && h.Border == o.Border && h.RowH == o.RowH &&
		h.Rows == o.Rows && h.Max == o.Max && len(h.Skip) == len(o.Skip)
}

// HitKind is what a click resolves to. Row is set for HitRow, Ratio for
// HitProgress, Level and Max for HitVolume.
type HitKind struct {
	Type  HitType
	N     int
	Act   Act
	Ctrl  Ctrl
	List  ListID
	Row   int
	Ratio float64
	Level int
	Max   int
}

// Region is a rectangle with its meaning.
type Region struct {
	Rect Rect
	Hit  Hit
}

type viewport struct {
	offset  int
	sel     int
	hasSel  bool
	len     int
	visible int
}

// Span is the rows the selected item occupies on a virtual page; Bottom is
// exclusive and Head is its section title row or -1.
type Span struct{ Top, Bottom, Head int }

// Hits is the click map of a frame plus the scroll position of every list.
type Hits struct {
	Regions []Region
	views   map[ListID]*viewport
}

// wheelRows is the rows scrolled per wheel notch.
const wheelRows = 3

// doubleClickMS is the double click interval.
const doubleClickMS = 400

func newHits() *Hits { return &Hits{views: map[ListID]*viewport{}} }

// nextFrame starts a frame's map keeping scroll positions.
func (h *Hits) nextFrame() *Hits { return &Hits{views: h.views} }

// viewOffset is the first visible row of list for this frame.
func (h *Hits) viewOffset(list ListID, sel, n, visible int) int {
	var sp *Span
	if sel < n {
		sp = &Span{sel, sel + 1, -1}
	}
	return h.viewOffsetSpan(list, sel, sp, n, visible)
}

// viewOffsetSpan moves the stored viewport only as far as needed to show the
// selection, and only when the selection, length or height changed since the
// last frame, so wheel scrolling sticks.
func (h *Hits) viewOffsetSpan(list ListID, sel int, sp *Span, n, visible int) int {
	v, ok := h.views[list]
	if !ok {
		v = &viewport{}
		h.views[list] = v
	}
	maxOff := max(n-visible, 0)
	off := v.offset
	changed := !v.hasSel || v.sel != sel || v.len != n || v.visible != visible
	if sp != nil && changed && visible > 0 {
		if sp.Top < off {
			off = sp.Top
			if sp.Head >= 0 && sp.Head <= sp.Top && sp.Bottom-sp.Head <= visible {
				off = sp.Head
			}
		} else if sp.Bottom > off+visible {
			off = min(max(sp.Bottom-visible, 0), sp.Top)
		}
	}
	off = min(off, maxOff)
	*v = viewport{offset: off, sel: sel, hasSel: true, len: n, visible: visible}
	return off
}

// scrollView scrolls list by delta rows; false when it did not move.
func (h *Hits) scrollView(list ListID, delta int) bool {
	v, ok := h.views[list]
	if !ok {
		return false
	}
	maxOff := max(v.len-v.visible, 0)
	off := min(max(v.offset+delta, 0), maxOff)
	moved := off != v.offset
	v.offset = off
	return moved
}

// listAt is the topmost list under x,y for the wheel.
func (h *Hits) listAt(x, y int) (ListID, bool) {
	for i := len(h.Regions) - 1; i >= 0; i-- {
		r := h.Regions[i]
		if !r.Rect.Contains(x, y) {
			continue
		}
		switch r.Hit.Type {
		case HitTable, HitRow, HitArea:
			return r.Hit.List, true
		case HitAbsorb:
			return 0, false
		}
	}
	return 0, false
}

func (h *Hits) push(r Rect, hit Hit) {
	if r.W > 0 && r.H > 0 {
		h.Regions = append(h.Regions, Region{r, hit})
	}
}

// at is the topmost target under x,y.
func (h *Hits) at(x, y int) (HitKind, bool) {
	for i := len(h.Regions) - 1; i >= 0; i-- {
		if k, ok := kindAt(h.Regions[i], x, y); ok {
			return k, true
		}
	}
	return HitKind{}, false
}

func (h *Hits) rectOf(hit Hit) (Rect, bool) {
	for i := len(h.Regions) - 1; i >= 0; i-- {
		if h.Regions[i].Hit.same(hit) {
			return h.Regions[i].Rect, true
		}
	}
	return Rect{}, false
}

// rowRect is the rectangle of row index of list, when visible.
func (h *Hits) rowRect(list ListID, index int) (Rect, bool) {
	if r, ok := h.rectOf(Hit{Type: HitRow, List: list, N: index}); ok {
		return r, true
	}
	for i := len(h.Regions) - 1; i >= 0; i-- {
		r := h.Regions[i]
		t := r.Hit
		if t.Type != HitTable || t.List != list || index >= t.Rows || index < t.Offset {
			continue
		}
		b := 0
		if t.Border {
			b = 1
		}
		rh := max(t.RowH, 1)
		y := r.Rect.Y + b + t.HeaderRows + (index-t.Offset)*rh
		bottom := r.Rect.Bottom() - b
		if y < bottom {
			return Rect{r.Rect.X + b, y, max(r.Rect.W-2*b, 0), min(rh, bottom-y)}, true
		}
	}
	return Rect{}, false
}

func (h *Hits) progressRect() (Rect, bool) { return h.rectOf(Hit{Type: HitProgress}) }

func (h *Hits) progressRatioAt(x int) (float64, bool) {
	r, ok := h.progressRect()
	if !ok {
		return 0, false
	}
	return progressRatio(r, x), true
}

func progressRatio(r Rect, x int) float64 {
	if r.W <= 1 {
		return 0
	}
	dx := float64(max(x-r.X, 0))
	return min(max(dx/float64(r.W-1), 0), 1)
}

// tableRowIndex is the data row at y of a table.
func tableRowIndex(area Rect, offset, headerRows int, border bool, rowH, rows, y int) (int, bool) {
	b := 0
	if border {
		b = 1
	}
	if area.H <= 2*b || area.W <= 2*b {
		return 0, false
	}
	innerY, innerBottom := area.Y+b, area.Bottom()-b
	if y < innerY || y >= innerBottom {
		return 0, false
	}
	rel := y - innerY
	if rel < headerRows {
		return 0, false
	}
	index := offset + (rel-headerRows)/max(rowH, 1)
	return index, index < rows
}

func kindAt(r Region, x, y int) (HitKind, bool) {
	if !r.Rect.Contains(x, y) {
		return HitKind{}, false
	}
	h := r.Hit
	k := HitKind{Type: h.Type, N: h.N, Act: h.Act, Ctrl: h.Ctrl, List: h.List}
	switch h.Type {
	case HitTable:
		idx, ok := tableRowIndex(r.Rect, h.Offset, h.HeaderRows, h.Border, h.RowH, h.Rows, y)
		for _, s := range h.Skip {
			if s == idx {
				ok = false
			}
		}
		if ok {
			k.Type, k.Row = HitRow, idx
		} else {
			k.Type = HitArea
		}
	case HitRow:
		k.Row = h.N
	case HitProgress:
		k.Ratio = progressRatio(r.Rect, x)
	case HitVolume:
		w := max(r.Rect.W, 1)
		rel := max(x-r.Rect.X, 0) + 1
		k.Level = min((rel*h.Max+w-1)/w, h.Max)
		k.Max = h.Max
	}
	return k, true
}
