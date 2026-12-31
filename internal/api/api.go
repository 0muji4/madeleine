// Package api writes the JSON that the delivery server returns to the script of the operator pages.
package api

import (
	"encoding/json"
	"log"
	"net/http"
)

// WriteJSON writes v to w as JSON with status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api: writing a response: %v", err)
	}
}

// WriteInvalid rejects a value that the operator entered. The script shows message at the input named field.
func WriteInvalid(w http.ResponseWriter, field, message string) {
	WriteJSON(w, http.StatusBadRequest, struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	}{field, message})
}
