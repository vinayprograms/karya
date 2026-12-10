//go:build !linux

package store

import "os"

// Do not fall back to path-based operations on unsupported systems.
func openRoot(string) (*os.File, error)            { return nil, ErrUnavailable }
func dir(*os.File, string) (*os.File, error)       { return nil, ErrUnavailable }
func regular(*os.File, string) (*os.File, error)   { return nil, ErrUnavailable }
func identity(*os.File) key                        { return key{} }
func mkdir(*os.File, string) error                 { return ErrUnavailable }
func exclusive(*os.File, string) (*os.File, error) { return nil, ErrUnavailable }
func lock(*os.File) (*os.File, error)              { return nil, ErrUnavailable }
func cleanup(*os.File, string, key)                {}
func install(*os.File, []byte, os.FileMode, func() error) (key, []string, error) {
	return key{}, nil, ErrUnavailable
}
func indexWrite(*os.File, []byte) error { return ErrUnavailable }

var syncFile = (*os.File).Sync
var syncDir = (*os.File).Sync

func cleanDirectory(*os.File, string, *os.File) {}
