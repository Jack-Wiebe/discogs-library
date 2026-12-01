package server

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
)

// assets holds the page template and the browser-side files. They live inside
// this package so the same copy is used by the server and by its tests, and
// so a missing file is a compile error rather than a runtime surprise.
//
//go:embed templates static
var assets embed.FS

type templateSet struct {
	tpl *template.Template
}

func parseTemplates(fsys fs.FS) (*templateSet, error) {
	tpl, err := template.ParseFS(fsys, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("server: parse templates: %w", err)
	}
	return &templateSet{tpl: tpl}, nil
}

func (t *templateSet) execute(w io.Writer, data pageData) error {
	return t.tpl.ExecuteTemplate(w, "collection.html", data)
}
