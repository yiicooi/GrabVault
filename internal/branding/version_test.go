package branding

import (
	"encoding/json"
	"os"
	"testing"
)

func TestVersionMatchesReleaseConfiguration(t *testing.T) {
	data, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Version string `json:"version"`
	}
	if err = json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if Version != config.Version {
		t.Fatalf("displayed version %s differs from release version %s", Version, config.Version)
	}
}
