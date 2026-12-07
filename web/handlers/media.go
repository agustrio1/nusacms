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

	"nusacms/internal/media"
	"nusacms/internal/rbac"
)

// MediaHandler menangani pustaka media: daftar, upload, metadata, folder.
type MediaHandler struct {
	*AdminHandler
	media *media.Service
}

func NewMediaHandler(admin *AdminHandler, m *media.Service) *MediaHandler {
	return &MediaHandler{AdminHandler: admin, media: m}
}

const (
	mediaPerPage       = 24
	mediaMaxFilesPerRq = 10
)

var mediaNotices = map[string]string{
	"uploaded":       "File berhasil diunggah.",
	"saved":          "Perubahan tersimpan.",
	"deleted":        "Media dihapus.",
	"folder_created": "Folder dibuat.",
	"folder_deleted": "Folder dihapus. Isinya dipindahkan ke tingkat atas.",
}

// mediaUserError: galat input pengguna menjadi pesan yang aman ditampilkan.
func mediaUserError(err error) (string, bool) {
	if media.IsClientError(err) {
		return strings.TrimPrefix(err.Error(), media.ErrInvalidInput.Error()+": "), true
	}
	return "", false
}

// fail menangani galat yang tidak bisa diperbaiki lewat formulir.
func (h *MediaHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		h.forbidden(w, r)
	case errors.Is(err, media.ErrNotFound):
		http.NotFound(w, r)
	default:
		h.log.ErrorContext(r.Context(), "media", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func mediaJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func mediaSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func mediaDims(w, h int) string {
	if w > 0 && h > 0 {
		return fmt.Sprintf("%d × %d", w, h)
	}
	return ""
}

func mediaIndent(depth int) string {
	switch {
	case depth <= 0:
		return ""
	case depth == 1:
		return "ml-4"
	}
	return "ml-8"
}

type folderNode struct {
	media.Folder
	Depth int
}

// flattenFolders mengurutkan folder sebagai pohon (induk lalu anak-anaknya).
func flattenFolders(all []media.Folder) []folderNode {
	known := make(map[string]struct{}, len(all))
	for _, f := range all {
		known[f.ID] = struct{}{}
	}
	children := make(map[string][]media.Folder)
	var roots []media.Folder
	for _, f := range all {
		if _, ok := known[f.ParentID]; f.ParentID == "" || !ok {
			roots = append(roots, f)
		} else {
			children[f.ParentID] = append(children[f.ParentID], f)
		}
	}
	out := make([]folderNode, 0, len(all))
	seen := make(map[string]struct{}, len(all))
	var walk func(f media.Folder, depth int)
	walk = func(f media.Folder, depth int) {
		if _, dup := seen[f.ID]; dup || depth >= 10 {
			return
		}
		seen[f.ID] = struct{}{}
		out = append(out, folderNode{Folder: f, Depth: depth})
		for _, c := range children[f.ID] {
			walk(c, depth+1)
		}
	}
	for _, f := range roots {
		walk(f, 0)
	}
	return out
}

func folderOptions(nodes []folderNode, maxDepth int) []mediaFolderOpt {
	var out []mediaFolderOpt
	for _, n := range nodes {
		if maxDepth > 0 && n.Depth+1 >= maxDepth {
			continue
		}
		out = append(out, mediaFolderOpt{ID: n.ID, Label: strings.Repeat("— ", n.Depth) + n.Name})
	}
	return out
}

// ---------- daftar ----------

type mediaCard struct {
	ID, Title, URL, Alt, Dims, Size string
	Width, Height                   int
}

type mediaFolderRow struct {
	ID, Name, Indent string
	Count            int64
	Active           bool
}

type mediaFolderOpt struct{ ID, Label string }

type mediaPage struct {
	Shell
	Items         []mediaCard
	Folders       []mediaFolderRow
	ParentOptions []mediaFolderOpt
	Q             string
	Folder        string // "", "none", atau UUID
	UploadFolder  string // UUID atau kosong
	Total         int64
	Page          int
	Prev, Next    int
	Notice        string
	Error         string
	CanUpload     bool
	CanManage     bool
	MaxMB         int
	MaxBytes      int64
}

// List: GET /admin/media
func (h *MediaHandler) List(w http.ResponseWriter, r *http.Request) {
	h.showList(w, r, http.StatusOK, "", mediaNotices[r.URL.Query().Get("notice")])
}

func (h *MediaHandler) showList(w http.ResponseWriter, r *http.Request, status int, errMsg, notice string) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	qs := r.URL.Query()

	page, _ := strconv.Atoi(qs.Get("page"))
	folder := strings.ToLower(strings.TrimSpace(qs.Get("folder")))

	res, err := h.media.List(ctx, acc, media.ListParams{
		Search: qs.Get("q"), FolderID: folder, Page: page, PerPage: mediaPerPage,
	})
	if err != nil {
		if errors.Is(err, media.ErrInvalidInput) {
			http.Redirect(w, r, "/admin/media", http.StatusSeeOther)
			return
		}
		h.fail(w, r, err)
		return
	}
	folders, err := h.media.ListFolders(ctx, acc)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	nodes := flattenFolders(folders)

	p := &mediaPage{
		Shell:         h.newShell(r, "Pustaka Media", dashboardCrumb),
		ParentOptions: folderOptions(nodes, media.MaxFolderDepth),
		Q:             strings.TrimSpace(qs.Get("q")),
		Folder:        folder,
		Total:         res.Total,
		Page:          res.Page,
		Notice:        notice,
		Error:         errMsg,
		CanUpload:     acc.Can(ctx, media.PermUpload),
		CanManage:     acc.Can(ctx, media.PermManage),
		MaxMB:         media.MaxUploadBytes >> 20,
		MaxBytes:      media.MaxUploadBytes,
	}
	if folder != "" && folder != "none" {
		p.UploadFolder = folder
	}
	for _, n := range nodes {
		p.Folders = append(p.Folders, mediaFolderRow{
			ID: n.ID, Name: n.Name, Indent: mediaIndent(n.Depth),
			Count: n.MediaCount, Active: n.ID == folder,
		})
	}
	for _, m := range res.Items {
		p.Items = append(p.Items, mediaCard{
			ID: m.ID, Title: m.Title, URL: m.URL, Alt: m.Alt,
			Dims: mediaDims(m.Width, m.Height), Size: mediaSize(m.Size),
			Width: m.Width, Height: m.Height,
		})
	}

	pages := int((res.Total + int64(res.PerPage) - 1) / int64(res.PerPage))
	if res.Page > 1 {
		p.Prev = res.Page - 1
	}
	if res.Page < pages {
		p.Next = res.Page + 1
	}

	if isHTMX(r) && r.Header.Get("HX-Target") == "media-grid" {
		w.Header().Set("Cache-Control", "no-store")
		if err := h.render.RenderFragment(w, http.StatusOK, "admin/media", "media-grid", p); err != nil {
			h.log.ErrorContext(ctx, "render media-grid", slog.Any("error", err))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		}
		return
	}
	h.page(w, r, status, "admin/media", p)
}

// ---------- pemilih gambar (JSON) ----------

type pickerItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Alt    string `json:"alt"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type pickerResult struct {
	OK    bool         `json:"ok"`
	Error string       `json:"error,omitempty"`
	Items []pickerItem `json:"items"`
	Page  int          `json:"page"`
	Total int64        `json:"total"`
	More  bool         `json:"more"`
}

// Picker: GET /admin/media/picker?q=&page= (JSON, dipakai media-picker.js).
func (h *MediaHandler) Picker(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	qs := r.URL.Query()
	page, _ := strconv.Atoi(qs.Get("page"))

	res, err := h.media.List(ctx, rbac.AccessFrom(ctx), media.ListParams{
		Search: qs.Get("q"), Page: page, PerPage: mediaPerPage,
	})
	if err != nil {
		switch {
		case errors.Is(err, rbac.ErrForbidden):
			mediaJSON(w, http.StatusForbidden, pickerResult{Error: "Anda tidak berhak melihat pustaka media."})
		case errors.Is(err, media.ErrInvalidInput):
			mediaJSON(w, http.StatusBadRequest, pickerResult{Error: "Kata kunci tidak valid."})
		default:
			h.log.ErrorContext(ctx, "media picker", slog.Any("error", err))
			mediaJSON(w, http.StatusInternalServerError, pickerResult{Error: "Gagal memuat pustaka."})
		}
		return
	}

	out := pickerResult{
		OK:    true,
		Items: make([]pickerItem, 0, len(res.Items)),
		Page:  res.Page,
		Total: res.Total,
		More:  int64(res.Page*res.PerPage) < res.Total,
	}
	for _, m := range res.Items {
		out.Items = append(out.Items, pickerItem{
			ID: m.ID, Title: m.Title, Alt: m.Alt, URL: m.URL, Width: m.Width, Height: m.Height,
		})
	}
	mediaJSON(w, http.StatusOK, out)
}

// ---------- upload ----------

type uploadItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type uploadErr struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

type uploadResult struct {
	OK     bool         `json:"ok"`
	Error  string       `json:"error,omitempty"`
	Items  []uploadItem `json:"items,omitempty"`
	Errors []uploadErr  `json:"errors,omitempty"`
}

func (h *MediaHandler) uploadFail(w http.ResponseWriter, r *http.Request, wantJSON bool, status int, msg string) {
	if wantJSON {
		mediaJSON(w, status, uploadResult{Error: msg})
		return
	}
	h.showList(w, r, status, msg, "")
}

// Upload: POST /admin/media/upload (multipart, field "file", opsional "folder_id").
// Dengan header Accept: application/json membalas JSON (dipakai media.js),
// selain itu mengarahkan ulang ke pustaka.
func (h *MediaHandler) Upload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	wantJSON := strings.Contains(r.Header.Get("Accept"), "application/json")

	// Batas baca dan tulis server default pendek; upload dari HP bisa lambat.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(2 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(2 * time.Minute))

	if err := r.ParseMultipartForm(2 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			h.uploadFail(w, r, wantJSON, http.StatusRequestEntityTooLarge,
				fmt.Sprintf("Ukuran unggahan terlalu besar (maksimal %d MB per file).", media.MaxUploadBytes>>20))
			return
		}
		h.uploadFail(w, r, wantJSON, http.StatusBadRequest, "Data unggahan tidak bisa dibaca.")
		return
	}
	defer r.MultipartForm.RemoveAll() //nolint:errcheck

	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		h.uploadFail(w, r, wantJSON, http.StatusBadRequest, "Pilih file yang akan diunggah.")
		return
	}
	if len(files) > mediaMaxFilesPerRq {
		h.uploadFail(w, r, wantJSON, http.StatusBadRequest,
			fmt.Sprintf("Maksimal %d file per unggahan.", mediaMaxFilesPerRq))
		return
	}
	folder := ""
	if v := r.MultipartForm.Value["folder_id"]; len(v) > 0 {
		folder = v[0]
	}

	var res uploadResult
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			res.Errors = append(res.Errors, uploadErr{Name: fh.Filename, Error: "File tidak bisa dibaca."})
			continue
		}
		m, err := h.media.Upload(ctx, acc, fh.Filename, f, folder)
		_ = f.Close()
		switch {
		case err == nil:
			res.Items = append(res.Items, uploadItem{ID: m.ID, Title: m.Title, URL: m.URL})
		case errors.Is(err, rbac.ErrForbidden):
			if wantJSON {
				mediaJSON(w, http.StatusForbidden, uploadResult{Error: "Anda tidak berhak mengunggah media."})
			} else {
				h.forbidden(w, r)
			}
			return
		default:
			if msg, ok := mediaUserError(err); ok {
				res.Errors = append(res.Errors, uploadErr{Name: fh.Filename, Error: msg})
			} else {
				h.log.ErrorContext(ctx, "media upload", slog.Any("error", err))
				res.Errors = append(res.Errors, uploadErr{Name: fh.Filename, Error: "Gagal menyimpan file."})
			}
		}
	}
	res.OK = len(res.Items) > 0 && len(res.Errors) == 0

	if wantJSON {
		status := http.StatusOK
		if len(res.Items) == 0 {
			status = http.StatusUnprocessableEntity
		}
		mediaJSON(w, status, res)
		return
	}
	if res.OK {
		http.Redirect(w, r, "/admin/media?notice=uploaded", http.StatusSeeOther)
		return
	}
	msgs := make([]string, 0, len(res.Errors))
	for _, e := range res.Errors {
		msgs = append(msgs, e.Name+": "+e.Error)
	}
	h.showList(w, r, http.StatusUnprocessableEntity, strings.Join(msgs, " "), "")
}

// ---------- ubah dan hapus ----------

type mediaEditPage struct {
	Shell
	ID, URL, FileName, MIME, Dims, Size, Uploaded string
	Form                                          media.MetaInput
	Folders                                       []mediaFolderOpt
	CanModify                                     bool
	Error, Notice                                 string
}

func canModifyMedia(r *http.Request, m *media.Media) bool {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	if acc.Can(ctx, media.PermManage) {
		return true
	}
	return m.UploadedBy != "" && m.UploadedBy == acc.UserID() && acc.Can(ctx, media.PermUpload)
}

func (h *MediaHandler) showEdit(w http.ResponseWriter, r *http.Request, status int, m *media.Media, form media.MetaInput, errMsg, notice string) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)

	folders, err := h.media.ListFolders(ctx, acc)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := &mediaEditPage{
		Shell:     h.newShell(r, "Ubah media", dashboardCrumb, Crumb{Label: "Pustaka Media", URL: "/admin/media"}),
		ID:        m.ID,
		URL:       m.URL,
		FileName:  m.OriginalFilename,
		MIME:      m.MIME,
		Dims:      mediaDims(m.Width, m.Height),
		Size:      mediaSize(m.Size),
		Uploaded:  postDate(m.CreatedAt),
		Form:      form,
		Folders:   folderOptions(flattenFolders(folders), 0),
		CanModify: canModifyMedia(r, m),
		Error:     errMsg,
		Notice:    notice,
	}
	h.page(w, r, status, "admin/media-edit", p)
}

func metaFromMedia(m *media.Media) media.MetaInput {
	return media.MetaInput{
		Title: m.Title, Alt: m.Alt, Caption: m.Caption,
		Description: m.Description, FolderID: m.FolderID,
	}
}

// Edit: GET /admin/media/{id}/edit
func (h *MediaHandler) Edit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m, err := h.media.Get(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.showEdit(w, r, http.StatusOK, m, metaFromMedia(m), "", mediaNotices[r.URL.Query().Get("notice")])
}

// Update: POST /admin/media/{id}
func (h *MediaHandler) Update(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	id := chi.URLParam(r, "id")

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	v := r.PostForm
	in := media.MetaInput{
		Title: v.Get("title"), Alt: v.Get("alt_text"), Caption: v.Get("caption"),
		Description: v.Get("description"), FolderID: v.Get("folder_id"),
	}

	m, err := h.media.Update(ctx, acc, id, in)
	if err != nil {
		if msg, ok := mediaUserError(err); ok {
			cur, gerr := h.media.Get(ctx, acc, id)
			if gerr != nil {
				h.fail(w, r, gerr)
				return
			}
			h.showEdit(w, r, http.StatusUnprocessableEntity, cur, in, msg, "")
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/media/"+m.ID+"/edit?notice=saved", http.StatusSeeOther)
}

// Delete: POST /admin/media/{id}/delete
func (h *MediaHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := h.media.Delete(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/media?notice=deleted", http.StatusSeeOther)
}

// ---------- folder ----------

// FolderCreate: POST /admin/media/folders
func (h *MediaHandler) FolderCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	_, err := h.media.CreateFolder(ctx, rbac.AccessFrom(ctx), r.PostForm.Get("parent_id"), r.PostForm.Get("name"))
	if err != nil {
		if msg, ok := mediaUserError(err); ok {
			if errors.Is(err, media.ErrConflict) {
				msg = "Nama folder sudah dipakai di tempat ini."
			}
			h.showList(w, r, http.StatusUnprocessableEntity, msg, "")
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/media?notice=folder_created", http.StatusSeeOther)
}

// FolderDelete: POST /admin/media/folders/{id}/delete
func (h *MediaHandler) FolderDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := h.media.DeleteFolder(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/media?notice=folder_deleted", http.StatusSeeOther)
}