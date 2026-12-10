//go:build !unix && !windows

package media

// BackendName is the OS media controls on this system.
const BackendName = "-"

func startBackend(func(Cmd)) (backend, error) {
	return nil, reason{"platform tidak didukung", "unsupported platform"}
}
