// Command icon generates the packaging asset from the tray icon geometry.
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"grabvault/internal/branding"
)

func main() {
	size := flag.Int("size", 1024, "PNG width and height in pixels")
	out := flag.String("out", "resources/icon.png", "Output PNG path")
	flag.Parse()
	if *size < 1 {
		log.Fatal("icon size must be positive")
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, branding.Icon(*size), 0644); err != nil {
		log.Fatal(err)
	}
}
