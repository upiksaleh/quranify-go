//go:build windows

package media

// System Media Transport Controls need a window handle. A terminal program
// has none of its own (and the console window belongs to the terminal), so a
// hidden message-only style window is created on the main thread, which is
// initialised as a single-threaded apartment. Pump dispatches that thread's
// messages without blocking. Button events arrive on WinRT threads through
// agile delegates and are only queued.
//
// WinRT is called directly through COM vtables with package syscall, so the
// build needs no C compiler.

import (
	"math"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// BackendName is the OS media controls on this system.
const BackendName = "SMTC"

var (
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	combase  = windows.NewLazySystemDLL("combase.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procCoInitializeEx                = ole32.NewProc("CoInitializeEx")
	procCoCreateFreeThreadedMarshaler = ole32.NewProc("CoCreateFreeThreadedMarshaler")
	procRoGetActivationFactory        = combase.NewProc("RoGetActivationFactory")
	procRoActivateInstance            = combase.NewProc("RoActivateInstance")
	procWindowsCreateString           = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString           = combase.NewProc("WindowsDeleteString")
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procPeekMessageW                  = user32.NewProc("PeekMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procGetModuleHandleW              = kernel32.NewProc("GetModuleHandleW")
)

var (
	iidIUnknown       = guid{0x00000000, 0x0000, 0x0000, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIMarshal       = guid{0x00000003, 0x0000, 0x0000, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIAgileObject   = guid{0x94ea2b94, 0xe9cc, 0x49e0, [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
	iidSMTCInterop    = guid{0xddb0472d, 0xc911, 0x4a1f, [8]byte{0x86, 0xd9, 0xdc, 0x3d, 0x71, 0xa9, 0x5f, 0x5a}}
	iidSMTC           = guid{0x99fa3ff4, 0x1742, 0x42a6, [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
	iidSMTC2          = guid{0xea98d2f6, 0x7f3c, 0x4af2, [8]byte{0xa5, 0x86, 0x72, 0x88, 0x98, 0x08, 0xef, 0xb1}}
	iidMusicProps2    = guid{0x00368462, 0x97d3, 0x44b9, [8]byte{0xb0, 0x0f, 0x00, 0x8a, 0xfc, 0xef, 0xaf, 0x18}}
	iidTimelineProps  = guid{0x5125316a, 0xc3a2, 0x475b, [8]byte{0x85, 0x07, 0x93, 0x53, 0x4d, 0xc8, 0x8f, 0x15}}
	iidButtonHandler  = buttonHandlerIID()
	iidPositionHandle = positionHandlerIID()
)

// Vtable slots (IUnknown takes 0–2, IInspectable 3–5).
const (
	vQueryInterface = 0
	vRelease        = 2

	// ISystemMediaTransportControls
	vSetPlaybackStatus     = 7
	vDisplayUpdater        = 8
	vSetIsEnabled          = 11
	vSetIsPlayEnabled      = 13
	vSetIsStopEnabled      = 15
	vSetIsPauseEnabled     = 17
	vSetIsFastForwardEnabl = 21
	vSetIsRewindEnabled    = 23
	vSetIsPreviousEnabled  = 25
	vSetIsNextEnabled      = 27
	vAddButtonPressed      = 32
	vRemoveButtonPressed   = 33
	// ISystemMediaTransportControls2
	vUpdateTimeline     = 12
	vAddPositionRequest = 13
	vRemovePositionReq  = 14
	// ISystemMediaTransportControlsDisplayUpdater
	vSetType         = 7
	vMusicProperties = 12
	vUpdaterUpdate   = 17
	// IMusicDisplayProperties
	vSetTitle  = 7
	vSetArtist = 11
	// IMusicDisplayProperties2
	vSetAlbumTitle = 7
	// ISystemMediaTransportControlsTimelineProperties
	vSetStartTime   = 7
	vSetEndTime     = 9
	vSetMinSeekTime = 11
	vSetMaxSeekTime = 13
	vSetPosition    = 15
	// event args
	vGetButton            = 6
	vGetRequestedPosition = 6
)

// comObj is a COM interface pointer owned by Windows.
type comObj struct{ vtbl *[64]uintptr }

func (o *comObj) call(slot int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

func (o *comObj) hr(slot int, args ...uintptr) error {
	if r := uint32(o.call(slot, args...)); r&0x80000000 != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func (o *comObj) release() {
	if o != nil {
		o.call(vRelease)
	}
}

func (o *comObj) query(iid *guid) (*comObj, error) {
	var out *comObj
	if err := o.hr(vQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); err != nil {
		return nil, err
	}
	return out, nil
}

// timeSpan passes a WinRT TimeSpan (100 ns ticks) by value.
func timeSpan(secs float64) []uintptr {
	return i64(int64(math.Round(math.Max(secs, 0) * 1e7)))
}

// i64 passes a 64-bit value by value (two stack slots on 32-bit Windows).
func i64(v int64) []uintptr {
	if unsafe.Sizeof(uintptr(0)) == 4 {
		return []uintptr{uintptr(uint32(v)), uintptr(uint32(uint64(v) >> 32))}
	}
	return []uintptr{uintptr(v)}
}

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

type hstring uintptr

func newHString(s string) (hstring, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		u, _ = windows.UTF16FromString("")
	}
	var h hstring
	n := len(u) - 1
	var p *uint16
	if n > 0 {
		p = &u[0]
	}
	if r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(p)), uintptr(n), uintptr(unsafe.Pointer(&h))); uint32(r)&0x80000000 != 0 {
		return 0, syscall.Errno(r)
	}
	return h, nil
}

func (h hstring) free() {
	if h != 0 {
		procWindowsDeleteString.Call(uintptr(h))
	}
}

// delegate is a TypedEventHandler implemented in Go. It is agile: Windows
// may invoke it on any thread.
type delegate struct {
	vtbl   *[4]uintptr
	refs   int32
	iid    guid
	ftm    *comObj
	invoke func(args *comObj)
}

var (
	delegateVtbl = [4]uintptr{
		syscall.NewCallback(delegateQueryInterface),
		syscall.NewCallback(delegateAddRef),
		syscall.NewCallback(delegateRelease),
		syscall.NewCallback(delegateInvoke),
	}
	// delegates keeps every handler reachable for the life of the process,
	// since Windows may still hold one after it is removed.
	delegatesMu sync.Mutex
	delegates   []*delegate
)

func delegateQueryInterface(this *delegate, riid *guid, ppv **comObj) uintptr {
	switch *riid {
	case this.iid, iidIUnknown, iidIAgileObject:
		*ppv = (*comObj)(unsafe.Pointer(this))
		atomic.AddInt32(&this.refs, 1)
		return 0
	case iidIMarshal:
		if this.ftm != nil {
			return this.ftm.call(vQueryInterface, uintptr(unsafe.Pointer(riid)), uintptr(unsafe.Pointer(ppv)))
		}
	}
	*ppv = nil
	return 0x80004002 // E_NOINTERFACE
}

func delegateAddRef(this *delegate) uintptr { return uintptr(atomic.AddInt32(&this.refs, 1)) }

func delegateRelease(this *delegate) uintptr {
	n := atomic.AddInt32(&this.refs, -1)
	if n < 0 {
		atomic.StoreInt32(&this.refs, 0)
		n = 0
	}
	return uintptr(n)
}

func delegateInvoke(this *delegate, _ *comObj, args *comObj) uintptr {
	if args != nil {
		this.invoke(args)
	}
	return 0
}

func newDelegate(iid guid, invoke func(*comObj)) *delegate {
	d := &delegate{vtbl: &delegateVtbl, refs: 1, iid: iid, invoke: invoke}
	var ftm *comObj
	if r, _, _ := procCoCreateFreeThreadedMarshaler.Call(uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&ftm))); r == 0 {
		d.ftm = ftm
	}
	delegatesMu.Lock()
	delegates = append(delegates, d)
	delegatesMu.Unlock()
	return d
}

type smtc struct {
	hwnd          uintptr
	ctl, ctl2     *comObj
	updater       *comObj
	timeline      *comObj
	buttonToken   int64
	positionToken int64
	hasDuration   bool
}

const (
	wsOverlappedWindow = 0x00cf0000
	cwUseDefault       = 0x80000000
	pmRemove           = 1
	coinitApartment    = 2

	smtcStopped = 2
	smtcPlaying = 3
	smtcPaused  = 4
	musicType   = 1
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

var registerClass sync.Once

// hiddenWindow creates the never-shown window SMTC is attached to.
func hiddenWindow() (uintptr, error) {
	className, _ := windows.UTF16PtrFromString("QuranifyMediaControls")
	title, _ := windows.UTF16PtrFromString("Quranify")
	instance, _, _ := procGetModuleHandleW.Call(0)
	registerClass.Do(func() {
		wc := wndClassEx{wndProc: procDefWindowProcW.Addr(), instance: instance, className: className}
		wc.size = uint32(unsafe.Sizeof(wc))
		// A failure here (for instance a class left by an earlier start)
		// shows up as CreateWindowExW failing.
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
	hwnd, _, _ := procCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, cwUseDefault, cwUseDefault,
		0, 0, instance, 0)
	if hwnd == 0 {
		return 0, reason{"HWND gagal dibuat", "could not create a window"}
	}
	return hwnd, nil
}

func startBackend(emit func(Cmd)) (be backend, err error) {
	// S_FALSE (already initialised) and RPC_E_CHANGED_MODE are fine: the
	// thread already has an apartment.
	procCoInitializeEx.Call(0, coinitApartment)
	hwnd, err := hiddenWindow()
	if err != nil {
		return nil, err
	}
	s := &smtc{hwnd: hwnd}
	defer func() {
		if err != nil {
			s.close()
		}
	}()

	name, err := newHString("Windows.Media.SystemMediaTransportControls")
	if err != nil {
		return nil, err
	}
	var interop *comObj
	r, _, _ := procRoGetActivationFactory.Call(uintptr(name), uintptr(unsafe.Pointer(&iidSMTCInterop)), uintptr(unsafe.Pointer(&interop)))
	name.free()
	if uint32(r)&0x80000000 != 0 {
		return nil, syscall.Errno(r)
	}
	err = interop.hr(6, hwnd, uintptr(unsafe.Pointer(&iidSMTC)), uintptr(unsafe.Pointer(&s.ctl)))
	interop.release()
	if err != nil {
		s.ctl = nil
		return nil, err
	}
	if s.ctl2, err = s.ctl.query(&iidSMTC2); err != nil {
		return nil, err
	}
	for _, slot := range []int{vSetIsEnabled, vSetIsPlayEnabled, vSetIsPauseEnabled, vSetIsStopEnabled,
		vSetIsNextEnabled, vSetIsPreviousEnabled, vSetIsFastForwardEnabl, vSetIsRewindEnabled} {
		if err = s.ctl.hr(slot, 1); err != nil {
			return nil, err
		}
	}
	if err = s.ctl.hr(vDisplayUpdater, uintptr(unsafe.Pointer(&s.updater))); err != nil {
		return nil, err
	}
	if err = s.updater.hr(vSetType, musicType); err != nil {
		return nil, err
	}

	cls, err := newHString("Windows.Media.SystemMediaTransportControlsTimelineProperties")
	if err != nil {
		return nil, err
	}
	var insp *comObj
	r, _, _ = procRoActivateInstance.Call(uintptr(cls), uintptr(unsafe.Pointer(&insp)))
	cls.free()
	if uint32(r)&0x80000000 != 0 {
		return nil, syscall.Errno(r)
	}
	s.timeline, err = insp.query(&iidTimelineProps)
	insp.release()
	if err != nil {
		return nil, err
	}

	buttons := newDelegate(iidButtonHandler, func(args *comObj) {
		var b int32
		if args.hr(vGetButton, uintptr(unsafe.Pointer(&b))) != nil {
			return
		}
		switch b {
		case 0:
			emit(Cmd{Kind: Play})
		case 1:
			emit(Cmd{Kind: Pause})
		case 2:
			emit(Cmd{Kind: Stop})
		case 4:
			emit(Cmd{Kind: SeekBy, Secs: SeekStep})
		case 5:
			emit(Cmd{Kind: SeekBy, Secs: -SeekStep})
		case 6:
			emit(Cmd{Kind: Next})
		case 7:
			emit(Cmd{Kind: Prev})
		}
	})
	if err = s.ctl.hr(vAddButtonPressed, uintptr(unsafe.Pointer(buttons)), uintptr(unsafe.Pointer(&s.buttonToken))); err != nil {
		return nil, err
	}
	position := newDelegate(iidPositionHandle, func(args *comObj) {
		var t int64
		if args.hr(vGetRequestedPosition, uintptr(unsafe.Pointer(&t))) != nil {
			return
		}
		emit(Cmd{Kind: SetPosition, Secs: math.Max(float64(t)/1e7, 0)})
	})
	if err = s.ctl2.hr(vAddPositionRequest, uintptr(unsafe.Pointer(position)), uintptr(unsafe.Pointer(&s.positionToken))); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *smtc) setMetadata(np NowPlaying) error {
	var props *comObj
	if err := s.updater.hr(vMusicProperties, uintptr(unsafe.Pointer(&props))); err != nil {
		return err
	}
	defer props.release()
	setText := func(o *comObj, slot int, v string) error {
		h, err := newHString(v)
		if err != nil {
			return err
		}
		defer h.free()
		return o.hr(slot, uintptr(h))
	}
	if err := setText(props, vSetTitle, np.Title); err != nil {
		return err
	}
	if err := setText(props, vSetArtist, np.Artist); err != nil {
		return err
	}
	if p2, err := props.query(&iidMusicProps2); err == nil {
		err = setText(p2, vSetAlbumTitle, np.Album)
		p2.release()
		if err != nil {
			return err
		}
	}
	d, ok := np.duration()
	s.hasDuration = ok
	if ok {
		for _, f := range []struct {
			slot int
			secs float64
		}{{vSetStartTime, 0}, {vSetMinSeekTime, 0}, {vSetEndTime, d}, {vSetMaxSeekTime, d}} {
			if err := s.timeline.hr(f.slot, timeSpan(f.secs)...); err != nil {
				return err
			}
		}
		if err := s.ctl2.hr(vUpdateTimeline, uintptr(unsafe.Pointer(s.timeline))); err != nil {
			return err
		}
	}
	return s.updater.hr(vUpdaterUpdate)
}

func (s *smtc) setPlayback(np NowPlaying) error {
	status := uintptr(smtcStopped)
	switch np.State {
	case Playing:
		status = smtcPlaying
	case Paused:
		status = smtcPaused
	}
	if err := s.ctl.hr(vSetPlaybackStatus, status); err != nil {
		return err
	}
	if p, ok := np.progress(); ok {
		if err := s.timeline.hr(vSetPosition, timeSpan(p)...); err != nil {
			return err
		}
		return s.ctl2.hr(vUpdateTimeline, uintptr(unsafe.Pointer(s.timeline)))
	}
	return nil
}

// setVolume does nothing: SMTC has no volume.
func (s *smtc) setVolume(int) error { return nil }

// pump dispatches pending window messages for this thread.
func (s *smtc) pump() {
	var m msg
	for range 64 {
		if r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove); r == 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (s *smtc) close() {
	if s.ctl != nil {
		s.ctl.call(vSetIsEnabled, boolArg(false))
		if s.buttonToken != 0 {
			s.ctl.call(vRemoveButtonPressed, i64(s.buttonToken)...)
		}
	}
	if s.ctl2 != nil && s.positionToken != 0 {
		s.ctl2.call(vRemovePositionReq, i64(s.positionToken)...)
	}
	s.timeline.release()
	s.updater.release()
	s.ctl2.release()
	s.ctl.release()
	s.timeline, s.updater, s.ctl2, s.ctl = nil, nil, nil, nil
	if s.hwnd != 0 {
		procDestroyWindow.Call(s.hwnd)
		s.hwnd = 0
	}
}
