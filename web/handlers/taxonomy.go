package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/rbac"
	"nusacms/internal/taxonomy"
)

// TaxonomyHandler menangani halaman kategori dan tag.
type TaxonomyHandler struct {
	*AdminHandler
	svc *taxonomy.Service
}

func NewTaxonomyHandler(admin *AdminHandler, svc *taxonomy.Service) *TaxonomyHandler {
	return &TaxonomyHandler{AdminHandler: admin, svc: svc}
}

var noticeText = map[string]string{
	"created": "Berhasil dibuat.",
	"updated": "Perubahan tersimpan.",
	"deleted": "Berhasil dihapus.",
}

// userError: galat yang bisa diperbaiki pengguna dijadikan pesan formulir.
func userError(err error) (string, bool) {
	switch {
	case errors.Is(err, taxonomy.ErrConflict):
		return "Slug atau nama sudah dipakai.", true
	case errors.Is(err, taxonomy.ErrCycle):
		return "Induk tidak boleh berupa kategori itu sendiri atau turunannya.", true
	case errors.Is(err, taxonomy.ErrInvalidInput):
		return strings.TrimPrefix(err.Error(), taxonomy.ErrInvalidInput.Error()+": "), true
	}
	return "", false
}

// abort menangani galat yang tidak bisa diperbaiki lewat formulir.
func (h *TaxonomyHandler) abort(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		h.forbidden(w, r)
	case errors.Is(err, taxonomy.ErrNotFound):
		http.NotFound(w, r)
	default:
		h.log.ErrorContext(r.Context(), "taxonomy", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// ---------- kategori ----------

type catForm struct {
	Name, Slug, ParentID, Description string
	SEOTitle, SEODesc, Canonical      string
	SortOrder                         string
}

type catRowView struct {
	taxonomy.Category
	Indent int // piksel
}

type termOption struct{ ID, Label string }

type categoriesPage struct {
	Shell
	Rows    []catRowView
	Parents []termOption
	Form    catForm
	EditID  string
	Error   string
	Notice  string
}

func (h *TaxonomyHandler) showCategories(w http.ResponseWriter, r *http.Request, status int, form catForm, editID, errMsg, notice string) {
	ctx := r.Context()
	cats, err := h.svc.ListCategories(ctx, rbac.AccessFrom(ctx))
	if err != nil {
		h.abort(w, r, err)
		return
	}
	p := &categoriesPage{
		Shell: h.newShell(r, "Kategori"),
		Form:  form, EditID: editID, Error: errMsg, Notice: notice,
	}
	for _, row := range taxonomy.Flatten(cats) {
		p.Rows = append(p.Rows, catRowView{Category: row.Category, Indent: row.Depth * 20})
		if row.ID != editID {
			p.Parents = append(p.Parents, termOption{
				ID: row.ID, Label: strings.Repeat("— ", row.Depth) + row.Name,
			})
		}
	}
	h.page(w, r, status, "admin/categories", p)
}

// Categories: GET /admin/categories
func (h *TaxonomyHandler) Categories(w http.ResponseWriter, r *http.Request) {
	h.showCategories(w, r, http.StatusOK, catForm{}, "", "", noticeText[r.URL.Query().Get("notice")])
}

// CategoryEdit: GET /admin/categories/{id}/edit
func (h *TaxonomyHandler) CategoryEdit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	c, err := h.svc.GetCategory(ctx, rbac.AccessFrom(ctx), id)
	if err != nil {
		h.abort(w, r, err)
		return
	}
	form := catForm{
		Name: c.Name, Slug: c.Slug, ParentID: c.ParentID, Description: c.Description,
		SEOTitle: c.SEO.Title, SEODesc: c.SEO.Description, Canonical: c.SEO.CanonicalURL,
		SortOrder: strconv.Itoa(c.SortOrder),
	}
	h.showCategories(w, r, http.StatusOK, form, c.ID, "", "")
}

func readCatForm(r *http.Request) (catForm, taxonomy.CategoryInput, string) {
	_ = r.ParseForm()
	f := catForm{
		Name: r.PostFormValue("name"), Slug: r.PostFormValue("slug"),
		ParentID: r.PostFormValue("parent_id"), Description: r.PostFormValue("description"),
		SEOTitle: r.PostFormValue("seo_title"), SEODesc: r.PostFormValue("seo_description"),
		Canonical: r.PostFormValue("canonical_url"), SortOrder: r.PostFormValue("sort_order"),
	}
	order := 0
	if s := strings.TrimSpace(f.SortOrder); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return f, taxonomy.CategoryInput{}, "Urutan harus berupa angka."
		}
		order = n
	}
	return f, taxonomy.CategoryInput{
		Name: f.Name, Slug: f.Slug, ParentID: f.ParentID, Description: f.Description,
		SEO:       taxonomy.SEO{Title: f.SEOTitle, Description: f.SEODesc, CanonicalURL: f.Canonical},
		SortOrder: order,
	}, ""
}

