package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/pages"
	"nusacms/internal/rbac"
)

// PagesHandler menangani daftar halaman, editor, status, dan pratinjau.
type PagesHandler struct {
	*AdminHandler
	pages *pages.Service
}

func NewPagesHandler(admin *AdminHandler, p *pages.Service) *PagesHandler {
	return &PagesHandler{AdminHandler: admin, pages: p}
}

var pageNotices = map[string]string{
	"created":  "Draf halaman dibuat.",
	"saved":    "Perubahan tersimpan.",
	"status":   "Status halaman diperbarui.",
	"trashed":  "Halaman dipindahkan ke sampah.",
	"restored": "Halaman dipulihkan.",
	"revision": "Isi revisi dipulihkan dan tercatat sebagai revisi baru.",
	"deleted":  "Halaman dihapus permanen.",
}

func pageStatusView(s pages.Status) (label, tone string) {
	switch s {
	case pages.StatusDraft:
		return "Draf", "neutral"
	case pages.StatusPublished:
		return "Terbit", "success"
	case pages.StatusTrashed:
		return "Sampah", "neutral"
	}
	return string(s), "neutral"
}

// pageUserError: galat yang bisa diperbaiki pengguna menjadi pesan formulir.
func pageUserError(err error) (string, bool) {
	switch {
	case errors.Is(err, pages.ErrStale):
		return "Halaman sudah berubah di tempat lain. Salin perubahanmu, muat ulang halaman, lalu simpan lagi.", true
	case errors.Is(err, pages.ErrConflict):
		return "Slug sudah dipakai halaman lain.", true
	case errors.Is(err, pages.ErrInvalidInput):
		return strings.TrimPrefix(err.Error(), pages.ErrInvalidInput.Error()+": "), true
	}
	return "", false
}

