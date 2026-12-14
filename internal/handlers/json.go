package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/yogesh-tealvue/go-basic-api/internal/models"
)

// maxBody is how much of a request we are willing to buffer.
// The cap keeps one huge POST from growing the process without limit.
const maxBody = 1 << 20 // 1 MiB

// errorResponse is the only error shape this API writes.
// Callers can always decode {"error":"..."} on a 4xx or 500.
type errorResponse struct {
	Error string `json:"error"`
}

// writeJSON sets the status and encodes v with encoding/json.
// Header changes after WriteHeader are ignored, so Content-Type goes first.
// Encode adds a trailing newline, which makes curl output easier to read.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status is already on the wire. Log the failure and stop.
		// This usually means the client disconnected mid-response.
		log.Printf("encode json response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

// decodeBook reads one JSON object, rejects surprises, and validates it.
// On failure it writes the HTTP response and returns ok=false, so the
// handler can return immediately.
func decodeBook(w http.ResponseWriter, r *http.Request) (models.BookInput, bool) {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, "request body is required")
		return models.BookInput{}, false
	}

	// Buffer the body ourselves, with a ceiling, then decode the bytes.
	// That split makes the "too large" case a straight error from ReadAll
	// instead of a decode error halfway through a truncated object.
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body must be at most 1 MiB")
			return models.BookInput{}, false
		}
		writeError(w, http.StatusBadRequest, "could not read request body")
		return models.BookInput{}, false
	}
	if len(bytes.TrimSpace(data)) == 0 {
		writeError(w, http.StatusBadRequest, "request body is required")
		return models.BookInput{}, false
	}

	// json.Unmarshal would quietly ignore unknown fields and a second
	// value after the object. Decoder lets us refuse both, so a typo
	// like "titel" is a 400 instead of a book stored with an empty title.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var in models.BookInput
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, invalidJSONMessage(err))
		return models.BookInput{}, false
	}
	// One value per request. {"a":1}{"a":2} is a client bug, not two books.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON value")
		return models.BookInput{}, false
	}
	if err := in.NormalizeAndValidate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return models.BookInput{}, false
	}
	return in, true
}

func invalidJSONMessage(err error) string {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		if typeErr.Field != "" {
			return fmt.Sprintf("field %q has the wrong type", typeErr.Field)
		}
		return "request body must be a JSON object"
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		return "invalid JSON"
	}
	const unknown = "json: unknown field "
	if strings.HasPrefix(err.Error(), unknown) {
		return "unknown field " + strings.TrimPrefix(err.Error(), unknown)
	}
	return "invalid JSON"
}
