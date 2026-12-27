// Package web serves a wikied repository over HTTP.
package web

import (
	"fmt"
	"net/http"
)

// NewHandler returns the HTTP handler for the whole web server.
// Paths other than pages start with "/@", which no page slug can use.
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", handleHome)
	return mux
}

// handleHome is a placeholder until page views are added.
func handleHome(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "wikied is running")
}
