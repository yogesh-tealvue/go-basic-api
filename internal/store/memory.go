// Package store keeps books in memory for the life of the process.
// Restarting the server clears them. That is the whole persistence story,
// so the program can run with no database installed.
package store

import (
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/yogesh-tealvue/go-basic-api/internal/models"
)

// ErrNotFound means the id is not in the store.
// Handlers map it to HTTP 404. The text is the JSON error message.
var ErrNotFound = errors.New("book not found")

// Memory is a concurrency-safe book collection.
//
// Each HTTP request runs on its own goroutine. The map and the id counter
// are shared by those goroutines, so every access goes through mu.
// Without the lock, two creates could write the map at the same time
// (which crashes) or hand out the same id twice.
//
// RLock is the read lock: list and get can run alongside each other.
// Lock is the write lock: create, update, and delete wait until readers
// and other writers are finished.
//
// Pass *Memory around. Copying the struct would copy the mutex, and a
// copied mutex is a bug (go vet reports it).
type Memory struct {
	mu     sync.RWMutex
	nextID int
	books  map[string]models.Book
}

// New returns an empty store.
func New() *Memory {
	return &Memory{books: make(map[string]models.Book)}
}

// List returns every book, oldest id first.
// The slice is a copy: a caller can change the result without changing
// what the store holds. Book fields are strings, ints, and times, so
// copying the struct is a full copy.
func (m *Memory) List() []models.Book {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// A nil slice encodes as JSON null. An empty slice encodes as [].
	// An empty catalog should look like an empty list.
	out := make([]models.Book, 0, len(m.books))
	for _, book := range m.books {
		out = append(out, book)
	}
	// Map iteration order is deliberately random. Sorting makes two GETs
	// return the same order, which is what a person (and a test) expects.
	// Compare the numeric value so id "10" sorts after "2", not after "1".
	sort.Slice(out, func(i, j int) bool {
		return lessID(out[i].ID, out[j].ID)
	})
	return out
}

// Get returns a copy of the book with this id.
func (m *Memory) Get(id string) (models.Book, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	book, ok := m.books[id]
	if !ok {
		return models.Book{}, ErrNotFound
	}
	return book, nil
}

// Create assigns an id and timestamps and stores the book.
// The handler has already validated the input.
func (m *Memory) Create(in models.BookInput) models.Book {
	m.mu.Lock()
	defer m.mu.Unlock()

	// IDs are decimal strings starting at "1". They are strings because
	// URL path values and JSON are text. A future store could use UUIDs
	// and the handlers would stay the same.
	m.nextID++
	now := time.Now().UTC()
	book := models.Book{
		ID:        strconv.Itoa(m.nextID),
		Title:     in.Title,
		Author:    in.Author,
		Year:      in.Year,
		CreatedAt: now,
		UpdatedAt: now,
	}
	m.books[book.ID] = book
	return book
}

// Update replaces title, author, and year. ID and CreatedAt stay as they
// were; UpdatedAt moves forward. PUT means "store this version of the book".
func (m *Memory) Update(id string, in models.BookInput) (models.Book, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	book, ok := m.books[id]
	if !ok {
		return models.Book{}, ErrNotFound
	}
	book.Title = in.Title
	book.Author = in.Author
	book.Year = in.Year
	book.UpdatedAt = time.Now().UTC()
	// A map value is not addressable, so book.Title = ... on the map entry
	// would not compile. Change the local copy, then write it back.
	m.books[id] = book
	return book, nil
}

// Delete removes the book. Deleting an unknown id is ErrNotFound,
// so a second delete of the same id is a 404 rather than a silent success.
func (m *Memory) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.books[id]; !ok {
		return ErrNotFound
	}
	delete(m.books, id)
	return nil
}

func lessID(a, b string) bool {
	ai, aerr := strconv.Atoi(a)
	bi, berr := strconv.Atoi(b)
	if aerr == nil && berr == nil {
		return ai < bi
	}
	return a < b
}
