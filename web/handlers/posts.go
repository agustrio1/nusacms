
package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/posts"
	"nusacms/internal/rbac"
	"nusacms/internal/taxonomy"
)

// PostsHandler menangani daftar artikel, editor, dan alur statusnya.
type PostsHandler struct {
	*AdminHandler
	posts *posts.Service
	tax   *taxonomy.Service
}

func NewPostsHandler(admin *AdminHandler, p *posts.Service, t *taxonomy.Service) *PostsHandler {
	return &PostsHandler{AdminHandler: admin, posts: p, tax: t}
}

const postsPerPage = 20

var postNotices = map[string]string{
	"created":  "Draf artikel dibuat.",
	"saved":    "Perubahan tersimpan.",
	"status":   "Status artikel diperbarui.",
	"trashed":  "Artikel dipindahkan ke sampah.",
	"restored": "Artikel dipulihkan.",
	"revision": "Isi revisi dipulihkan dan tercatat sebagai revisi baru.",
	"deleted":  "Artikel dihapus permanen.",
}

var postMonths = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// postDate memformat waktu dalam zona waktu server.
func postDate(t time.Time) string {
	t = t.In(time.Local)
	return fmt.Sprintf("%d %s %d, %02d:%02d", t.Day(), postMonths[t.Month()-1], t.Year(), t.Hour(), t.Minute())
}

func postStatusView(s posts.Status) (label, tone string) {
	switch s {
	case posts.StatusDraft:
		return "Draf", "neutral"
	case posts.StatusPending:
		return "Menunggu review", "warning"
	case posts.StatusScheduled:
		return "Terjadwal", "info"
	case posts.StatusPublished:
		return "Terbit", "success"
	case posts.StatusArchived:
		return "Diarsipkan", "neutral"
	case posts.StatusTrashed:
		return "Sampah", "neutral"
	}
	return string(s), "neutral"
}

func postNeedsPublish(s posts.Status) bool {
	return s == posts.StatusPublished || s == posts.StatusScheduled || s == posts.StatusArchived
}

// postUserError: galat yang bisa diperbaiki pengguna menjadi pesan formulir.
func postUserError(err error) (string, bool) {
	switch {
	case errors.Is(err, posts.ErrStale):
		return "Artikel sudah berubah di tempat lain. Salin perubahanmu, muat ulang halaman, lalu simpan lagi.", true
	case errors.Is(err, posts.ErrConflict):
		return "Slug sudah dipakai artikel lain.", true
	case errors.Is(err, posts.ErrInvalidInput):
		return strings.TrimPrefix(err.Error(), posts.ErrInvalidInput.Error()+": "), true
	case errors.Is(err, taxonomy.ErrInvalidInput):
		return strings.TrimPrefix(err.Error(), taxonomy.ErrInvalidInput.Error()+": "), true
	case errors.Is(err, taxonomy.ErrConflict):
		return "Tag bentrok dengan permintaan lain. Coba simpan lagi.", true
	}
	return "", false
}

