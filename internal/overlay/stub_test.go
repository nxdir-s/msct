//go:build !darwin || !cgo

package overlay

// stubbed reports whether this build has the stub window.
func stubbed() bool {
	return true
}