// fail menangani galat yang tidak bisa diperbaiki lewat formulir.
func (h *PagesHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		h.forbidden(w, r)
	case errors.Is(err, pages.ErrNotFound):
		http.NotFound(w, r)
	default:
		h.log.ErrorContext(r.Context(), "pages", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// ---------- daftar ----------

type pgRow struct {
	ID, Title, Slug, StatusLabel, Tone, Updated, Indent string
	Depth                                               int
	Trashed                                             bool
}

type pgTab struct {
	Label, Value string
	Count        int64
	Active       bool
}

type pagesPage struct {
	Shell
	Rows      []pgRow
	Tabs      []pgTab
	Status    string
	Q         string
	Total     int
	Notice    string
	CanCreate bool
	CanManage bool
	Truncated bool
	Max       int
}

// List: GET /admin/pages
func (h *PagesHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	qs := r.URL.Query()

	status := pages.Status(qs.Get("status"))
	if status != "" && !status.Valid() {
		status = ""
	}

	res, err := h.pages.List(ctx, acc, pages.ListParams{Status: status, Search: qs.Get("q")})
	if err != nil {
		if errors.Is(err, pages.ErrInvalidInput) {
			http.Redirect(w, r, "/admin/pages", http.StatusSeeOther)
			return
		}
		h.fail(w, r, err)
		return
	}

	p := &pagesPage{
		Shell:     h.newShell(r, "Halaman", dashboardCrumb),
		Status:    string(status),
		Q:         strings.TrimSpace(qs.Get("q")),
		Total:     len(res.Items),
		Notice:    pageNotices[qs.Get("notice")],
		CanCreate: acc.Can(ctx, pages.PermCreate) || acc.Can(ctx, pages.PermManage),
		CanManage: acc.Can(ctx, pages.PermManage),
		Truncated: res.Truncated,
		Max:       pages.MaxListed,
	}

	var rows []pages.Row
	if p.Q == "" {
		rows = pages.Flatten(res.Items) // pohon berindentasi
	} else {
		for _, n := range res.Items { // hasil pencarian: datar
			rows = append(rows, pages.Row{Node: n})
		}
	}
	for _, it := range rows {
		label, tone := pageStatusView(it.Status)
		p.Rows = append(p.Rows, pgRow{
			ID: it.ID, Title: it.Title, Slug: it.Slug,
			StatusLabel: label, Tone: tone,
			Updated: postDate(it.UpdatedAt),
			Indent:  postIndentClass(it.Depth), Depth: it.Depth,
			Trashed: it.Status == pages.StatusTrashed,
		})
	}

	var all int64
	for s, n := range res.Counts {
		if s != pages.StatusTrashed {
			all += n
		}
	}
	tabs := []struct {
		Label string
		S     pages.Status
	}{
		{"Semua", ""}, {"Draf", pages.StatusDraft},
		{"Terbit", pages.StatusPublished}, {"Sampah", pages.StatusTrashed},
	}
	for _, t := range tabs {
		n := res.Counts[t.S]
		if t.S == "" {
			n = all
		}
		p.Tabs = append(p.Tabs, pgTab{Label: t.Label, Value: string(t.S), Count: n, Active: t.S == status})
	}

	if isHTMX(r) && r.Header.Get("HX-Target") == "page-list" {
		w.Header().Set("Cache-Control", "no-store")
		if err := h.render.RenderFragment(w, http.StatusOK, "admin/pages", "page-list", p); err != nil {
			h.log.ErrorContext(ctx, "render page-list", slog.Any("error", err))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		}
		return
	}
	h.page(w, r, http.StatusOK, "admin/pages", p)
}

// ---------- editor ----------

type pgForm struct {
	Title, Slug, Content         string
	ParentID, Template           string
	MenuOrder                    string
	FeaturedMediaID              string
	SEOTitle, SEODesc, Canonical string
	BaseUpdatedAt                string
}

type pgOption struct{ Value, Label string }

type pgEditPage struct {
	Shell
	Form        pgForm
	PageID      string
	StatusLabel string
	Tone        string
	Locked      bool
	CanPublish  bool
	CanDelete   bool
	Parents     []pgOption
	Templates   []pgOption
	Actions     []postAction
	Updated     string
	PublishedAt string
	Revisions   []postRevisionRow
	Error       string
	Notice      string
}

func pageActions(from pages.Status, canPublish bool) []postAction {
	if !canPublish {
		return nil // terbit dan kembali ke draf butuh pages.manage
	}
	var out []postAction
	if pages.CanTransition(from, pages.StatusPublished) {
		out = append(out, postAction{Label: "Terbitkan", Value: string(pages.StatusPublished), Primary: true})
	}
	if pages.CanTransition(from, pages.StatusDraft) {
		out = append(out, postAction{Label: "Kembalikan ke draf", Value: string(pages.StatusDraft)})
	}
	return out
}

func formFromPage(p *pages.Page) pgForm {
	blocksJSON := strings.TrimSpace(string(p.Blocks))
	if blocksJSON == "" {
		blocksJSON = "[]"
	}
	return pgForm{
		Title: p.Title, Slug: p.Slug,
		Content:  `{"version":1,"blocks":` + blocksJSON + `}`,
		ParentID: p.ParentID, Template: p.Template,
		MenuOrder:       strconv.Itoa(p.MenuOrder),
		FeaturedMediaID: p.FeaturedMediaID,
		SEOTitle:        p.SEO.Title, SEODesc: p.SEO.Description, Canonical: p.SEO.CanonicalURL,
		BaseUpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// readPageForm membaca formulir editor. Pesan tidak kosong = formulir rusak.
func readPageForm(r *http.Request) (pgForm, pages.Input, string) {
	if err := r.ParseForm(); err != nil {
		return pgForm{}, pages.Input{}, "Data formulir tidak bisa dibaca atau terlalu besar."
	}
	v := r.PostForm
	f := pgForm{
		Title: v.Get("title"), Slug: v.Get("slug"), Content: v.Get("content"),
		ParentID: v.Get("parent_id"), Template: v.Get("template"),
		MenuOrder:       v.Get("menu_order"),
		FeaturedMediaID: v.Get("featured_media_id"),
		SEOTitle:        v.Get("seo_title"), SEODesc: v.Get("seo_description"),
		Canonical:     v.Get("canonical_url"),
		BaseUpdatedAt: v.Get("base_updated_at"),
	}
	in := pages.Input{
		Title: f.Title, Slug: f.Slug, ParentID: f.ParentID, Template: f.Template,
		Content:         json.RawMessage(f.Content),
		FeaturedMediaID: f.FeaturedMediaID,
		SEO:             pages.SEO{Title: f.SEOTitle, Description: f.SEODesc, CanonicalURL: f.Canonical},
	}
	if s := strings.TrimSpace(f.MenuOrder); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return f, in, "Urutan harus berupa angka."
		}
		in.MenuOrder = n
	}
	if s := strings.TrimSpace(f.BaseUpdatedAt); s != "" {
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return f, in, "Penanda versi halaman tidak valid. Muat ulang halaman."
		}
		in.BaseUpdatedAt = &t
	}
	return f, in, ""
}

func (h *PagesHandler) showEditor(w http.ResponseWriter, r *http.Request, status int, page *pages.Page, form pgForm, errMsg, notice string) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)

	title := "Tulis halaman"
	selfID := ""
	if page != nil {
		title = "Ubah halaman"
		selfID = page.ID
	}

	p := &pgEditPage{
		Shell:      h.newShell(r, title, dashboardCrumb, Crumb{Label: "Halaman", URL: "/admin/pages"}),
		Form:       form,
		Error:      errMsg,
		Notice:     notice,
		CanPublish: acc.Can(ctx, pages.PermManage),
		CanDelete:  acc.Can(ctx, pages.PermManage),
	}

	opts, err := h.pages.ParentOptions(ctx, acc, selfID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	for _, o := range opts {
		p.Parents = append(p.Parents, pgOption{Value: o.ID, Label: strings.Repeat("— ", o.Depth) + o.Title})
	}
	for _, t := range pages.Templates {
		p.Templates = append(p.Templates, pgOption{Value: t.Value, Label: t.Label})
	}

	if page != nil {
		p.PageID = page.ID
		p.StatusLabel, p.Tone = pageStatusView(page.Status)
		p.Locked = page.Status == pages.StatusTrashed
		p.Updated = postDate(page.UpdatedAt)
		if page.PublishedAt != nil {
			p.PublishedAt = postDate(*page.PublishedAt)
		}
		if !p.Locked {
			p.Actions = pageActions(page.Status, p.CanPublish)
		}
		revs, rerr := h.pages.ListRevisions(ctx, acc, page.ID)
		if rerr != nil {
			h.log.WarnContext(ctx, "list page revisions", slog.Any("error", rerr))
		}
		for i, rv := range revs {
			if i >= 10 {
				break
			}
			p.Revisions = append(p.Revisions, postRevisionRow{
				Number: rv.Number, When: postDate(rv.CreatedAt), Autosave: rv.IsAutosave,
			})
		}
	}
	h.page(w, r, status, "admin/page-edit", p)
}

