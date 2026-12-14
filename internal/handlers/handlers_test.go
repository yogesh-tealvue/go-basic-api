package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yogesh-tealvue/go-basic-api/internal/models"
	"github.com/yogesh-tealvue/go-basic-api/internal/store"
)

// newTestMux builds the same routes main serves, with a fresh empty store.
// Requests go through http.ServeMux so the test covers method patterns
// and PathValue, not only the handler function in isolation.
func newTestMux() http.Handler {
	return NewMux(store.NewMemory())
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func mustBook(t *testing.T, rr *httptest.ResponseRecorder) models.Book {
	t.Helper()
	var book models.Book
	if err := json.Unmarshal(rr.Body.Bytes(), &book); err != nil {
		t.Fatalf("decode book: %v body=%s", err, rr.Body.String())
	}
	return book
}

func decodeBooks(t *testing.T, rr *httptest.ResponseRecorder) []models.Book {
	t.Helper()
	var books []models.Book
	if err := json.Unmarshal(rr.Body.Bytes(), &books); err != nil {
		t.Fatalf("decode books: %v body=%s", err, rr.Body.String())
	}
	return books
}

func errorMessage(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var raw map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode error: %v body=%s", err, rr.Body.String())
	}
	if len(raw) != 1 {
		t.Fatalf("error JSON has %d fields, want only \"error\": %v", len(raw), raw)
	}
	msg, _ := raw["error"].(string)
	if msg == "" {
		t.Fatalf("error JSON = %v, want a non-empty error string", raw)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	return msg
}

func TestHealth(t *testing.T) {
	rr := do(t, newTestMux(), http.MethodGet, "/health", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" {
		t.Fatalf("status field = %q, want ok", body.Status)
	}
}

func TestListEmptyIsJSONArray(t *testing.T) {
	rr := do(t, newTestMux(), http.MethodGet, "/books", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if strings.TrimSpace(rr.Body.String()) != "[]" {
		t.Fatalf("body = %s, want []", rr.Body.String())
	}
}

func TestBookCRUDFlow(t *testing.T) {
	h := newTestMux()

	created := do(t, h, http.MethodPost, "/books", `{
		"title": "  The Go Programming Language  ",
		"author": "Alan Donovan and Brian Kernighan",
		"year": 2015
	}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201 body=%s", created.Code, created.Body.String())
	}
	first := mustBook(t, created)
	if first.ID != "1" {
		t.Fatalf("id = %q, want 1", first.ID)
	}
	if first.Title != "The Go Programming Language" {
		t.Fatalf("title = %q, want trimmed title", first.Title)
	}
	if created.Header().Get("Location") != "/books/1" {
		t.Fatalf("Location = %q, want /books/1", created.Header().Get("Location"))
	}
	if ct := created.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if first.CreatedAt.IsZero() || !first.CreatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("timestamps = created %s updated %s", first.CreatedAt, first.UpdatedAt)
	}

	second := mustBook(t, do(t, h, http.MethodPost, "/books", `{
		"title": "Introducing Go",
		"author": "Caleb Doxsey",
		"year": 2016
	}`))
	if second.ID != "2" {
		t.Fatalf("second id = %q, want 2", second.ID)
	}

	listed := decodeBooks(t, do(t, h, http.MethodGet, "/books", ""))
	if len(listed) != 2 || listed[0].ID != "1" || listed[1].ID != "2" {
		t.Fatalf("list = %+v, want ids 1 then 2", listed)
	}

	got := mustBook(t, do(t, h, http.MethodGet, "/books/1", ""))
	if got.Title != first.Title || got.Year != 2015 {
		t.Fatalf("get = %+v", got)
	}

	updatedRR := do(t, h, http.MethodPut, "/books/1", `{
		"title": "The Go Programming Language",
		"author": "Alan A. A. Donovan and Brian W. Kernighan",
		"year": 2015
	}`)
	if updatedRR.Code != http.StatusOK {
		t.Fatalf("update status = %d body=%s", updatedRR.Code, updatedRR.Body.String())
	}
	updated := mustBook(t, updatedRR)
	if updated.ID != "1" || !updated.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("update changed identity: %+v", updated)
	}
	if updated.Author != "Alan A. A. Donovan and Brian W. Kernighan" {
		t.Fatalf("author = %q", updated.Author)
	}

	deleted := do(t, h, http.MethodDelete, "/books/2", "")
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", deleted.Code)
	}
	if deleted.Body.Len() != 0 {
		t.Fatalf("delete body = %q, want empty", deleted.Body.String())
	}

	missing := do(t, h, http.MethodGet, "/books/2", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d", missing.Code)
	}
	if errorMessage(t, missing) != "book not found" {
		t.Fatalf("error = %q", errorMessage(t, missing))
	}

	left := decodeBooks(t, do(t, h, http.MethodGet, "/books", ""))
	if len(left) != 1 || left[0].ID != "1" {
		t.Fatalf("list after delete = %+v", left)
	}
}

func TestCreateValidation(t *testing.T) {
	h := newTestMux()
	maxYear := time.Now().UTC().Year() + 1

	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "missing title", body: `{"author":"A","year":2015}`, want: "title is required"},
		{name: "blank title", body: `{"title":"   ","author":"A","year":2015}`, want: "title is required"},
		{name: "missing author", body: `{"title":"T","year":2015}`, want: "author is required"},
		{name: "title too long", body: `{"title":"` + strings.Repeat("a", 201) + `","author":"A","year":2015}`, want: "title must be at most 200 characters"},
		{name: "author too long", body: `{"title":"T","author":"` + strings.Repeat("b", 201) + `","year":2015}`, want: "author must be at most 200 characters"},
		{name: "omitted year", body: `{"title":"T","author":"A"}`, want: "year must be between 1 and "},
		{name: "year too large", body: `{"title":"T","author":"A","year":` + strconv.Itoa(maxYear+1) + `}`, want: "year must be between 1 and "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := do(t, h, http.MethodPost, "/books", tt.body)
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 body=%s", rr.Code, rr.Body.String())
			}
			if msg := errorMessage(t, rr); !strings.Contains(msg, tt.want) {
				t.Fatalf("error = %q, want it to contain %q", msg, tt.want)
			}
		})
	}

	ok := do(t, h, http.MethodPost, "/books", `{"title":"Next year","author":"A","year":`+strconv.Itoa(maxYear)+`}`)
	if ok.Code != http.StatusCreated {
		t.Fatalf("next-year status = %d body=%s", ok.Code, ok.Body.String())
	}
}

func TestTitleLimitCountsCharacters(t *testing.T) {
	h := newTestMux()
	okTitle := strings.Repeat("书", 200)
	rr := do(t, h, http.MethodPost, "/books", `{"title":"`+okTitle+`","author":"A","year":2015}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("200 runes: status = %d body=%s", rr.Code, rr.Body.String())
	}
	rr = do(t, h, http.MethodPost, "/books", `{"title":"`+okTitle+`书","author":"A","year":2015}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("201 runes: status = %d, want 400", rr.Code)
	}
}

func TestCreateRejectsBadJSON(t *testing.T) {
	h := newTestMux()
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "empty", body: "", want: "request body is required"},
		{name: "whitespace", body: "   ", want: "request body is required"},
		{name: "syntax", body: `{`, want: "invalid JSON"},
		{name: "array", body: `[]`, want: "request body must be a JSON object"},
		{name: "wrong year type", body: `{"title":"T","author":"A","year":"2015"}`, want: `field "year" has the wrong type`},
		{name: "unknown field", body: `{"title":"T","author":"A","year":2015,"id":"9"}`, want: `unknown field "id"`},
		{name: "two values", body: `{"title":"T","author":"A","year":2015}{"title":"U","author":"A","year":2015}`, want: "request body must contain a single JSON value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := do(t, h, http.MethodPost, "/books", tt.body)
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 body=%s", rr.Code, rr.Body.String())
			}
			if msg := errorMessage(t, rr); msg != tt.want {
				t.Fatalf("error = %q, want %q", msg, tt.want)
			}
		})
	}
}

func TestCreateRejectsOversizedBody(t *testing.T) {
	h := newTestMux()
	payload := `{"title":"` + strings.Repeat("a", 1<<20) + `","author":"A","year":2015}`
	rr := do(t, h, http.MethodPost, "/books", payload)
	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 body=%s", rr.Code, rr.Body.String())
	}
	if msg := errorMessage(t, rr); msg != "request body must be at most 1 MiB" {
		t.Fatalf("error = %q", msg)
	}
}

func TestMissingBook(t *testing.T) {
	h := newTestMux()
	for _, tc := range []struct {
		method string
		body   string
	}{
		{method: http.MethodGet},
		{method: http.MethodPut, body: `{"title":"T","author":"A","year":2015}`},
		{method: http.MethodDelete},
	} {
		rr := do(t, h, tc.method, "/books/missing", tc.body)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", tc.method, rr.Code)
		}
		if msg := errorMessage(t, rr); msg != "book not found" {
			t.Fatalf("%s error = %q", tc.method, msg)
		}
	}
}

func TestUpdateValidationDoesNotChangeBook(t *testing.T) {
	h := newTestMux()
	created := mustBook(t, do(t, h, http.MethodPost, "/books", `{"title":"T","author":"A","year":2015}`))

	rr := do(t, h, http.MethodPut, "/books/"+created.ID, `{"title":"","author":"A","year":2015}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}

	got := mustBook(t, do(t, h, http.MethodGet, "/books/"+created.ID, ""))
	if got.Title != "T" {
		t.Fatalf("title changed to %q", got.Title)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := newTestMux()
	rr := do(t, h, http.MethodPost, "/health", "")
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /health status = %d, want 405", rr.Code)
	}
	rr = do(t, h, http.MethodPost, "/books/1", `{"title":"T","author":"A","year":2015}`)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /books/1 status = %d, want 405", rr.Code)
	}
	if allow := rr.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Fatalf("Allow = %q, want it to list GET", allow)
	}
}

func TestUnknownPath(t *testing.T) {
	rr := do(t, newTestMux(), http.MethodGet, "/nope", "")
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
}
