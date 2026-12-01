package main

//go:generate go run ./cmd/icon

import (
	"log"

	"grabvault/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