// rerender menampilkan ulang editor halaman yang sudah ada dengan pesan galat.
func (h *PagesHandler) rerender(w http.ResponseWriter, r *http.Request, id string, form *pgForm, msg string) {
	ctx := r.Context()
	cur, err := h.pages.Get(ctx, rbac.AccessFrom(ctx), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f := formFromPage(cur)
	if form != nil {
		f = *form
	}
	h.showEditor(w, r, http.StatusUnprocessableEntity, cur, f, msg, "")
}

// New: GET /admin/pages/create
func (h *PagesHandler) New(w http.ResponseWriter, r *http.Request) {
	h.showEditor(w, r, http.StatusOK, nil,
		pgForm{Template: pages.DefaultTemplate, MenuOrder: "0", Content: `{"version":1,"blocks":[]}`}, "", "")
}

// Edit: GET /admin/pages/{id}/edit
func (h *PagesHandler) Edit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cur, err := h.pages.Get(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.showEditor(w, r, http.StatusOK, cur, formFromPage(cur), "", pageNotices[r.URL.Query().Get("notice")])
}

// Create: POST /admin/pages
func (h *PagesHandler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form, in, msg := readPageForm(r)
	if msg != "" {
		h.showEditor(w, r, http.StatusUnprocessableEntity, nil, form, msg, "")
		return
	}
	created, err := h.pages.Create(ctx, rbac.AccessFrom(ctx), in)
	if err != nil {
		if m, ok := pageUserError(err); ok {
			h.showEditor(w, r, http.StatusUnprocessableEntity, nil, form, m, "")
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/pages/"+created.ID+"/edit?notice=created", http.StatusSeeOther)
}

// Update: POST /admin/pages/{id}
func (h *PagesHandler) Update(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	form, in, msg := readPageForm(r)
	if msg != "" {
		h.rerender(w, r, id, &form, msg)
		return
	}
	if _, err := h.pages.Update(ctx, rbac.AccessFrom(ctx), id, in); err != nil {
		if m, ok := pageUserError(err); ok {
			h.rerender(w, r, id, &form, m)
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/pages/"+id+"/edit?notice=saved", http.StatusSeeOther)
}

// Status: POST /admin/pages/{id}/status
func (h *PagesHandler) Status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	target := pages.Status(r.PostFormValue("status"))
	if _, err := h.pages.Transition(ctx, rbac.AccessFrom(ctx), id, target); err != nil {
		if m, ok := pageUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}
	notice := "status"
	if target == pages.StatusTrashed {
		notice = "trashed"
	}
	if r.PostFormValue("next") == "list" || target == pages.StatusTrashed {
		http.Redirect(w, r, "/admin/pages?notice="+notice, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/pages/"+id+"/edit?notice="+notice, http.StatusSeeOther)
}

// Restore: POST /admin/pages/{id}/restore
func (h *PagesHandler) Restore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	_ = r.ParseForm()
	if _, err := h.pages.Restore(ctx, rbac.AccessFrom(ctx), id); err != nil {
		if m, ok := pageUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}
	if r.PostFormValue("next") == "list" {
		http.Redirect(w, r, "/admin/pages?status=trashed&notice=restored", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/pages/"+id+"/edit?notice=restored", http.StatusSeeOther)
}

// Delete: POST /admin/pages/{id}/delete (hapus permanen, hanya dari sampah)
func (h *PagesHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if err := h.pages.DeletePermanently(ctx, rbac.AccessFrom(ctx), id); err != nil {
		if m, ok := pageUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/pages?status=trashed&notice=deleted", http.StatusSeeOther)
}

// RestoreRevision: POST /admin/pages/{id}/revisions/{n}/restore
func (h *PagesHandler) RestoreRevision(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := h.pages.RestoreRevision(ctx, rbac.AccessFrom(ctx), id, n); err != nil {
		if m, ok := pageUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/pages/"+id+"/edit?notice=revision", http.StatusSeeOther)
}

// Autosave: POST /admin/pages/{id}/autosave (JSON)
func (h *PagesHandler) Autosave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, in, msg := readPageForm(r)
	if msg != "" {
		postJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": msg})
		return
	}
	if err := h.pages.Autosave(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id"), in); err != nil {
		switch {
		case errors.Is(err, rbac.ErrForbidden):
			postJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Tidak diizinkan."})
		case errors.Is(err, pages.ErrNotFound):
			postJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Halaman tidak ditemukan."})
		default:
			if m, ok := pageUserError(err); ok {
				postJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": m})
				return
			}
			h.log.ErrorContext(ctx, "page autosave", slog.Any("error", err))
			postJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Gagal menyimpan otomatis."})
		}
		return
	}
	postJSON(w, http.StatusOK, map[string]any{"ok": true, "at": postDate(time.Now())})
}

// ---------- pratinjau ----------

type pgPreviewPage struct {
	Shell
	PageID      string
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

func (h *PagesHandler) writePreview(w http.ResponseWriter, r *http.Request, status int, p *pgPreviewPage) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	h.page(w, r, status, "admin/page-preview", p)
}

func (h *PagesHandler) previewError(w http.ResponseWriter, r *http.Request, id, msg string) {
	h.writePreview(w, r, http.StatusUnprocessableEntity, &pgPreviewPage{
		Shell: h.newShell(r, "Pratinjau halaman"), PageID: id, Error: msg,
	})
}

func (h *PagesHandler) previewPage(r *http.Request, pv *pages.Preview, source string) *pgPreviewPage {
	p := &pgPreviewPage{
		Shell:  h.newShell(r, "Pratinjau halaman"),
		Title:  pv.Title,
		Body:   pv.HTML,
		Source: source,
		Empty:  strings.TrimSpace(string(pv.HTML)) == "",
	}
	if pv.Page != nil {
		p.PageID = pv.Page.ID
		p.Slug = pv.Page.Slug
		p.StatusLabel, p.Tone = pageStatusView(pv.Page.Status)
		p.Updated = postDate(pv.Page.UpdatedAt)
	}
	return p
}

// Preview: GET /admin/pages/{id}/preview?rev=N
func (h *PagesHandler) Preview(w http.ResponseWriter, r *http.Request) {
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
	pv, err := h.pages.Preview(ctx, rbac.AccessFrom(ctx), id, rev)
	if err != nil {
		if m, ok := pageUserError(err); ok {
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

// PreviewDraft: POST /admin/pages/preview dan POST /admin/pages/{id}/preview.
// Merender isi editor yang belum disimpan; tidak menulis ke database.
func (h *PagesHandler) PreviewDraft(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id") // kosong untuk halaman baru

	_, in, msg := readPageForm(r)
	if msg != "" {
		h.previewError(w, r, id, msg)
		return
	}
	pv, err := h.pages.PreviewDraft(ctx, rbac.AccessFrom(ctx), id, in)
	if err != nil {
		if m, ok := pageUserError(err); ok {
			h.previewError(w, r, id, m)
			return
		}
		h.fail(w, r, err)
		return
	}
	h.writePreview(w, r, http.StatusOK, h.previewPage(r, pv, "isi editor saat ini (belum tentu tersimpan)"))
}