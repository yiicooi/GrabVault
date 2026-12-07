package main

//go:generate go run ./cmd/icon

import (
	"log"
	"os"

	"grabvault/internal/app"
	"grabvault/internal/ocr"
	"grabvault/internal/update"
)

func main() {
	if handled, err := ocr.RunHelper(os.Args[1:]); handled {
		if err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if handled, err := update.RunHelper(os.Args[1:]); handled {
		if err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
