package http

import (
	"encoding/json"
	"net/http"
)

type errorResponse struct {
	Error string `json:"error"`
}

func respond(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func notImplemented(w http.ResponseWriter, what string) {
	respond(w, http.StatusNotImplemented, errorResponse{Error: what + ": not implemented — see IMPLEMENTATION.md §9"})
}
