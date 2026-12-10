package media

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
)

// guid is a COM/WinRT interface id.
type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func (g guid) String() string {
	return fmt.Sprintf("%08x-%04x-%04x-%x-%x", g.Data1, g.Data2, g.Data3, g.Data4[:2], g.Data4[2:])
}

// winrtPinterfaceNS is the namespace for ids of parameterized WinRT types.
var winrtPinterfaceNS = [16]byte{0x11, 0xf4, 0x7a, 0xd5, 0x7b, 0x73, 0x42, 0xc0, 0xab, 0xae, 0x87, 0x8b, 0x1e, 0x16, 0xad, 0xee}

// pinterfaceIID derives the id of a parameterized WinRT interface (such as a
// TypedEventHandler) from its type signature: a version 5 UUID over the
// WinRT namespace.
func pinterfaceIID(signature string) guid {
	h := sha1.New()
	h.Write(winrtPinterfaceNS[:])
	h.Write([]byte(signature))
	sum := h.Sum(nil)
	sum[6] = sum[6]&0x0f | 0x50
	sum[8] = sum[8]&0x3f | 0x80
	var g guid
	g.Data1 = binary.BigEndian.Uint32(sum[0:4])
	g.Data2 = binary.BigEndian.Uint16(sum[4:6])
	g.Data3 = binary.BigEndian.Uint16(sum[6:8])
	copy(g.Data4[:], sum[8:16])
	return g
}

// Signatures of the SMTC event handlers.
const (
	sigTypedEventHandler = "{9de1c534-6ae1-11e0-84e1-18a905bcc53f}"
	sigSMTC              = "rc(Windows.Media.SystemMediaTransportControls;{99fa3ff4-1742-42a6-902e-087d41f965ec})"
	sigButtonArgs        = "rc(Windows.Media.SystemMediaTransportControlsButtonPressedEventArgs;{b7f47116-a56f-4dc8-9e11-92031f4a87c2})"
	sigPositionArgs      = "rc(Windows.Media.PlaybackPositionChangeRequestedEventArgs;{b4493f88-eb28-4961-9c14-335e44f3e125})"
)

// buttonHandlerIID is TypedEventHandler<SystemMediaTransportControls,
// SystemMediaTransportControlsButtonPressedEventArgs>.
func buttonHandlerIID() guid {
	return pinterfaceIID("pinterface(" + sigTypedEventHandler + ";" + sigSMTC + ";" + sigButtonArgs + ")")
}

// positionHandlerIID is TypedEventHandler<SystemMediaTransportControls,
// PlaybackPositionChangeRequestedEventArgs>.
func positionHandlerIID() guid {
	return pinterfaceIID("pinterface(" + sigTypedEventHandler + ";" + sigSMTC + ";" + sigPositionArgs + ")")
}
