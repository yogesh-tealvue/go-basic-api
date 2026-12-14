package handlers

import (
	"errors"
	"log"
	"net/http"

	"github.com/yogesh-tealvue/go-basic-api/internal/store"
)

// Books is the HTTP adapter for a book store.
// The server passes a Postgres store. Unit tests pass an in-memory one.
// The handlers only see the Store interface, so the SQL stays in the store.
type Books struct {
	store store.Store
}

// NewBooks wires the book routes to a store.
func NewBooks(s store.Store) *Books {
	return &Books{store: s}
}

// Register attaches the book routes to mux.
//
// The method is part of the pattern, which net/http has supported since
// Go 1.22. A request reaches a handler only when the method and the path
// both match. {id} is one path segment, read later with r.PathValue.
// Any other method on these paths gets 405 Method Not Allowed from the
// mux, and the Allow header lists the methods that are registered.
// A pattern registered as GET also matches HEAD.
func (h *Books) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /books", h.list)
	mux.HandleFunc("POST /books", h.create)
	mux.HandleFunc("GET /books/{id}", h.get)
	mux.HandleFunc("PUT /books/{id}", h.update)
	mux.HandleFunc("DELETE /books/{id}", h.delete)
}

func (h *Books) list(w http.ResponseWriter, r *http.Request) {
	// r.Context() is canceled when the client disconnects. The store
	// stops the query (Postgres) or skips the work (memory).
	books, err := h.store.List(r.Context())
	if writeStoreError(w, err, "list books") {
		return
	}
	// 200 and a JSON array. The store returns an empty slice, so a catalog
	// with no books is [] rather than null.
	writeJSON(w, http.StatusOK, books)
}

func (h *Books) create(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeBook(w, r)
	if !ok {
		return // decodeBook already wrote 400 or 413
	}
	book, err := h.store.Create(r.Context(), in)
	if writeStoreError(w, err, "create book") {
		return
	}
	// Location is the URL of the new book. The body is the stored record,
	// including the id the store assigned, so a client can save the id
	// without a second request. 201 Created is the status for that.
	w.Header().Set("Location", "/books/"+book.ID)
	writeJSON(w, http.StatusCreated, book)
}

func (h *Books) get(w http.ResponseWriter, r *http.Request) {
	book, err := h.store.Get(r.Context(), r.PathValue("id"))
	if writeStoreError(w, err, "get book") {
		return
	}
	writeJSON(w, http.StatusOK, book)
}

func (h *Books) update(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeBook(w, r)
	if !ok {
		return
	}
	// 200 returns the stored book so the client can see the new updatedAt.
	// The id in the URL is the one that is updated; an id in the JSON is
	// rejected as an unknown field before we get here.
	book, err := h.store.Update(r.Context(), r.PathValue("id"), in)
	if writeStoreError(w, err, "update book") {
		return
	}
	writeJSON(w, http.StatusOK, book)
}

func (h *Books) delete(w http.ResponseWriter, r *http.Request) {
	err := h.store.Delete(r.Context(), r.PathValue("id"))
	if writeStoreError(w, err, "delete book") {
		return
	}
	// 204 No Content means the delete worked and there is nothing to send
	// back. WriteHeader without Write leaves the body empty.
	w.WriteHeader(http.StatusNoContent)
}

// writeStoreError maps store failures onto HTTP.
// It returns true when it wrote a response, so the handler should stop.
// A missing id is 404. Anything else is logged and returned as a generic
// 500: the client gets a stable sentence, and the terminal gets the detail.
func writeStoreError(w http.ResponseWriter, err error, op string) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return true
	}
	log.Printf("%s: %v", op, err)
	writeError(w, http.StatusInternalServerError, "internal error")
	return true
}
