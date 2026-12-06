//go:build !windows

package osinfo

// Read returns defaults; the frontend's media queries supply the real values on other systems.
func Read() Signals { return Signals{} }
