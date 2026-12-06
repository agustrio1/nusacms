package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/posts"
	"nusacms/internal/rbac"
)

type postPreviewPage struct {
	Shell
	PostID      string
	Title       string
	Slug        string
	Body        template.HTML
	Source      string
	StatusLabel string
	Tone        string
	Updated     string
	Empty       bool
	Error       string
}

func (h *PostsHandler) writePreview(w http.ResponseWriter, r *http.Request, status int, p *postPreviewPage) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	h.page(w, r, status, "admin/post-preview", p)
}

func (h *PostsHandler) previewError(w http.ResponseWriter, r *http.Request, postID, msg string) {
	h.writePreview(w, r, http.StatusUnprocessableEntity, &postPreviewPage{
		Shell: h.newShell(r, "Pratinjau artikel"), PostID: postID, Error: msg,
	})
}

func (h *PostsHandler) previewPage(r *http.Request, pv *posts.Preview, source string) *postPreviewPage {
	p := &postPreviewPage{
		Shell:  h.newShell(r, "Pratinjau artikel"),
		Title:  pv.Title,
		Body:   pv.HTML,
		Source: source,
		Empty:  strings.TrimSpace(string(pv.HTML)) == "",
	}
	if pv.Post != nil {
		p.PostID = pv.Post.ID
		p.Slug = pv.Post.Slug
		p.StatusLabel, p.Tone = postStatusView(pv.Post.Status)
		p.Updated = postDate(pv.Post.UpdatedAt)
	}
	return p
}

// Preview: GET /admin/posts/{id}/preview?rev=N
func (h *PostsHandler) Preview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	rev := 0
	if s := r.URL.Query().Get("rev"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			http.NotFound(w, r)
			return
		}
		rev = n
	}

	pv, err := h.posts.Preview(ctx, rbac.AccessFrom(ctx), id, rev)
	if err != nil {
		if m, ok := postUserError(err); ok {
			h.previewError(w, r, id, m)
			return
		}
		h.fail(w, r, err)
		return
	}

	source := "versi tersimpan"
	if pv.Revision > 0 {
		source = fmt.Sprintf("revisi #%d", pv.Revision)
		if pv.Autosave {
			source += " (autosave)"
		}
		source += ", " + postDate(pv.RevisionAt)
	}
	h.writePreview(w, r, http.StatusOK, h.previewPage(r, pv, source))
}

// PreviewDraft: POST /admin/posts/preview dan POST /admin/posts/{id}/preview.
// Merender isi editor yang belum disimpan; tidak menulis ke database.
func (h *PostsHandler) PreviewDraft(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id") // kosong untuk artikel baru

	_, in, msg := readPostForm(r)
	if msg != "" {
		h.previewError(w, r, id, msg)
		return
	}

	pv, err := h.posts.PreviewDraft(ctx, rbac.AccessFrom(ctx), id, in)
	if err != nil {
		if m, ok := postUserError(err); ok {
			h.previewError(w, r, id, m)
			return
		}
		h.fail(w, r, err)
		return
	}
	h.writePreview(w, r, http.StatusOK, h.previewPage(r, pv, "isi editor saat ini (belum tentu tersimpan)"))
}