package player

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/upiksaleh/quranify-go/internal/download"
	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/policy"
	"github.com/upiksaleh/quranify-go/internal/quran"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// StreamURL is the MP3Quran URL of a surah ({server}NNN.mp3).
func StreamURL(server string, surah int) (string, error) {
	if !strings.HasSuffix(server, "/") {
		server += "/"
	}
	u := fmt.Sprintf("%s%03d.mp3", server, surah)
	if err := policy.CheckPlayable(u, false); err != nil {
		return "", err
	}
	return u, nil
}

func nonEmptyFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

// FindLocal looks for NNN.mp3 of a moshaf below root in the download layout
// (root/audio/<folder>/NNN.mp3), a flat layout or any folder starting with
// "<reciter id>_<moshaf id>_".
func FindLocal(root string, r *mp3quran.Reciter, m *mp3quran.Moshaf, surah int) (string, bool) {
	if root == "" {
		return "", false
	}
	if _, err := os.Stat(root); err != nil {
		return "", false
	}
	name := fmt.Sprintf("%03d.mp3", surah)
	folder := download.FolderName(r, m)
	for _, c := range []string{filepath.Join(root, "audio", folder, name), filepath.Join(root, folder, name), filepath.Join(root, name)} {
		if nonEmptyFile(c) {
			if abs, err := filepath.Abs(c); err == nil {
				return abs, true
			}
			return c, true
		}
	}
	prefix := fmt.Sprintf("%d_%d_", r.ID, m.ID)
	for _, base := range []string{filepath.Join(root, "audio"), root} {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		var hits []string
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
				if p := filepath.Join(base, e.Name(), name); nonEmptyFile(p) {
					hits = append(hits, p)
				}
			}
		}
		sort.Strings(hits)
		if len(hits) > 0 {
			return hits[0], true
		}
	}
	return "", false
}

// ResolveTrack prefers a downloaded file under localDir and streams from
// MP3Quran otherwise.
func ResolveTrack(r *mp3quran.Reciter, m *mp3quran.Moshaf, surah int, localDir string) (track.Track, error) {
	source, origin := "", track.Local
	if p, ok := FindLocal(localDir, r, m, surah); ok {
		source = p
	} else {
		u, err := StreamURL(m.Server, surah)
		if err != nil {
			return track.Track{}, err
		}
		source, origin = u, track.Stream
	}
	s, _ := quran.Get(surah)
	return track.Track{ReciterID: r.ID, ReciterName: r.DisplayName(), MoshafID: m.ID, MoshafName: m.Name, Surah: surah,
		SurahName: s.Name, SurahNameAr: s.Arabic, Source: source, Origin: origin, Riwayah: m.Riwayah, Style: m.Style}, nil
}

// FormatTime renders seconds as m:ss or h:mm:ss ("--:--" when unknown).
func FormatTime(secs float64, ok bool) string {
	if !ok || secs < 0 {
		return "--:--"
	}
	s := int(secs)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ProgressBar draws a text progress bar of the given width.
func ProgressBar(pos, dur float64, ok bool, width int) string {
	if width <= 0 {
		return ""
	}
	filled := 0
	if ok && dur > 0 {
		filled = min(int(float64(width)*min(pos/dur, 1)), width)
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}
