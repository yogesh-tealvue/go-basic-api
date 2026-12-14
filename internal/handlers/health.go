package handlers

import "net/http"

// healthResponse is the body of GET /health.
type healthResponse struct {
	Status string `json:"status"`
}

// Health reports that this process can serve HTTP.
// It does not touch the book store. A 200 here means the server is up,
// which is the check you want before debugging a /books call.
func Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}
