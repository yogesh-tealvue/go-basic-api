package store

import (
	"strconv"
	"sync"
	"testing"

	"github.com/yogesh-tealvue/go-basic-api/internal/models"
)

func sample(title string) models.BookInput {
	return models.BookInput{Title: title, Author: "Ada Lovelace", Year: 1843}
}

func TestListEmpty(t *testing.T) {
	if got := New().List(); len(got) != 0 {
		t.Fatalf("List() length = %d, want 0", len(got))
	}
}

func TestGetMissing(t *testing.T) {
	_, err := New().Get("1")
	if err != ErrNotFound {
		t.Fatalf("Get() error = %v, want ErrNotFound", err)
	}
}

func TestUpdateAndDeleteMissing(t *testing.T) {
	s := New()
	if _, err := s.Update("1", sample("t")); err != ErrNotFound {
		t.Fatalf("Update() error = %v, want ErrNotFound", err)
	}
	if err := s.Delete("1"); err != ErrNotFound {
		t.Fatalf("Delete() error = %v, want ErrNotFound", err)
	}
}

func TestUpdatePreservesIDAndCreatedAt(t *testing.T) {
	s := New()
	created := s.Create(sample("Notes"))
	updated, err := s.Update(created.ID, models.BookInput{
		Title:  "Notes, revised",
		Author: "Ada Lovelace",
		Year:   1844,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != created.ID {
		t.Fatalf("ID = %s, want %s", updated.ID, created.ID)
	}
	if !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("CreatedAt changed from %s to %s", created.CreatedAt, updated.CreatedAt)
	}
	if updated.UpdatedAt.Before(created.UpdatedAt) {
		t.Fatalf("UpdatedAt %s is before %s", updated.UpdatedAt, created.UpdatedAt)
	}
	if updated.Title != "Notes, revised" || updated.Year != 1844 {
		t.Fatalf("update did not apply: %+v", updated)
	}
}

func TestDeleteThenGet(t *testing.T) {
	s := New()
	book := s.Create(sample("Notes"))
	if err := s.Delete(book.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(book.ID); err != ErrNotFound {
		t.Fatalf("second Delete() error = %v, want ErrNotFound", err)
	}
	if _, err := s.Get(book.ID); err != ErrNotFound {
		t.Fatalf("Get() after delete error = %v, want ErrNotFound", err)
	}
}

func TestConcurrentCreate(t *testing.T) {
	s := New()
	const n = 100
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			s.Create(sample("t"))
		}()
	}
	wg.Wait()

	books := s.List()
	if len(books) != n {
		t.Fatalf("List() length = %d, want %d", len(books), n)
	}
	seen := make(map[string]struct{}, n)
	for i, book := range books {
		if _, dup := seen[book.ID]; dup {
			t.Fatalf("duplicate id %s", book.ID)
		}
		seen[book.ID] = struct{}{}
		// Numeric order: "10" follows "9", which a plain string sort would get wrong.
		want := strconv.Itoa(i + 1)
		if book.ID != want {
			t.Fatalf("books[%d].ID = %s, want %s", i, book.ID, want)
		}
	}
}

func TestConcurrentReadWrite(t *testing.T) {
	s := New()
	first := s.Create(sample("t"))

	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			s.Create(sample("t"))
		}()
		go func() {
			defer wg.Done()
			_, _ = s.Get(first.ID)
			_ = s.List()
		}()
		go func() {
			defer wg.Done()
			_, _ = s.Update(first.ID, sample("u"))
		}()
	}
	wg.Wait()

	if _, err := s.Get(first.ID); err != nil {
		t.Fatal(err)
	}
}
