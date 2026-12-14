// Package models describes the book resource and the rules for accepting one.
package models

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// maxTextLen bounds title and author. Both are short display strings, so
// one limit is enough and the 400 response can name the same number.
const maxTextLen = 200

// Book is a stored book. The server fills ID and the timestamps; clients
// send BookInput. JSON names are camelCase so the HTTP API reads naturally
// while Go fields stay in MixedCaps.
type Book struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	Year      int       `json:"year"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// BookInput is the JSON body for create and update.
// ID and timestamps are absent on purpose: if a client could send them,
// the stored record and the caller's copy could disagree.
type BookInput struct {
	Title  string `json:"title"`
	Author string `json:"author"`
	Year   int    `json:"year"`
}

// NormalizeAndValidate trims surrounding space and returns the first
// problem as a plain sentence. Handlers turn that sentence into a 400
// response. One error at a time keeps the message easy to act on.
func (in *BookInput) NormalizeAndValidate() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)

	switch {
	case in.Title == "":
		return errors.New("title is required")
	case utf8.RuneCountInString(in.Title) > maxTextLen:
		// len counts bytes. A limit described as "characters" has to count
		// runes, or a title written in a non-ASCII script hits the cap early.
		return fmt.Errorf("title must be at most %d characters", maxTextLen)
	case in.Author == "":
		return errors.New("author is required")
	case utf8.RuneCountInString(in.Author) > maxTextLen:
		return fmt.Errorf("author must be at most %d characters", maxTextLen)
	}

	// encoding/json sets a missing number to 0, the zero value of int.
	// Treating 0 as "not provided" means an omitted year is a 400, which
	// is what a caller who forgot the field needs to see.
	// Next year is allowed so a book announced for the coming year is valid.
	maxYear := time.Now().UTC().Year() + 1
	if in.Year < 1 || in.Year > maxYear {
		return fmt.Errorf("year must be between 1 and %d", maxYear)
	}
	return nil
}
