// Package web menyimpan template HTML dan aset statis (di-embed ke binary)
// beserta renderernya.
package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
)

//go:embed templates
var templatesFS embed.FS

// Hanya CSS dan JS hasil build yang di-embed. static/uploads dan ui-kit.html
// sengaja tidak ikut. Jalankan "bun run build" sebelum "go build".
//
//go:embed static/css static/js
var staticFS embed.FS

type pageSpec struct {
	name  string   // nama yang dipakai handler
	entry string   // nama template (basename file layout) yang dieksekusi
	files []string // layout dulu, lalu partial, lalu file halaman
}

var adminPartials = []string{
	"templates/partials/sidebar.html",
	"templates/partials/header.html",
}

func adminPage(name, file string) pageSpec {
	files := append([]string{"templates/layouts/admin.html"}, adminPartials...)
	return pageSpec{name: name, entry: "admin.html", files: append(files, file)}
}

var pages = []pageSpec{
	{
		name:  "auth/login",
		entry: "auth.html",
		files: []string{"templates/layouts/auth.html", "templates/auth/login.html"},
	},
	{
		name:  "install/install",
		entry: "setup.html",
		files: []string{"templates/layouts/setup.html", "templates/install/install.html"},
	},
	adminPage("admin/dashboard", "templates/admin/dashboard.html"),
	adminPage("admin/notice", "templates/admin/notice.html"),
	adminPage("admin/roles", "templates/admin/roles.html"),
	adminPage("admin/categories", "templates/admin/categories.html"),
	adminPage("admin/tags", "templates/admin/tags.html"),
	adminPage("admin/posts", "templates/admin/posts.html"),
	adminPage("admin/post-edit", "templates/admin/post_edit.html"),
	adminPage("admin/post-preview", "templates/admin/post_preview.html"),
	adminPage("admin/media", "templates/admin/media.html"),
	adminPage("admin/media-edit", "templates/admin/media_edit.html"),
	adminPage("admin/pages", "templates/admin/pages.html"),
	adminPage("admin/page-edit", "templates/admin/page_edit.html"),
	adminPage("admin/page-preview", "templates/admin/page_preview.html"),
	adminPage("admin/comments", "templates/admin/comments.html"),
	adminPage("admin/comment-view", "templates/admin/comment_view.html"),
	adminPage("admin/discussion", "templates/admin/discussion.html"),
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
		t, err := template.ParseFS(templatesFS, p.files...)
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

// RenderFragment merender satu blok template bernama (untuk respons HTMX
// parsial), dari kumpulan template milik halaman "name".
func (r *Renderer) RenderFragment(w http.ResponseWriter, status int, name, fragment string, data any) error {
	t, ok := r.tpl[name]
	if !ok {
		return fmt.Errorf("template %q is not registered", name)
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, fragment, data); err != nil {
		return fmt.Errorf("execute fragment %s/%s: %w", name, fragment, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}

// noDirFS menolak membuka direktori, sehingga http.FileServer tidak
// menampilkan daftar isi folder.
type noDirFS struct{ files http.FileSystem }

func (n noDirFS) Open(name string) (http.File, error) {
	f, err := n.files.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}

// StaticHandler melayani GET /static/* dari aset yang di-embed.
// cacheControl dipasang pada semua respons aset.
func StaticHandler(cacheControl string) (http.Handler, error) {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, fmt.Errorf("static fs: %w", err)
	}
	files := http.FileServer(noDirFS{files: http.FS(sub)})
	return http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControl)
		files.ServeHTTP(w, r)
	})), nil
}