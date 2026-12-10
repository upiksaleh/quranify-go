package rtl

import (
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
)

var mirrors = map[rune]rune{'(': ')', ')': '(', '[': ']', ']': '[', '{': '}', '}': '{', '<': '>', '>': '<', '«': '»', '»': '«', 0xFD3E: 0xFD3F, 0xFD3F: 0xFD3E}

type class int

const (
	clsR class = iota
	clsL
	clsN
)

func classify(r rune) class {
	switch {
	case r >= '0' && r <= '9', r >= 0x0660 && r <= 0x0669, r >= 0x06F0 && r <= 0x06F9:
		return clsL // numbers keep left-to-right digit order
	case r >= 0x0590 && r <= 0x08FF, r >= 0xFB1D && r <= 0xFDFF, r >= 0xFE70 && r <= 0xFEFF:
		return clsR
	case unicode.IsLetter(r):
		return clsL
	}
	return clsN
}

type run struct {
	text string
	ltr  bool
}

// VisualOrder lays out a single line of mostly right-to-left text for a
// left-to-right terminal: runs are reversed, characters inside right-to-left
// runs are reversed by grapheme cluster and brackets are mirrored, while
// numbers and Latin words keep their order.
func VisualOrder(s string) string {
	if s == "" {
		return s
	}
	type unit struct {
		g   string
		cls class
	}
	var units []unit
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		g := gr.Str()
		units = append(units, unit{g, classify([]rune(g)[0])})
	}
	// Resolve neutrals: between two LTR units they are LTR, otherwise RTL.
	for i := range units {
		if units[i].cls != clsN {
			continue
		}
		prev, next := clsR, clsR
		for j := i - 1; j >= 0; j-- {
			if units[j].cls != clsN {
				prev = units[j].cls
				break
			}
		}
		for j := i + 1; j < len(units); j++ {
			if units[j].cls != clsN {
				next = units[j].cls
				break
			}
		}
		if prev == clsL && next == clsL {
			units[i].cls = clsL
		} else {
			units[i].cls = -1
		}
	}
	var runs []run
	for _, u := range units {
		ltr := u.cls == clsL
		if len(runs) > 0 && runs[len(runs)-1].ltr == ltr {
			runs[len(runs)-1].text += u.g
			continue
		}
		runs = append(runs, run{u.g, ltr})
	}
	var b strings.Builder
	for i := len(runs) - 1; i >= 0; i-- {
		r := runs[i]
		if r.ltr {
			b.WriteString(r.text)
			continue
		}
		var gs []string
		g := uniseg.NewGraphemes(r.text)
		for g.Next() {
			gs = append(gs, g.Str())
		}
		for j := len(gs) - 1; j >= 0; j-- {
			rs := []rune(gs[j])
			if len(rs) == 1 {
				if m, ok := mirrors[rs[0]]; ok {
					b.WriteRune(m)
					continue
				}
			}
			b.WriteString(gs[j])
		}
	}
	return b.String()
}