// fail menangani galat yang tidak bisa diperbaiki lewat formulir.
func (h *PostsHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		h.forbidden(w, r)
	case errors.Is(err, posts.ErrNotFound), errors.Is(err, taxonomy.ErrNotFound):
		http.NotFound(w, r)
	default:
		h.log.ErrorContext(r.Context(), "posts", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func postJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ---------- daftar ----------

type postRow struct {
	ID, Title, Slug   string
	StatusLabel, Tone string
	Categories        string
	Updated           string
	Featured, Sticky  bool
	Trashed           bool
}

type postTab struct {
	Label, Value string
	Count        int64
	Active       bool
}

type postOption struct{ Value, Label string }

type postsPage struct {
	Shell
	Rows       []postRow
	Tabs       []postTab
	Sorts      []postOption
	Status     string
	Q          string
	Sort       string
	Total      int64
	Page       int
	Prev, Next int
	Notice     string
	CanCreate  bool
	CanDelete  bool
}

var postSorts = []postOption{
	{"updated", "Terbaru diubah"},
	{"created", "Terbaru dibuat"},
	{"published", "Tanggal terbit"},
	{"title", "Judul A–Z"},
}

// List: GET /admin/posts
func (h *PostsHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	qs := r.URL.Query()

	status := posts.Status(qs.Get("status"))
	if status != "" && !status.Valid() {
		status = ""
	}

	sort := qs.Get("sort")
	known := false
	for _, s := range postSorts {
		if s.Value == sort {
			known = true
		}
	}
	if !known {
		sort = "updated"
	}

	page, _ := strconv.Atoi(qs.Get("page"))

	res, err := h.posts.List(ctx, acc, posts.ListParams{
		Status: status, Search: qs.Get("q"), Sort: sort, Page: page, PerPage: postsPerPage,
	})
	if err != nil {
		if errors.Is(err, posts.ErrInvalidInput) {
			http.Redirect(w, r, "/admin/posts", http.StatusSeeOther)
			return
		}
		h.fail(w, r, err)
		return
	}

	p := &postsPage{
		Shell:     h.newShell(r, "Artikel"),
		Sorts:     postSorts,
		Status:    string(status),
		Q:         strings.TrimSpace(qs.Get("q")),
		Sort:      sort,
		Total:     res.Total,
		Page:      res.Page,
		Notice:    postNotices[qs.Get("notice")],
		CanCreate: acc.Can(ctx, rbac.PermPostsCreate),
		CanDelete: acc.Can(ctx, rbac.PermPostsDelete),
	}

	for _, it := range res.Items {
		label, tone := postStatusView(it.Status)
		names := make([]string, 0, len(it.Categories))
		for _, c := range it.Categories {
			names = append(names, c.Name)
		}
		p.Rows = append(p.Rows, postRow{
			ID: it.ID, Title: it.Title, Slug: it.Slug,
			StatusLabel: label, Tone: tone,
			Categories: strings.Join(names, ", "),
			Updated:    postDate(it.UpdatedAt),
			Featured:   it.IsFeatured, Sticky: it.IsSticky,
			Trashed: it.Status == posts.StatusTrashed,
		})
	}

	var all int64
	for s, n := range res.Counts {
		if s != posts.StatusTrashed {
			all += n
		}
	}

	tabs := []struct {
		Label string
		S     posts.Status
	}{
		{"Semua", ""}, {"Draf", posts.StatusDraft}, {"Review", posts.StatusPending},
		{"Terjadwal", posts.StatusScheduled}, {"Terbit", posts.StatusPublished},
		{"Arsip", posts.StatusArchived}, {"Sampah", posts.StatusTrashed},
	}

	for _, t := range tabs {
		n := res.Counts[t.S]
		if t.S == "" {
			n = all
		}
		p.Tabs = append(p.Tabs, postTab{
			Label: t.Label, Value: string(t.S), Count: n, Active: t.S == status,
		})
	}

	pages := int((res.Total + int64(res.PerPage) - 1) / int64(res.PerPage))
	if res.Page > 1 {
		p.Prev = res.Page - 1
	}
	if res.Page < pages {
		p.Next = res.Page + 1
	}

	if isHTMX(r) && r.Header.Get("HX-Target") == "post-list" {
		w.Header().Set("Cache-Control", "no-store")
		if err := h.render.RenderFragment(w, http.StatusOK, "admin/posts", "post-list", p); err != nil {
			h.log.ErrorContext(ctx, "render post-list", slog.Any("error", err))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		}
		return
	}

	h.page(w, r, http.StatusOK, "admin/posts", p)
}

// ---------- editor ----------

type postForm struct {
	Title, Slug, Excerpt, Content string
	FeaturedMediaID               string
	IsFeatured, IsSticky          bool
	AllowComments                 bool
	SEOTitle, SEODesc, Canonical  string
	CategoryIDs                   []string
	PrimaryCategoryID             string
	Tags                          string
	BaseUpdatedAt                 string
}

type postCatOption struct {
	ID, Name, Class string
	Checked         bool
	Primary         bool
}

type postAction struct {
	Label, Value string
	Primary      bool
}

type postRevisionRow struct {
	Number   int
	When     string
	Autosave bool
}

type postEditPage struct {
	Shell
	Form           postForm
	PostID         string
	StatusLabel    string
	Tone           string
	Locked         bool
	CanCreate      bool
	CanPublish     bool
	CanDelete      bool
	Categories     []postCatOption
	Actions        []postAction
	ShowDate       bool
	Updated        string
	PublishedLabel string
	PublishedAt    string
	Revisions      []postRevisionRow
	Error          string
	Notice         string
}

func postIndentClass(depth int) string {
	switch {
	case depth <= 0:
		return ""
	case depth == 1:
		return "ml-4"
	case depth == 2:
		return "ml-8"
	case depth == 3:
		return "ml-12"
	}
	return "ml-16"
}

func postActions(from posts.Status, canPublish bool) []postAction {
	var out []postAction

	add := func(to posts.Status, label string, primary bool) {
		if !posts.CanTransition(from, to) {
			return
		}
		if (postNeedsPublish(from) || postNeedsPublish(to)) && !canPublish {
			return
		}
		out = append(out, postAction{Label: label, Value: string(to), Primary: primary})
	}

	pub, sch := "Terbitkan", "Jadwalkan"
	if from == posts.StatusScheduled {
		pub, sch = "Terbitkan sekarang", "Ubah jadwal"
	}

	add(posts.StatusPublished, pub, true)
	add(posts.StatusScheduled, sch, false)
	add(posts.StatusPending, "Ajukan untuk review", !canPublish)
	add(posts.StatusDraft, "Kembalikan ke draf", false)
	add(posts.StatusArchived, "Arsipkan", false)

	return out
}

func formFromPost(p *posts.Post) postForm {
	blocksJSON := strings.TrimSpace(string(p.Blocks))
	if blocksJSON == "" {
		blocksJSON = "[]"
	}

	f := postForm{
		Title: p.Title, Slug: p.Slug, Excerpt: p.Excerpt,
		Content:         `{"version":1,"blocks":` + blocksJSON + `}`,
		FeaturedMediaID: p.FeaturedMediaID,
		IsFeatured:      p.IsFeatured, IsSticky: p.IsSticky, AllowComments: p.AllowComments,
		SEOTitle: p.SEO.Title, SEODesc: p.SEO.Description, Canonical: p.SEO.CanonicalURL,
		BaseUpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}

	for _, c := range p.Categories {
		f.CategoryIDs = append(f.CategoryIDs, c.ID)
		if c.IsPrimary {
			f.PrimaryCategoryID = c.ID
		}
	}

	names := make([]string, 0, len(p.Tags))
	for _, t := range p.Tags {
		names = append(names, t.Name)
	}
	f.Tags = strings.Join(names, ", ")

	return f
}

func splitTags(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// readPostForm membaca formulir editor. Pesan tidak kosong = formulir rusak.
func readPostForm(r *http.Request) (postForm, posts.PostInput, string) {
	if err := r.ParseForm(); err != nil {
		return postForm{}, posts.PostInput{}, "Data formulir tidak bisa dibaca atau terlalu besar."
	}

	v := r.PostForm
	f := postForm{
		Title: v.Get("title"), Slug: v.Get("slug"), Excerpt: v.Get("excerpt"),
		Content:         v.Get("content"),
		FeaturedMediaID: v.Get("featured_media_id"),
		IsFeatured:      v.Get("is_featured") == "1",
		IsSticky:        v.Get("is_sticky") == "1",
		AllowComments:   v.Get("allow_comments") == "1",
		SEOTitle:        v.Get("seo_title"), SEODesc: v.Get("seo_description"),
		Canonical:         v.Get("canonical_url"),
		CategoryIDs:       v["category_ids"],
		PrimaryCategoryID: v.Get("primary_category_id"),
		Tags:              v.Get("tags"),
		BaseUpdatedAt:     v.Get("base_updated_at"),
	}

	in := posts.PostInput{
		Title: f.Title, Slug: f.Slug, Excerpt: f.Excerpt,
		Content:         json.RawMessage(f.Content),
		FeaturedMediaID: f.FeaturedMediaID,
		IsFeatured:      f.IsFeatured, IsSticky: f.IsSticky, AllowComments: f.AllowComments,
		SEO:         posts.SEO{Title: f.SEOTitle, Description: f.SEODesc, CanonicalURL: f.Canonical},
		CategoryIDs: f.CategoryIDs, PrimaryCategoryID: f.PrimaryCategoryID,
		Tags: splitTags(f.Tags),
	}

	if s := strings.TrimSpace(f.BaseUpdatedAt); s != "" {
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return f, in, "Penanda versi artikel tidak valid. Muat ulang halaman."
		}
		in.BaseUpdatedAt = &t
	}

	return f, in, ""
}

func (h *PostsHandler) showEditor(w http.ResponseWriter, r *http.Request, status int, post *posts.Post, form postForm, errMsg, notice string) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)

	title := "Tulis artikel"
	if post != nil {
		title = "Ubah artikel"
	}

	p := &postEditPage{
		Shell:      h.newShell(r, title),
		Form:       form,
		Error:      errMsg,
		Notice:     notice,
		CanCreate:  acc.Can(ctx, rbac.PermPostsCreate),
		CanPublish: acc.Can(ctx, rbac.PermPostsPublish),
		CanDelete:  acc.Can(ctx, rbac.PermPostsDelete),
	}

	cats, err := h.tax.ListCategories(ctx, acc)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	chosen := make(map[string]bool, len(form.CategoryIDs))
	for _, id := range form.CategoryIDs {
		chosen[strings.ToLower(strings.TrimSpace(id))] = true
	}

	for _, row := range taxonomy.Flatten(cats) {
		p.Categories = append(p.Categories, postCatOption{
			ID: row.ID, Name: row.Name, Class: postIndentClass(row.Depth),
			Checked: chosen[row.ID], Primary: form.PrimaryCategoryID == row.ID,
		})
	}

	if post != nil {
		p.PostID = post.ID
		p.StatusLabel, p.Tone = postStatusView(post.Status)
		p.Locked = post.Status == posts.StatusTrashed
		p.Updated = postDate(post.UpdatedAt)

		if post.PublishedAt != nil {
			p.PublishedAt = postDate(*post.PublishedAt)
			p.PublishedLabel = "Terbit"
			if post.Status == posts.StatusScheduled {
				p.PublishedLabel = "Dijadwalkan"
			}
		}

		if !p.Locked {
			p.Actions = postActions(post.Status, p.CanPublish)
			for _, a := range p.Actions {
				if a.Value == string(posts.StatusPublished) || a.Value == string(posts.StatusScheduled) {
					p.ShowDate = true
				}
			}
		}

		revs, rerr := h.posts.ListRevisions(ctx, acc, post.ID)
		if rerr != nil {
			h.log.WarnContext(ctx, "list revisions", slog.Any("error", rerr))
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

	h.page(w, r, status, "admin/post-edit", p)
}

// rerender menampilkan ulang editor artikel yang sudah ada dengan pesan galat.
func (h *PostsHandler) rerender(w http.ResponseWriter, r *http.Request, id string, form *postForm, msg string) {
	ctx := r.Context()
	cur, err := h.posts.Get(ctx, rbac.AccessFrom(ctx), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	f := formFromPost(cur)
	if form != nil {
		f = *form
	}

	h.showEditor(w, r, http.StatusUnprocessableEntity, cur, f, msg, "")
}

// New: GET /admin/posts/create
func (h *PostsHandler) New(w http.ResponseWriter, r *http.Request) {
	h.showEditor(w, r, http.StatusOK, nil,
		postForm{AllowComments: true, Content: `{"version":1,"blocks":[]}`}, "", "")
}

// Edit: GET /admin/posts/{id}/edit
func (h *PostsHandler) Edit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cur, err := h.posts.Get(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}

	h.showEditor(w, r, http.StatusOK, cur, formFromPost(cur), "", postNotices[r.URL.Query().Get("notice")])
}

// Create: POST /admin/posts
func (h *PostsHandler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form, in, msg := readPostForm(r)
	if msg != "" {
		h.showEditor(w, r, http.StatusUnprocessableEntity, nil, form, msg, "")
		return
	}

	created, err := h.posts.Create(ctx, rbac.AccessFrom(ctx), in)
	if err != nil {
		if m, ok := postUserError(err); ok {
			h.showEditor(w, r, http.StatusUnprocessableEntity, nil, form, m, "")
			return
		}
		h.fail(w, r, err)
		return
	}

	http.Redirect(w, r, "/admin/posts/"+created.ID+"/edit?notice=created", http.StatusSeeOther)
}

// Update: POST /admin/posts/{id}
func (h *PostsHandler) Update(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	form, in, msg := readPostForm(r)
	if msg != "" {
		h.rerender(w, r, id, &form, msg)
		return
	}

	if _, err := h.posts.Update(ctx, rbac.AccessFrom(ctx), id, in); err != nil {
		if m, ok := postUserError(err); ok {
			h.rerender(w, r, id, &form, m)
			return
		}
		h.fail(w, r, err)
		return
	}

	http.Redirect(w, r, "/admin/posts/"+id+"/edit?notice=saved", http.StatusSeeOther)
}

// Status: POST /admin/posts/{id}/status
func (h *PostsHandler) Status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	target := posts.Status(r.PostFormValue("status"))

	var at *time.Time
	if s := strings.TrimSpace(r.PostFormValue("publish_at")); s != "" {
		t, err := time.ParseInLocation("2006-01-02T15:04", s, time.Local)
		if err != nil {
			h.rerender(w, r, id, nil, "Format tanggal tidak valid.")
			return
		}
		at = &t
	}

	if _, err := h.posts.Transition(ctx, rbac.AccessFrom(ctx), id, target, at); err != nil {
		if m, ok := postUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}

	notice := "status"
	if target == posts.StatusTrashed {
		notice = "trashed"
	}

	if r.PostFormValue("next") == "list" || target == posts.StatusTrashed {
		http.Redirect(w, r, "/admin/posts?notice="+notice, http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/admin/posts/"+id+"/edit?notice="+notice, http.StatusSeeOther)
}

// Restore: POST /admin/posts/{id}/restore
func (h *PostsHandler) Restore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	_ = r.ParseForm()

	if _, err := h.posts.Restore(ctx, rbac.AccessFrom(ctx), id); err != nil {
		if m, ok := postUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}

	if r.PostFormValue("next") == "list" {
		http.Redirect(w, r, "/admin/posts?status=trashed&notice=restored", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/admin/posts/"+id+"/edit?notice=restored", http.StatusSeeOther)
}

// Delete: POST /admin/posts/{id}/delete (hapus permanen, hanya dari sampah)
func (h *PostsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	if err := h.posts.DeletePermanently(ctx, rbac.AccessFrom(ctx), id); err != nil {
		if m, ok := postUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}

	http.Redirect(w, r, "/admin/posts?status=trashed&notice=deleted", http.StatusSeeOther)
}

// RestoreRevision: POST /admin/posts/{id}/revisions/{n}/restore
func (h *PostsHandler) RestoreRevision(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, err := h.posts.RestoreRevision(ctx, rbac.AccessFrom(ctx), id, n); err != nil {
		if m, ok := postUserError(err); ok {
			h.rerender(w, r, id, nil, m)
			return
		}
		h.fail(w, r, err)
		return
	}

	http.Redirect(w, r, "/admin/posts/"+id+"/edit?notice=revision", http.StatusSeeOther)
}

// Autosave: POST /admin/posts/{id}/autosave (JSON)
func (h *PostsHandler) Autosave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, in, msg := readPostForm(r)

	if msg != "" {
		postJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": msg})
		return
	}

	if err := h.posts.Autosave(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id"), in); err != nil {
		switch {
		case errors.Is(err, rbac.ErrForbidden):
			postJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Tidak diizinkan."})
		case errors.Is(err, posts.ErrNotFound):
			postJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Artikel tidak ditemukan."})
		default:
			if m, ok := postUserError(err); ok {
				postJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": m})
				return
			}
			h.log.ErrorContext(ctx, "autosave", slog.Any("error", err))
			postJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Gagal menyimpan otomatis."})
		}
		return
	}

	postJSON(w, http.StatusOK, map[string]any{"ok": true, "at": postDate(time.Now())})
}
