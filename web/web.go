// Package web menyimpan template HTML (di-embed ke binary) dan renderernya.
package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/http"
)

//go:embed templates
var templatesFS embed.FS

type pageSpec struct {
	name   string // nama yang dipakai handler
	layout string
	page   string
	entry  string // nama template layout yang dieksekusi
}

var pages = []pageSpec{
	{"auth/login", "templates/layouts/auth.html", "templates/auth/login.html", "auth.html"},
}

// Renderer merender halaman HTML dari template yang sudah di-parse.
type Renderer struct {
	tpl   map[string]*template.Template
	entry map[string]string
}

// NewRenderer mem-parse semua halaman sekali saat startup.
func NewRenderer() (*Renderer, error) {
	r := &Renderer{
		tpl:   make(map[string]*template.Template, len(pages)),
		entry: make(map[string]string, len(pages)),
	}
	for _, p := range pages {
		t, err := template.ParseFS(templatesFS, p.layout, p.page)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", p.name, err)
		}
		r.tpl[p.name] = t
		r.entry[p.name] = p.entry
	}
	return r, nil
}

// Render mengeksekusi template ke buffer dulu, sehingga error di tengah
// render tidak menghasilkan halaman setengah jadi.
func (r *Renderer) Render(w http.ResponseWriter, status int, name string, data any) error {
	t, ok := r.tpl[name]
	if !ok {
		return fmt.Errorf("template %q is not registered", name)
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, r.entry[name], data); err != nil {
		return fmt.Errorf("execute template %s: %w", name, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}