//go:build darwin

package media

// MPRemoteCommandCenter delivers commands on the main queue, so a terminal
// process needs (1) an NSApplication that has finished launching and (2) a
// main-thread run loop that keeps turning. There is no AppKit loop here, so
// Pump drains NSApp events and runs CFRunLoopRunInMode(…, 0, true) once
// without blocking. The activation policy is Accessory: no Dock icon and no
// focus taken from the terminal (QURANIFY_MEDIA_MACOS_POLICY=regular for
// testing). The program locks its main goroutine to the main thread, and the
// interface calls every method from there.
//
// Everything goes through the Objective-C runtime with purego, so the build
// needs no C compiler.

import (
	"math"
	"os"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// BackendName is the OS media controls on this system.
const BackendName = "Now Playing"

const (
	rtldFlags = purego.RTLD_GLOBAL | purego.RTLD_NOW

	// MPNowPlayingPlaybackState
	mpPlaying = 1
	mpPaused  = 2
	mpStopped = 3

	// MPRemoteCommandHandlerStatus
	mpSuccess       = 0
	mpCommandFailed = 200
)

var (
	loadOnce sync.Once
	loadErr  error

	poolPush           func() uintptr
	poolPop            func(uintptr)
	cfRunLoopRunInMode func(mode uintptr, seconds float64, returnAfter bool) int32
	cfDefaultMode      uintptr
	nsDefaultMode      objc.ID

	keyTitle, keyArtist, keyAlbum, keyDuration, keyElapsed objc.ID
)

// global reads the pointer stored in an exported global variable.
func global(lib uintptr, name string) (uintptr, error) {
	addr, err := purego.Dlsym(lib, name)
	if err != nil {
		return 0, err
	}
	p := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	return *(*uintptr)(p), nil
}

func load() error {
	loadOnce.Do(func() {
		libobjc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", rtldFlags)
		if err != nil {
			loadErr = err
			return
		}
		purego.RegisterLibFunc(&poolPush, libobjc, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&poolPop, libobjc, "objc_autoreleasePoolPop")
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", rtldFlags); err != nil {
			loadErr = reason{"AppKit tidak tersedia", "AppKit is not available"}
			return
		}
		foundation, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", rtldFlags)
		if err != nil {
			loadErr = err
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", rtldFlags)
		if err != nil {
			loadErr = err
			return
		}
		mp, err := purego.Dlopen("/System/Library/Frameworks/MediaPlayer.framework/MediaPlayer", rtldFlags)
		if err != nil {
			loadErr = reason{"MediaPlayer tidak tersedia", "MediaPlayer is not available"}
			return
		}
		purego.RegisterLibFunc(&cfRunLoopRunInMode, cf, "CFRunLoopRunInMode")
		var ns uintptr
		for _, g := range []struct {
			lib  uintptr
			name string
			dst  *uintptr
		}{
			{cf, "kCFRunLoopDefaultMode", &cfDefaultMode},
			{foundation, "NSDefaultRunLoopMode", &ns},
			{mp, "MPMediaItemPropertyTitle", (*uintptr)(&keyTitle)},
			{mp, "MPMediaItemPropertyArtist", (*uintptr)(&keyArtist)},
			{mp, "MPMediaItemPropertyAlbumTitle", (*uintptr)(&keyAlbum)},
			{mp, "MPMediaItemPropertyPlaybackDuration", (*uintptr)(&keyDuration)},
			{mp, "MPNowPlayingInfoPropertyElapsedPlaybackTime", (*uintptr)(&keyElapsed)},
		} {
			v, err := global(g.lib, g.name)
			if err != nil {
				loadErr = err
				return
			}
			*g.dst = v
		}
		nsDefaultMode = objc.ID(ns)
	})
	return loadErr
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

type nowPlayingMac struct {
	app    objc.ID
	blocks []objc.Block
}

// remoteCommands are the commands handled, as MPRemoteCommandCenter getters.
var remoteCommands = []string{
	"togglePlayPauseCommand", "playCommand", "pauseCommand",
	"previousTrackCommand", "nextTrackCommand", "changePlaybackPositionCommand",
}

func startBackend(emit func(Cmd)) (backend, error) {
	if err := load(); err != nil {
		return nil, err
	}
	pool := poolPush()
	defer poolPop(pool)
	if !objc.Send[bool](class("NSThread"), sel("isMainThread")) {
		return nil, reason{"bukan utas utama", "not on the main thread"}
	}
	if class("NSApplication") == 0 {
		return nil, reason{"AppKit tidak tersedia", "AppKit is not available"}
	}
	app := class("NSApplication").Send(sel("sharedApplication"))
	if app == 0 {
		return nil, reason{"NSApplication gagal", "NSApplication failed"}
	}
	if class("MPRemoteCommandCenter") == 0 || class("MPNowPlayingInfoCenter") == 0 {
		return nil, reason{"MediaPlayer tidak tersedia", "MediaPlayer is not available"}
	}
	// NSApplicationActivationPolicyRegular = 0, Accessory = 1
	policy := 1
	if strings.EqualFold(os.Getenv("QURANIFY_MEDIA_MACOS_POLICY"), "regular") {
		policy = 0
	}
	objc.Send[bool](app, sel("setActivationPolicy:"), policy)
	app.Send(sel("finishLaunching"))

	n := &nowPlayingMac{app: app}
	center := class("MPRemoteCommandCenter").Send(sel("sharedCommandCenter"))
	handler := func(c Cmd) objc.Block {
		b := objc.NewBlock(func(_ objc.Block, _ objc.ID) int {
			emit(c)
			return mpSuccess
		})
		n.blocks = append(n.blocks, b)
		return b
	}
	attach := func(getter string, b objc.Block, enabled bool) {
		cmd := center.Send(sel(getter))
		cmd.Send(sel("setEnabled:"), enabled)
		cmd.Send(sel("addTargetWithHandler:"), b)
	}
	attach("togglePlayPauseCommand", handler(Cmd{Kind: Toggle}), true)
	attach("playCommand", handler(Cmd{Kind: Play}), true)
	attach("pauseCommand", handler(Cmd{Kind: Pause}), true)
	attach("previousTrackCommand", handler(Cmd{Kind: Prev}), true)
	attach("nextTrackCommand", handler(Cmd{Kind: Next}), true)
	position := objc.NewBlock(func(_ objc.Block, ev objc.ID) int {
		p := objc.Send[float64](ev, sel("positionTime"))
		if math.IsNaN(p) || math.IsInf(p, 0) {
			return mpCommandFailed
		}
		emit(Cmd{Kind: SetPosition, Secs: math.Max(p, 0)})
		return mpSuccess
	})
	n.blocks = append(n.blocks, position)
	attach("changePlaybackPositionCommand", position, true)
	// Shuffle is not offered: the command stays disabled and refuses requests
	// that reach it anyway.
	shuffle := objc.NewBlock(func(_ objc.Block, _ objc.ID) int { return mpCommandFailed })
	n.blocks = append(n.blocks, shuffle)
	attach("changeShuffleModeCommand", shuffle, false)
	return n, nil
}

func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), strings.ReplaceAll(s, "\x00", ""))
}

