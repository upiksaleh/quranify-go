// Package track describes a playable recitation.
package track

import (
	"fmt"

	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/policy"
)

// Origin is where a track's audio comes from.
type Origin string

// Origins.
const (
	Local    Origin = "local"
	Stream   Origin = "stream"
	Quranify Origin = "quranify"
)

// Track is one item of a play queue. Source is a local path or a URL.
type Track struct {
	ReciterID   int64  `json:"reciter_id"`
	ReciterName string `json:"reciter_name"`
	MoshafID    int64  `json:"moshaf_id"`
	MoshafName  string `json:"moshaf_name"`
	Surah       int    `json:"surah"`
	SurahName   string `json:"surah_name"`
	SurahNameAr string `json:"surah_name_ar"`
	Source      string `json:"source"`
	Origin      Origin `json:"origin"`
	Riwayah     string `json:"riwayah,omitempty"`
	Style       string `json:"style,omitempty"`
}

// IsQuranify reports whether the track streams Quranify media.
func (t Track) IsQuranify() bool {
	return t.Origin == Quranify || policy.IsQuranifyMedia(t.Source)
}

// OriginLabel is the localised description of the origin.
func (t Track) OriginLabel() string {
	switch {
	case t.Origin == Local:
		return i18n.T("origin.local")
	case t.IsQuranify():
		return i18n.T("origin.quranify")
	}
	return i18n.T("origin.stream")
}

// Title is the surah name or a generic fallback.
func (t Track) Title() string {
	if t.SurahName != "" {
		return t.SurahName
	}
	if t.Surah > 0 {
		return fmt.Sprintf("Surah %d", t.Surah)
	}
	return t.ReciterName
}

// Label is a one-line description used in logs and lists.
func (t Track) Label() string {
	if t.Surah <= 0 {
		return fmt.Sprintf("%s  ·  %s  (%s)", t.ReciterName, t.Title(), t.OriginLabel())
	}
	return fmt.Sprintf("%s  ·  %03d %s  (%s)", t.ReciterName, t.Surah, t.Title(), t.OriginLabel())
}
