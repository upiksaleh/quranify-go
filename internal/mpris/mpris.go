// Package mpris exposes playback to the desktop's media controls (MPRIS on
// Linux) so media keys, lock screens and headset buttons can control quranify.
package mpris

// Command is a request from the desktop.
type Command struct {
	Name string // play, pause, playpause, stop, next, previous, seek, position, volume, raise, quit
	Arg  float64
}

// State is what the desktop shows.
type State struct {
	Status   string // Playing, Paused or Stopped
	TrackID  string
	Title    string
	Artist   string
	Album    string
	Length   float64 // seconds; 0 when unknown
	Position float64 // seconds
	Volume   float64 // 0..1
	CanNext  bool
	CanPrev  bool
}

// Status values.
const (
	Playing = "Playing"
	Paused  = "Paused"
	Stopped = "Stopped"
)