// CategoryCreate: POST /admin/categories
func (h *TaxonomyHandler) CategoryCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form, in, msg := readCatForm(r)
	if msg != "" {
		h.showCategories(w, r, http.StatusUnprocessableEntity, form, "", msg, "")
		return
	}
	if _, err := h.svc.CreateCategory(ctx, rbac.AccessFrom(ctx), in); err != nil {
		if m, ok := userError(err); ok {
			h.showCategories(w, r, http.StatusUnprocessableEntity, form, "", m, "")
			return
		}
		h.abort(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/categories?notice=created", http.StatusSeeOther)
}

// CategoryUpdate: POST /admin/categories/{id}
func (h *TaxonomyHandler) CategoryUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	form, in, msg := readCatForm(r)
	if msg != "" {
		h.showCategories(w, r, http.StatusUnprocessableEntity, form, id, msg, "")
		return
	}
	if _, err := h.svc.UpdateCategory(ctx, rbac.AccessFrom(ctx), id, in); err != nil {
		if m, ok := userError(err); ok {
			h.showCategories(w, r, http.StatusUnprocessableEntity, form, id, m, "")
			return
		}
		h.abort(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/categories?notice=updated", http.StatusSeeOther)
}

// CategoryDelete: POST /admin/categories/{id}/delete
func (h *TaxonomyHandler) CategoryDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := h.svc.DeleteCategory(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id")); err != nil {
		h.abort(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/categories?notice=deleted", http.StatusSeeOther)
}

// ---------- tag ----------

const tagsPerPage = 20

type tagForm struct {
	Name, Slug, Description       string
	SEOTitle, SEODesc, Canonical  string
}

type tagsPage struct {
	Shell
	List       *taxonomy.TagPage
	Q          string
	Prev, Next int // 0 = tidak ada
	Form       tagForm
	EditID     string
	Error      string
	Notice     string
}

func (h *TaxonomyHandler) showTags(w http.ResponseWriter, r *http.Request, status int, form tagForm, editID, errMsg, notice string) {
	ctx := r.Context()
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))

	list, err := h.svc.ListTags(ctx, rbac.AccessFrom(ctx), q, page, tagsPerPage)
	if err != nil {
		h.abort(w, r, err)
		return
	}
	p := &tagsPage{
		Shell: h.newShell(r, "Tag"), List: list, Q: q,
		Form: form, EditID: editID, Error: errMsg, Notice: notice,
	}
	pages := int((list.Total + int64(list.PerPage) - 1) / int64(list.PerPage))
	if list.Page > 1 {
		p.Prev = list.Page - 1
	}
	if list.Page < pages {
		p.Next = list.Page + 1
	}

	// Pencarian HTMX hanya mengganti daftar.
	if isHTMX(r) && r.Header.Get("HX-Target") == "tag-list" {
		w.Header().Set("Cache-Control", "no-store")
		if err := h.render.RenderFragment(w, http.StatusOK, "admin/tags", "tag-list", p); err != nil {
			h.log.ErrorContext(ctx, "render tag-list", slog.Any("error", err))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		}
		return
	}
	h.page(w, r, status, "admin/tags", p)
}

// Tags: GET /admin/tags
func (h *TaxonomyHandler) Tags(w http.ResponseWriter, r *http.Request) {
	h.showTags(w, r, http.StatusOK, tagForm{}, "", "", noticeText[r.URL.Query().Get("notice")])
}

// TagEdit: GET /admin/tags/{id}/edit
func (h *TaxonomyHandler) TagEdit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := h.svc.GetTag(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id"))
	if err != nil {
		h.abort(w, r, err)
		return
	}
	form := tagForm{
		Name: t.Name, Slug: t.Slug, Description: t.Description,
		SEOTitle: t.SEO.Title, SEODesc: t.SEO.Description, Canonical: t.SEO.CanonicalURL,
	}
	h.showTags(w, r, http.StatusOK, form, t.ID, "", "")
}

func readTagForm(r *http.Request) (tagForm, taxonomy.TagInput) {
	_ = r.ParseForm()
	f := tagForm{
		Name: r.PostFormValue("name"), Slug: r.PostFormValue("slug"),
		Description: r.PostFormValue("description"),
		SEOTitle:    r.PostFormValue("seo_title"), SEODesc: r.PostFormValue("seo_description"),
		Canonical: r.PostFormValue("canonical_url"),
	}
	return f, taxonomy.TagInput{
		Name: f.Name, Slug: f.Slug, Description: f.Description,
		SEO: taxonomy.SEO{Title: f.SEOTitle, Description: f.SEODesc, CanonicalURL: f.Canonical},
	}
}

// TagCreate: POST /admin/tags
func (h *TaxonomyHandler) TagCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form, in := readTagForm(r)
	if _, err := h.svc.CreateTag(ctx, rbac.AccessFrom(ctx), in); err != nil {
		if m, ok := userError(err); ok {
			h.showTags(w, r, http.StatusUnprocessableEntity, form, "", m, "")
			return
		}
		h.abort(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/tags?notice=created", http.StatusSeeOther)
}

// TagUpdate: POST /admin/tags/{id}
func (h *TaxonomyHandler) TagUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	form, in := readTagForm(r)
	if _, err := h.svc.UpdateTag(ctx, rbac.AccessFrom(ctx), id, in); err != nil {
		if m, ok := userError(err); ok {
			h.showTags(w, r, http.StatusUnprocessableEntity, form, id, m, "")
			return
		}
		h.abort(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/tags?notice=updated", http.StatusSeeOther)
}

// TagDelete: POST /admin/tags/{id}/delete
func (h *TaxonomyHandler) TagDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := h.svc.DeleteTag(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id")); err != nil {
		h.abort(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/tags?notice=deleted", http.StatusSeeOther)
}