//go:build !linux

package mpris

import "errors"

// ErrUnsupported is returned on systems without MPRIS.
var ErrUnsupported = errors.New("media controls are only available on Linux (MPRIS)")

// Server is a no-op on this system.
type Server struct{}

// Start always fails here.
func Start(string, func(Command)) (*Server, error) { return nil, ErrUnsupported }

// Update does nothing.
func (*Server) Update(State) {}

// SetPosition does nothing.
func (*Server) SetPosition(float64) {}

// Seeked does nothing.
func (*Server) Seeked(float64) {}

// Close does nothing.
func (*Server) Close() {}
