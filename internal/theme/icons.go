package theme

// Icon is an interface glyph.
type Icon int

// Icons.
const (
	IconPlay Icon = iota
	IconPause
	IconStop
	IconPrev
	IconNext
	IconShuffle
	IconRepeat
	IconNote
	IconStar
	IconStarOff
	IconDot
	IconRing
	IconLock
	IconOffline
	IconQueue
	IconBar
	IconDone
	IconRest
	IconKnob
	IconVolOn
	IconVolOff
	IconBack
	IconMore
	IconClose
	IconMoon
	IconEq
)

var icons = map[Icon][2]string{
	IconPlay: {"▶", ">"}, IconPause: {"❚❚", "||"}, IconStop: {"■", "#"}, IconPrev: {"‹‹", "<<"},
	IconNext: {"››", ">>"}, IconShuffle: {"⇄", "~"}, IconRepeat: {"↻", "@"}, IconNote: {"♪", "*"},
	IconStar: {"★", "*"}, IconStarOff: {"☆", "."}, IconDot: {"●", "*"}, IconRing: {"○", "o"},
	IconLock: {"◈", "$"}, IconOffline: {"⤓", "v"}, IconQueue: {"≡", "="}, IconBar: {"▍", "|"},
	IconDone: {"━", "="}, IconRest: {"─", "-"}, IconKnob: {"●", "o"}, IconVolOn: {"▮", "#"},
	IconVolOff: {"▯", "."}, IconBack: {"‹", "<"}, IconMore: {"›", ">"}, IconClose: {"✕", "x"},
	IconMoon: {"☾", "("}, IconEq: {"▁▃▅", "~"},
}

// Glyph returns the icon for the current icon set.
func Glyph(i Icon) string {
	if ASCII() {
		return icons[i][1]
	}
	return icons[i][0]
}
