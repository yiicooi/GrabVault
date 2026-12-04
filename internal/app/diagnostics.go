package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
)

// Keep the previous run for failures that disappear after restarting. Logs
// contain lifecycle and worker errors, never clipboard data or OCR results.
func startDiagnostics() func() {
	dir, err := DataDirectory()
	if err != nil {
		return func() {}
	}
	return startDiagnosticsIn(filepath.Join(dir, "logs"))
}

func startDiagnosticsIn(dir string) func() {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return func() {}
	}
	path := filepath.Join(dir, "grabvault.log")
	if info, err := os.Stat(path); err == nil && info.Size() >= 1<<20 {
		backup := path + ".1"
		_ = os.Remove(backup)
		_ = os.Rename(path, backup)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return func() {}
	}
	previous := log.Writer()
	// A GUI process launched by Explorer may have no valid stderr handle.
	// MultiWriter stops at the first error, so persist the record first.
	log.SetOutput(io.MultiWriter(f, previous))
	return func() {
		log.SetOutput(previous)
		_ = f.Close()
	}
}
