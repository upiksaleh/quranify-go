// Package rtl prepares Arabic text for terminals that do not shape or
// reorder right-to-left text themselves: it selects contextual letter forms,
// applies lam-alef ligatures and lays words out in visual order.
package rtl

import "unicode"

// forms holds isolated, final, initial and medial presentation forms. Zero
// means the form does not exist (the letter does not join on that side).
type forms [4]rune

const (
	isolated = iota
	final
	initial
	medial
)

var letters = map[rune]forms{
	0x0621: {0xFE80, 0, 0, 0},
	0x0622: {0xFE81, 0xFE82, 0, 0},
	0x0623: {0xFE83, 0xFE84, 0, 0},
	0x0624: {0xFE85, 0xFE86, 0, 0},
	0x0625: {0xFE87, 0xFE88, 0, 0},
	0x0626: {0xFE89, 0xFE8A, 0xFE8B, 0xFE8C},
	0x0627: {0xFE8D, 0xFE8E, 0, 0},
	0x0628: {0xFE8F, 0xFE90, 0xFE91, 0xFE92},
	0x0629: {0xFE93, 0xFE94, 0, 0},
	0x062A: {0xFE95, 0xFE96, 0xFE97, 0xFE98},
	0x062B: {0xFE99, 0xFE9A, 0xFE9B, 0xFE9C},
	0x062C: {0xFE9D, 0xFE9E, 0xFE9F, 0xFEA0},
	0x062D: {0xFEA1, 0xFEA2, 0xFEA3, 0xFEA4},
	0x062E: {0xFEA5, 0xFEA6, 0xFEA7, 0xFEA8},
	0x062F: {0xFEA9, 0xFEAA, 0, 0},
	0x0630: {0xFEAB, 0xFEAC, 0, 0},
	0x0631: {0xFEAD, 0xFEAE, 0, 0},
	0x0632: {0xFEAF, 0xFEB0, 0, 0},
	0x0633: {0xFEB1, 0xFEB2, 0xFEB3, 0xFEB4},
	0x0634: {0xFEB5, 0xFEB6, 0xFEB7, 0xFEB8},
	0x0635: {0xFEB9, 0xFEBA, 0xFEBB, 0xFEBC},
	0x0636: {0xFEBD, 0xFEBE, 0xFEBF, 0xFEC0},
	0x0637: {0xFEC1, 0xFEC2, 0xFEC3, 0xFEC4},
	0x0638: {0xFEC5, 0xFEC6, 0xFEC7, 0xFEC8},
	0x0639: {0xFEC9, 0xFECA, 0xFECB, 0xFECC},
	0x063A: {0xFECD, 0xFECE, 0xFECF, 0xFED0},
	0x0641: {0xFED1, 0xFED2, 0xFED3, 0xFED4},
	0x0642: {0xFED5, 0xFED6, 0xFED7, 0xFED8},
	0x0643: {0xFED9, 0xFEDA, 0xFEDB, 0xFEDC},
	0x0644: {0xFEDD, 0xFEDE, 0xFEDF, 0xFEE0},
	0x0645: {0xFEE1, 0xFEE2, 0xFEE3, 0xFEE4},
	0x0646: {0xFEE5, 0xFEE6, 0xFEE7, 0xFEE8},
	0x0647: {0xFEE9, 0xFEEA, 0xFEEB, 0xFEEC},
	0x0648: {0xFEED, 0xFEEE, 0, 0},
	0x0649: {0xFEEF, 0xFEF0, 0xFBE8, 0xFBE9},
	0x064A: {0xFEF1, 0xFEF2, 0xFEF3, 0xFEF4},
	0x0671: {0xFB50, 0xFB51, 0, 0},
	0x067E: {0xFB56, 0xFB57, 0xFB58, 0xFB59},
	0x0686: {0xFB7A, 0xFB7B, 0xFB7C, 0xFB7D},
	0x0698: {0xFB8A, 0xFB8B, 0, 0},
	0x06A4: {0xFB6A, 0xFB6B, 0xFB6C, 0xFB6D},
	0x06A9: {0xFB8E, 0xFB8F, 0xFB90, 0xFB91},
	0x06AF: {0xFB92, 0xFB93, 0xFB94, 0xFB95},
	0x06CC: {0xFBFC, 0xFBFD, 0xFBFE, 0xFBFF},
}

// lamAlef maps the alef that follows a lam to the isolated ligature; the
// final form is the next code point.
var lamAlef = map[rune]rune{0x0622: 0xFEF5, 0x0623: 0xFEF7, 0x0625: 0xFEF9, 0x0627: 0xFEFB, 0x0671: 0xFEFB}

const (
	tatweel = 0x0640
	zwj     = 0x200D
)

// IsMark reports whether r is a combining mark (harakat, Quranic annotation
// signs); marks are transparent for joining.
func IsMark(r rune) bool {
	switch {
	case r == 0x0670,
		r >= 0x0610 && r < 0x061B,
		r >= 0x064B && r < 0x0660,
		r >= 0x06D6 && r <= 0x06ED && r != 0x06E5 && r != 0x06E6,
		r >= 0x08D3 && r < 0x0900:
		return true
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}

// IsMushafMark reports whether r is a Quranic annotation sign (U+06D6-U+06ED).
func IsMushafMark(r rune) bool { return r >= 0x06D6 && r <= 0x06ED }

// IsPresentationForm reports whether r is an Arabic presentation form.
func IsPresentationForm(r rune) bool {
	return r >= 0xFB50 && r < 0xFD3E || r >= 0xFD40 && r < 0xFE00 || r >= 0xFE70 && r < 0xFEFF
}

type cluster struct {
	base  rune
	marks []rune
}

func joinsBefore(r rune) bool { // can connect to the following letter
	if r == tatweel || r == zwj {
		return true
	}
	f, ok := letters[r]
	return ok && f[initial] != 0
}

func joinsAfter(r rune) bool { // can connect to the preceding letter
	if r == tatweel || r == zwj {
		return true
	}
	f, ok := letters[r]
	return ok && f[final] != 0
}

// Reshape replaces Arabic letters with their contextual presentation forms
// and applies lam-alef ligatures. The result is still in logical order.
func Reshape(s string) string {
	var cs []cluster
	for _, r := range s {
		if IsMark(r) && len(cs) > 0 {
			cs[len(cs)-1].marks = append(cs[len(cs)-1].marks, r)
			continue
		}
		cs = append(cs, cluster{base: r})
	}
	out := make([]rune, 0, len(s))
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		prevJoins := i > 0 && joinsBefore(cs[i-1].base) && isArabicLetter(c.base)
		if c.base == 0x0644 && i+1 < len(cs) {
			if lig, ok := lamAlef[cs[i+1].base]; ok {
				if prevJoins {
					lig++
				}
				out = append(out, lig)
				out = append(out, c.marks...)
				out = append(out, cs[i+1].marks...)
				i++
				continue
			}
		}
		f, ok := letters[c.base]
		if !ok {
			out = append(out, c.base)
			out = append(out, c.marks...)
			continue
		}
		nextJoins := i+1 < len(cs) && joinsAfter(cs[i+1].base) && f[initial] != 0
		form := isolated
		switch {
		case prevJoins && nextJoins && f[medial] != 0:
			form = medial
		case prevJoins && f[final] != 0:
			form = final
		case nextJoins && f[initial] != 0:
			form = initial
		}
		r := f[form]
		if r == 0 {
			r = f[isolated]
		}
		out = append(out, r)
		out = append(out, c.marks...)
	}
	return string(out)
}

func isArabicLetter(r rune) bool {
	_, ok := letters[r]
	return ok || r == tatweel
}
