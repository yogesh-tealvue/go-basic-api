// Package store is how the HTTP handlers save and load books.
//
// Handlers depend on the Store interface, not on Postgres. Tests pass
// Memory, which needs no database. The server passes Postgres.
// Both return ErrNotFound for an unknown id, so the 404 response stays
// the same whichever implementation is behind the interface.
package store

import (
	"context"
	"errors"

	"github.com/yogesh-tealvue/go-basic-api/internal/models"
)

// ErrNotFound means the id is not in the store.
// Handlers map it to HTTP 404. The text is the JSON error message.
var ErrNotFound = errors.New("book not found")

// Store is the book operations the handlers call.
//
// Every method takes a context so a canceled HTTP request can stop the
// work. Postgres passes that context to the driver. Memory checks it
// before touching the map. List returns a non-nil slice: an empty
// catalog has to encode as JSON [], and a nil slice would encode as null.
type Store interface {
	List(ctx context.Context) ([]models.Book, error)
	Get(ctx context.Context, id string) (models.Book, error)
	Create(ctx context.Context, in models.BookInput) (models.Book, error)
	Update(ctx context.Context, id string, in models.BookInput) (models.Book, error)
	Delete(ctx context.Context, id string) error
}
