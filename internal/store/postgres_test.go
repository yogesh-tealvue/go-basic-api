package store_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yogesh-tealvue/go-basic-api/internal/dbmigrate"
	"github.com/yogesh-tealvue/go-basic-api/internal/handlers"
	"github.com/yogesh-tealvue/go-basic-api/internal/models"
	"github.com/yogesh-tealvue/go-basic-api/internal/store"
)

// openTestStore migrates the database named by TEST_DATABASE_URL and
// empties books. Handler unit tests do not call this, so `go test`
// stays fast and needs no Postgres. Point TEST_DATABASE_URL at its own
// database: the tests truncate books.
func openTestStore(t *testing.T) *store.Postgres {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping Postgres integration test")
	}
	if err := dbmigrate.Up(raw); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE books RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return store.NewPostgres(pool)
}

func TestPostgresCRUD(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	if _, err := s.Get(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, "0"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get(0) error = %v, want ErrNotFound", err)
	}

	empty, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("List() length = %d, want 0", len(empty))
	}

	first, err := s.Create(ctx, models.BookInput{
		Title:  "The Go Programming Language",
		Author: "Alan Donovan and Brian Kernighan",
		Year:   2015,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != "1" {
		t.Fatalf("id = %q, want 1", first.ID)
	}
	if first.CreatedAt.IsZero() || !first.CreatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("timestamps created %s updated %s", first.CreatedAt, first.UpdatedAt)
	}

	second, err := s.Create(ctx, models.BookInput{Title: "Introducing Go", Author: "Caleb Doxsey", Year: 2016})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != "2" {
		t.Fatalf("second id = %q, want 2", second.ID)
	}

	listed, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != "1" || listed[1].ID != "2" {
		t.Fatalf("list = %+v, want ids 1 then 2", listed)
	}

	got, err := s.Get(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != first.Title {
		t.Fatalf("title = %q", got.Title)
	}

	updated, err := s.Update(ctx, first.ID, models.BookInput{
		Title:  "The Go Programming Language",
		Author: "Alan A. A. Donovan and Brian W. Kernighan",
		Year:   2015,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != "1" || !updated.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("update changed identity: %+v", updated)
	}
	if !updated.UpdatedAt.After(first.UpdatedAt) && !updated.UpdatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("UpdatedAt = %s, created updatedAt %s", updated.UpdatedAt, first.UpdatedAt)
	}
	if updated.Author != "Alan A. A. Donovan and Brian W. Kernighan" {
		t.Fatalf("author = %q", updated.Author)
	}

	if err := s.Delete(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, second.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete error = %v, want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, second.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get after delete error = %v, want ErrNotFound", err)
	}
}

func TestPostgresHTTPRoundTrip(t *testing.T) {
	s := openTestStore(t)
	h := handlers.NewMux(s)

	req := httptest.NewRequest(http.MethodPost, "/books", strings.NewReader(`{
		"title": "The Go Programming Language",
		"author": "Alan Donovan and Brian Kernighan",
		"year": 2015
	}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rr.Code, rr.Body.String())
	}
	if loc := rr.Header().Get("Location"); loc != "/books/1" {
		t.Fatalf("Location = %q", loc)
	}

	// A second pool is a stand-in for a restarted process: the row has
	// to be in Postgres, not in the first process's memory.
	raw := os.Getenv("TEST_DATABASE_URL")
	pool, err := pgxpool.New(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	again := store.NewPostgres(pool)
	book, err := again.Get(context.Background(), "1")
	if err != nil {
		t.Fatal(err)
	}
	if book.Title != "The Go Programming Language" {
		t.Fatalf("title = %q", book.Title)
	}

	del := httptest.NewRequest(http.MethodDelete, "/books/1", nil)
	delRR := httptest.NewRecorder()
	h.ServeHTTP(delRR, del)
	if delRR.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", delRR.Code)
	}
	missing := httptest.NewRequest(http.MethodGet, "/books/1", nil)
	missRR := httptest.NewRecorder()
	h.ServeHTTP(missRR, missing)
	if missRR.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d body=%s", missRR.Code, missRR.Body.String())
	}
}

func TestMigrateDownThenUp(t *testing.T) {
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping Postgres integration test")
	}
	if err := dbmigrate.Up(raw); err != nil {
		t.Fatalf("up: %v", err)
	}
	// A second up is the boot path when the schema is already current.
	if err := dbmigrate.Up(raw); err != nil {
		t.Fatalf("second up: %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `INSERT INTO books (title, author, year) VALUES ('T', 'A', 2000)`); err != nil {
		t.Fatal(err)
	}

	if err := dbmigrate.Down(raw); err != nil {
		t.Fatalf("down: %v", err)
	}
	if tableExists(t, pool, "books") {
		t.Fatal("books still exists after down")
	}
	if !tableExists(t, pool, "schema_migrations") {
		t.Fatal("schema_migrations was dropped; golang-migrate owns that table")
	}

	if err := dbmigrate.Up(raw); err != nil {
		t.Fatalf("up after down: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM books`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("books count = %d after recreate, want 0", n)
	}
}

func tableExists(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()
	var exists bool
	err := pool.QueryRow(context.Background(), `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = $1
		)`, name).Scan(&exists)
	if err != nil {
		t.Fatal(err)
	}
	return exists
}
