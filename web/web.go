// Package web serves a wikied repository over HTTP.
package web

import "net/http"

// NewHandler returns the HTTP handler for the whole web server.
// Paths other than pages start with "/@", which no page slug can use.
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", handleHome)
	mux.HandleFunc("GET /@static/style.css", handleStyle)
	return mux
}

// handleHome is a placeholder until page views are added.
func handleHome(w http.ResponseWriter, r *http.Request) {
	render(w, homeTemplate, nil)
}
