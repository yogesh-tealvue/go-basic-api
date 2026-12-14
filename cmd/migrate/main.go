// Command migrate applies or rolls back SQL migrations.
//
// The server also applies pending migrations when it starts. Use this
// command when you want to migrate, or roll back, without serving HTTP.
//
//	DATABASE_URL=postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable go run ./cmd/migrate up
//	DATABASE_URL=postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable go run ./cmd/migrate down
package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/yogesh-tealvue/go-basic-api/internal/dbmigrate"
)

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.LUTC)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) != 1 || (args[0] != "up" && args[0] != "down") {
		return fmt.Errorf("usage: migrate up|down\n\n  up    apply every pending migration\n  down  roll back the most recent migration")
	}
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required, for example postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable")
	}
	switch args[0] {
	case "up":
		if err := dbmigrate.Up(databaseURL); err != nil {
			return err
		}
		log.Printf("migrations applied")
	case "down":
		if err := dbmigrate.Down(databaseURL); err != nil {
			return err
		}
		log.Printf("rolled back one migration")
	}
	return nil
}
