package web

import (
	"bytes"
	"embed"
	"html/template"
	"log"
	"net/http"
)

//go:embed templates static
var files embed.FS

var homeTemplate = parseTemplate("home.html")

// parseTemplate parses the page template name together with the base layout.
// The page template must define "title" and "content".
func parseTemplate(name string) *template.Template {
	return template.Must(template.ParseFS(files, "templates/layout.html", "templates/"+name))
}

// render writes a page made from t and data.
// It runs t before writing, so a failure does not send half of a page.
func render(w http.ResponseWriter, t *template.Template, data any) {
	var buf bytes.Buffer
	err := t.Execute(&buf, data)
	if err != nil {
		log.Printf("render %s: %v", t.Name(), err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}

func handleStyle(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, files, "static/style.css")
}
