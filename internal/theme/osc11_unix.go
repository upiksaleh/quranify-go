//go:build unix

package theme

import (
	"bytes"
	"os"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// queryOSC11 asks the terminal for its background colour. The query is
// followed by a DA1 request: terminals that do not know OSC 11 still answer
// DA1, which ends the wait early. It gives up after 200 ms.
func queryOSC11() (Kind, bool) {
	in, out := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(in) || !term.IsTerminal(out) {
		return Dark, false
	}
	state, err := term.MakeRaw(in)
	if err != nil {
		return Dark, false
	}
	defer term.Restore(in, state)
	if _, err := os.Stdout.WriteString("\x1b]11;?\x1b\\\x1b[c"); err != nil {
		return Dark, false
	}
	deadline := time.Now().Add(200 * time.Millisecond)
	var got []byte
	buf := make([]byte, 256)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		fds := []unix.PollFd{{Fd: int32(in), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, int(left.Milliseconds())+1)
		if err != nil || n <= 0 {
			break
		}
		r, err := unix.Read(in, buf)
		if err != nil || r <= 0 {
			break
		}
		got = append(got, buf[:r]...)
		// The DA1 reply "ESC [ ? … c" marks the end.
		if i := bytes.Index(got, []byte("\x1b[?")); i >= 0 && bytes.IndexByte(got[i:], 'c') >= 0 {
			break
		}
		if len(got) > 4096 {
			break
		}
	}
	return KindFromOSC11(string(got))
}