func nsNumber(f float64) objc.ID {
	return class("NSNumber").Send(sel("numberWithDouble:"), f)
}

func infoCenter() objc.ID {
	return class("MPNowPlayingInfoCenter").Send(sel("defaultCenter"))
}

func (n *nowPlayingMac) setMetadata(np NowPlaying) error {
	pool := poolPush()
	defer poolPop(pool)
	info := class("NSMutableDictionary").Send(sel("dictionary"))
	set := func(v objc.ID, key objc.ID) { info.Send(sel("setObject:forKey:"), v, key) }
	if np.Title != "" {
		set(nsString(np.Title), keyTitle)
	}
	if np.Artist != "" {
		set(nsString(np.Artist), keyArtist)
	}
	if np.Album != "" {
		set(nsString(np.Album), keyAlbum)
	}
	if d, ok := np.duration(); ok {
		set(nsNumber(d), keyDuration)
	}
	infoCenter().Send(sel("setNowPlayingInfo:"), info)
	return nil
}

func (n *nowPlayingMac) setPlayback(np NowPlaying) error {
	pool := poolPush()
	defer poolPop(pool)
	center := infoCenter()
	state := uint(mpStopped)
	switch np.State {
	case Playing:
		state = mpPlaying
	case Paused:
		state = mpPaused
	}
	center.Send(sel("setPlaybackState:"), state)
	if p, ok := np.progress(); ok {
		info := class("NSMutableDictionary").Send(sel("dictionary"))
		if prev := center.Send(sel("nowPlayingInfo")); prev != 0 {
			info.Send(sel("addEntriesFromDictionary:"), prev)
		}
		info.Send(sel("setObject:forKey:"), nsNumber(p), keyElapsed)
		center.Send(sel("setNowPlayingInfo:"), info)
	}
	return nil
}

// setVolume does nothing: Now Playing has no volume.
func (n *nowPlayingMac) setVolume(int) error { return nil }

// pump drains NSApp's event queue without waiting, then turns the run loop
// once.
func (n *nowPlayingMac) pump() {
	pool := poolPush()
	defer poolPop(pool)
	past := class("NSDate").Send(sel("distantPast"))
	next, send := sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), sel("sendEvent:")
	for range 64 {
		ev := objc.Send[objc.ID](n.app, next, uint64(math.MaxUint64), past, nsDefaultMode, true)
		if ev == 0 {
			break
		}
		n.app.Send(send, ev)
	}
	cfRunLoopRunInMode(cfDefaultMode, 0, true)
}

func (n *nowPlayingMac) close() {
	pool := poolPush()
	defer poolPop(pool)
	center := class("MPRemoteCommandCenter").Send(sel("sharedCommandCenter"))
	for _, getter := range append(remoteCommands, "changeShuffleModeCommand") {
		cmd := center.Send(sel(getter))
		cmd.Send(sel("setEnabled:"), false)
		cmd.Send(sel("removeTarget:"), objc.ID(0))
	}
	for _, b := range n.blocks {
		b.Release()
	}
	n.blocks = nil
}
