package player

import (
	"math/rand/v2"

	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// RepeatMode controls what happens when a track ends.
type RepeatMode int

// Repeat modes, in the order the interface cycles through them.
const (
	Continuous RepeatMode = iota // play the next track
	RepeatOne                    // repeat the current track
	PlayOnce                     // stop after the current track
)

// Next cycles Continuous -> RepeatOne -> PlayOnce -> Continuous.
func (m RepeatMode) Next() RepeatMode { return (m + 1) % 3 }

// Label is the localised mode name.
func (m RepeatMode) Label() string {
	switch m {
	case RepeatOne:
		return i18n.T("repeat.one")
	case PlayOnce:
		return i18n.T("repeat.off")
	}
	return i18n.T("repeat.continuous")
}

// Playlist is the play queue.
type Playlist struct {
	Tracks []track.Track
	Index  int
	Mode   RepeatMode
}

// Current returns the current track.
func (p *Playlist) Current() (track.Track, bool) {
	if p.Index < 0 || p.Index >= len(p.Tracks) {
		return track.Track{}, false
	}
	return p.Tracks[p.Index], true
}

// NextIndex is the track to play when the current one ends (-1 for none).
func (p *Playlist) NextIndex() int {
	switch {
	case len(p.Tracks) == 0:
		return -1
	case p.Mode == RepeatOne:
		return p.Index
	case p.Mode == PlayOnce || p.Index+1 >= len(p.Tracks):
		return -1
	}
	return p.Index + 1
}

// Append adds tracks to the end.
func (p *Playlist) Append(ts ...track.Track) { p.Tracks = append(p.Tracks, ts...) }

// Remove deletes track i and reports whether it was the current one.
func (p *Playlist) Remove(i int) bool {
	if i < 0 || i >= len(p.Tracks) {
		return false
	}
	p.Tracks = append(p.Tracks[:i], p.Tracks[i+1:]...)
	wasCurrent := i == p.Index
	if i < p.Index {
		p.Index--
	}
	p.Index = min(p.Index, max(len(p.Tracks)-1, 0))
	return wasCurrent
}

// Move shifts track i by delta and returns its new index.
func (p *Playlist) Move(i, delta int) int {
	n := len(p.Tracks)
	if i < 0 || i >= n {
		return -1
	}
	j := min(max(i+delta, 0), n-1)
	if j == i {
		return i
	}
	t := p.Tracks[i]
	p.Tracks = append(p.Tracks[:i], p.Tracks[i+1:]...)
	p.Tracks = append(p.Tracks[:j], append([]track.Track{t}, p.Tracks[j:]...)...)
	switch {
	case p.Index == i:
		p.Index = j
	case i < p.Index && j >= p.Index:
		p.Index--
	case i > p.Index && j <= p.Index:
		p.Index++
	}
	return j
}

// ShuffleUpcoming shuffles the tracks after the current one.
func (p *Playlist) ShuffleUpcoming() {
	start := min(p.Index+1, len(p.Tracks))
	rest := p.Tracks[start:]
	rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
}

// ClearUpcoming removes the tracks after the current one.
func (p *Playlist) ClearUpcoming() {
	if p.Index+1 < len(p.Tracks) {
		p.Tracks = p.Tracks[:p.Index+1]
	}
}

// Controller couples a playlist with the engine.
type Controller struct {
	Engine   *Engine
	Playlist Playlist
	LastErr  error
}

// Load replaces the queue.
func (c *Controller) Load(ts []track.Track, start int, mode RepeatMode) {
	c.Playlist = Playlist{Tracks: ts, Index: min(max(start, 0), max(len(ts)-1, 0)), Mode: mode}
}

// PlayIndex plays track i.
func (c *Controller) PlayIndex(i int) (track.Track, error) {
	if len(c.Playlist.Tracks) == 0 {
		return track.Track{}, nil
	}
	c.Playlist.Index = min(max(i, 0), len(c.Playlist.Tracks)-1)
	t := c.Playlist.Tracks[c.Playlist.Index]
	c.LastErr = c.Engine.Play(t.Source, 0, t.IsQuranify())
	return t, c.LastErr
}

// Next plays the next track; ok is false at the end of the queue.
func (c *Controller) Next() (track.Track, bool, error) {
	if c.Playlist.Index+1 >= len(c.Playlist.Tracks) {
		return track.Track{}, false, nil
	}
	t, err := c.PlayIndex(c.Playlist.Index + 1)
	return t, true, err
}

// Prev plays the previous track (or restarts the first).
func (c *Controller) Prev() (track.Track, error) {
	return c.PlayIndex(max(c.Playlist.Index-1, 0))
}

// OnEOF advances according to the repeat mode; ok is false when playback
// stopped at the end.
func (c *Controller) OnEOF() (track.Track, bool, error) {
	i := c.Playlist.NextIndex()
	if i < 0 {
		c.Engine.Stop()
		return track.Track{}, false, nil
	}
	t, err := c.PlayIndex(i)
	return t, true, err
}
