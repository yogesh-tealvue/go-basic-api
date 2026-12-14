package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yogesh-tealvue/go-basic-api/internal/models"
)

// Postgres stores books in a PostgreSQL table named books.
// The pool is safe for concurrent requests; pgxpool checks out a
// connection per query and returns it when the query finishes.
type Postgres struct {
	pool *pgxpool.Pool
}

// OpenPool parses DATABASE_URL, connects, and pings.
// A malformed URL or a database that does not answer is returned as an
// error so the process can exit before it starts accepting HTTP traffic.
// The error names the host and database, and leaves the password out.
func OpenPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL is not a valid Postgres URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("cannot reach Postgres at %s: %w", describeTarget(databaseURL), err)
	}
	return pool, nil
}

// NewPostgres wraps a pool that OpenPool already checked.
func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

// List returns every book, oldest id first.
func (p *Postgres) List(ctx context.Context) ([]models.Book, error) {
	// ORDER BY id matches the memory store, which sorts "10" after "2".
	// BIGSERIAL ids are integers, so the database order is the numeric order.
	rows, err := p.pool.Query(ctx, `
		SELECT id, title, author, year, created_at, updated_at
		FROM books
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.Book, 0)
	for rows.Next() {
		book, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, book)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Get loads one book. An id that is not a positive integer is ErrNotFound:
// BIGSERIAL values are decimal strings, and anything else cannot be a row.
// That keeps GET /books/missing a 404, the same answer the memory store gives.
func (p *Postgres) Get(ctx context.Context, id string) (models.Book, error) {
	n, err := parseID(id)
	if err != nil {
		return models.Book{}, err
	}
	row := p.pool.QueryRow(ctx, `
		SELECT id, title, author, year, created_at, updated_at
		FROM books
		WHERE id = $1`, n)
	return scanBook(row)
}

// Create inserts one row. Postgres assigns the id (BIGSERIAL) and the
// timestamps (column defaults). RETURNING reads that row back in the
// same round trip, so the 201 body is what was stored, not a guess.
func (p *Postgres) Create(ctx context.Context, in models.BookInput) (models.Book, error) {
	row := p.pool.QueryRow(ctx, `
		INSERT INTO books (title, author, year)
		VALUES ($1, $2, $3)
		RETURNING id, title, author, year, created_at, updated_at`,
		in.Title, in.Author, in.Year)
	return scanBook(row)
}

// Update replaces title, author, and year. created_at is left alone.
// updated_at is now() inside Postgres so both timestamps come from the
// database clock. $1, $2, ... are placeholders: the driver sends the
// values separately from the SQL, which is what makes this safe to run
// with text that came from the client.
func (p *Postgres) Update(ctx context.Context, id string, in models.BookInput) (models.Book, error) {
	n, err := parseID(id)
	if err != nil {
		return models.Book{}, err
	}
	row := p.pool.QueryRow(ctx, `
		UPDATE books
		SET title = $2, author = $3, year = $4, updated_at = now()
		WHERE id = $1
		RETURNING id, title, author, year, created_at, updated_at`,
		n, in.Title, in.Author, in.Year)
	return scanBook(row)
}

// Delete removes the row. Zero rows means the id was already gone.
func (p *Postgres) Delete(ctx context.Context, id string) error {
	n, err := parseID(id)
	if err != nil {
		return err
	}
	tag, err := p.pool.Exec(ctx, `DELETE FROM books WHERE id = $1`, n)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func parseID(id string) (int64, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n < 1 {
		return 0, ErrNotFound
	}
	return n, nil
}

func scanBook(row pgx.Row) (models.Book, error) {
	var (
		book models.Book
		id   int64
	)
	err := row.Scan(&id, &book.Title, &book.Author, &book.Year, &book.CreatedAt, &book.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// No row is not a broken query. It is the same "missing book"
		// the memory store reports, and the handler turns it into a 404.
		return models.Book{}, ErrNotFound
	}
	if err != nil {
		return models.Book{}, err
	}
	book.ID = strconv.FormatInt(id, 10)
	// timestamptz is an absolute instant. UTC makes the JSON end in Z
	// on every machine, which matches the memory store.
	book.CreatedAt = book.CreatedAt.UTC()
	book.UpdatedAt = book.UpdatedAt.UTC()
	return book, nil
}

func describeTarget(databaseURL string) string {
	u, err := url.Parse(databaseURL)
	if err != nil || u.Host == "" {
		return "the host in DATABASE_URL"
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" {
		return u.Host
	}
	return u.Host + "/" + name
}
