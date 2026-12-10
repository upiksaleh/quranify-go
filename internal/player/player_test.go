package player

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/track"
)

func tracks(n int) []track.Track {
	out := make([]track.Track, n)
	for i := range out {
		out[i] = track.Track{Surah: i + 1}
	}
	return out
}

func TestPlaylist(t *testing.T) {
	p := Playlist{Tracks: tracks(4), Index: 1}
	if p.NextIndex() != 2 {
		t.Fatal("continuous")
	}
	p.Mode = RepeatOne
	if p.NextIndex() != 1 {
		t.Fatal("repeat one")
	}
	p.Mode = PlayOnce
	if p.NextIndex() != -1 || p.Mode.Next() != Continuous {
		t.Fatal("play once")
	}
	p.Mode = Continuous
	if j := p.Move(1, 2); j != 3 || p.Index != 3 || p.Tracks[3].Surah != 2 {
		t.Fatalf("move current: %d %d", j, p.Index)
	}
	p.Move(0, 1)
	if p.Index != 3 {
		t.Fatal("move other")
	}
	if !p.Remove(3) || p.Index != 2 {
		t.Fatal("remove current")
	}
	p.Index = 0
	p.ClearUpcoming()
	if len(p.Tracks) != 1 {
		t.Fatal("clear upcoming")
	}
}

func TestArgsAndHelpers(t *testing.T) {
	a := strings.Join(MPVArgs("/tmp/x.sock", "null", 150), " ")
	for _, want := range []string{"--cache-on-disk=no", "--volume=100", "--ao=null", "--stream-record=", "--input-ipc-server=/tmp/x.sock"} {
		if !strings.Contains(a, want) {
			t.Errorf("mpv args miss %s", want)
		}
	}
	if got := FallbackArgs("mpg123", "a.mp3", 50, 10); strings.Join(got, " ") != "-q -f 16384 -k 382 a.mp3" {
		t.Errorf("mpg123: %v", got)
	}
	if got := FallbackArgs("ffplay", "a.mp3", 50, 0); got[len(got)-1] != "a.mp3" || strings.Contains(strings.Join(got, " "), "-ss") {
		t.Errorf("ffplay: %v", got)
	}
	if FormatTime(75, true) != "1:15" || FormatTime(3700, true) != "1:01:40" || FormatTime(0, false) != "--:--" {
		t.Error("FormatTime")
	}
	if ProgressBar(5, 10, true, 4) != "██░░" {
		t.Error("ProgressBar")
	}
	if _, err := StreamURL("https://media.quranify.pro/x/", 1); err == nil {
		t.Error("StreamURL must refuse Quranify")
	}
	if u, _ := StreamURL("https://server8.mp3quran.net/afs", 1); u != "https://server8.mp3quran.net/afs/001.mp3" {
		t.Error(u)
	}
	if p, ok := ParsePreset("Hujan"); !ok || p != Rain {
		t.Error("ParsePreset")
	}
}

func TestFindLocal(t *testing.T) {
	root := t.TempDir()
	r := &mp3quran.Reciter{ID: 123, NameEN: "Mishary Alafasy"}
	m := &mp3quran.Moshaf{ID: 7, Style: "murattal", Server: "https://server8.mp3quran.net/afs/"}
	dir := filepath.Join(root, "audio", "123_7_old-name")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "001.mp3"), []byte("x"), 0o644)
	if p, ok := FindLocal(root, r, m, 1); !ok || !strings.HasSuffix(p, filepath.Join("123_7_old-name", "001.mp3")) {
		t.Fatalf("FindLocal: %q", p)
	}
	tr, err := ResolveTrack(r, m, 2, root)
	if err != nil || tr.Origin != track.Stream || tr.SurahName != "Al-Baqarah" {
		t.Fatalf("%+v %v", tr, err)
	}
}

func writeWAV(t *testing.T, path string, secs float64) {
	const rate = 8000
	n := int(rate * secs)
	buf := make([]byte, 44+2*n)
	copy(buf, "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+2*n))
	copy(buf[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1)
	binary.LittleEndian.PutUint16(buf[22:], 1)
	binary.LittleEndian.PutUint32(buf[24:], rate)
	binary.LittleEndian.PutUint32(buf[28:], rate*2)
	binary.LittleEndian.PutUint16(buf[32:], 2)
	binary.LittleEndian.PutUint16(buf[34:], 16)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(2*n))
	for i := 0; i < n; i++ {
		v := int16(3000 * math.Sin(2*math.Pi*440*float64(i)/rate))
		binary.LittleEndian.PutUint16(buf[44+2*i:], uint16(v))
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEngineWithMPV(t *testing.T) {
	if _, err := exec.LookPath("mpv"); err != nil {
		t.Skip("mpv not installed")
	}
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	writeWAV(t, a, 1.2)
	writeWAV(t, b, 1.2)
	e := NewEngine("mpv", "null", 50)
	defer e.Close()
	c := &Controller{Engine: e}
	c.Load([]track.Track{{Source: a, Origin: track.Local}, {Source: b, Origin: track.Local}}, 0, Continuous)
	if _, err := c.PlayIndex(0); err != nil {
		t.Fatal(err)
	}
	e.SetVolume(30)
	e.SetSpeed(1.5)
	e.TogglePause()
	if st := e.Status(); st.State != Paused || st.Volume != 30 || st.Speed != 1.5 {
		t.Fatalf("status %+v", st)
	}
	e.TogglePause()
	if onDisk, ok := e.CacheOnDisk(); !ok || onDisk {
		t.Fatal("mpv must not cache on disk")
	}
	advanced := false
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if e.EOF() {
			_, ok, err := c.OnEOF()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			advanced = true
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !advanced || c.Playlist.Index != 1 {
		t.Fatalf("queue did not advance (index %d)", c.Playlist.Index)
	}
	if st := e.Status(); st.State != Stopped {
		t.Fatalf("expected stop at end, got %+v", st)
	}
}

func TestOfflineRefusesStreams(t *testing.T) {
	t.Setenv("QURANIFY_OFFLINE", "1")
	e := NewEngine("", "null", 50)
	defer e.Close()
	if err := e.Play("https://server.example/001.mp3", 0, false); !errors.Is(err, ErrOfflineStream) {
		t.Fatalf("Play(remote) offline = %v", err)
	}
	if !IsRemote("HTTPS://x/y.mp3") || IsRemote("/home/u/001.mp3") {
		t.Fatal("IsRemote")
	}
}
