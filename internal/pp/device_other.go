//go:build !linux

package pp

// No equally restrictive socket binding is implemented for this platform.
var deviceControl socketControl
