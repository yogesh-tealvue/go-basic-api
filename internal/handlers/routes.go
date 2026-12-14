// Package handlers translates HTTP into store calls and JSON responses.
package handlers

import (
	"net/http"

	"github.com/yogesh-tealvue/go-basic-api/internal/store"
)

// NewMux registers every route the API serves.
// The binary and the tests both call this, so a new route shows up in
// both places from one edit.
func NewMux(books *store.Memory) *http.ServeMux {
	mux := http.NewServeMux()
	NewBooks(books).Register(mux)
	mux.HandleFunc("GET /health", Health)
	return mux
}
