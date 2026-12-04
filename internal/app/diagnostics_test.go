package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type unavailableLogOutput struct{}

func (unavailableLogOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestDiagnosticsPersistsWithUnavailableStandardError(t *testing.T) {
	root := t.TempDir()
	original := log.Writer()
	log.SetOutput(unavailableLogOutput{})
	defer log.SetOutput(original)
	closeLog := startDiagnosticsIn(root)
	log.Print("desktop: diagnostic record with no console")
	closeLog()
	data, err := os.ReadFile(filepath.Join(root, "grabvault.log"))
	if err != nil || !strings.Contains(string(data), "desktop: diagnostic record with no console") {
		t.Fatalf("lost file log when stderr failed: %v: %s", err, data)
	}
}
