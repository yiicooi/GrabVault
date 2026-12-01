//go:build !windows

package platform

import "os"

// ReplaceFile atomically replaces the destination with the prepared source.
func ReplaceFile(from, to string) error { return os.Rename(from, to) }
