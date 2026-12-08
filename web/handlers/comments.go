package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/auth"
	"nusacms/internal/comments"
	"nusacms/internal/rbac"
)

// CommentsHandler menangani moderasi komentar di admin.
type CommentsHandler struct {
	*AdminHandler
	comments *comments.Service
}

func NewCommentsHandler(admin *AdminHandler, c *comments.Service) *CommentsHandler {
	return &CommentsHandler{AdminHandler: admin, comments: c}
}

const commentsPerPage = 20

var commentNotices = map[string]string{
	"approved": "Komentar disetujui.",
	"pending":  "Komentar dikembalikan ke antrean.",
	"spam":     "Komentar ditandai spam.",
	"trashed":  "Komentar dipindahkan ke sampah.",
	"restored": "Komentar dipulihkan.",
	"deleted":  "Komentar dihapus permanen.",
	"replied":  "Balasan dikirim.",
}

func commentStatusView(s comments.Status) (label, tone string) {
	switch s {
	case comments.StatusPending:
		return "Menunggu", "warning"
	case comments.StatusApproved:
		return "Disetujui", "success"
	case comments.StatusSpam:
		return "Spam", "danger"
	case comments.StatusTrashed:
		return "Sampah", "neutral"
	}
	return string(s), "neutral"
}

// fail menangani galat yang tidak bisa diperbaiki lewat formulir.
func (h *CommentsHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		h.forbidden(w, r)
	case errors.Is(err, comments.ErrNotFound):
		http.NotFound(w, r)
	default:
		h.log.ErrorContext(r.Context(), "comments", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func commentUserError(err error) (string, bool) {
	switch {
	case errors.Is(err, comments.ErrStale):
		return "Komentar sudah diubah moderator lain. Muat ulang halaman.", true
	case comments.IsClientError(err):
		return strings.TrimPrefix(err.Error(), comments.ErrInvalidInput.Error()+": "), true
	}
	return "", false
}

func shortText(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// ---------- daftar ----------

type commentRow struct {
	ID, Author, Email, Excerpt, PostTitle, PostID string
	StatusLabel, Tone, When, Indent              string
	Trashed                                      bool
}

type commentTab struct {
	Label, Value string
	Count        int64
	Active       bool
}

type commentsPage struct {
	Shell
	Rows       []commentRow
	Tabs       []commentTab
	Status     string
	Q          string
	Post       string
	Total      int64
	Page       int
	Prev, Next int
	Notice     string
	Error      string
}

// List: GET /admin/comments
func (h *CommentsHandler) List(w http.ResponseWriter, r *http.Request) {
	h.showList(w, r, http.StatusOK, "", commentNotices[r.URL.Query().Get("notice")])
}

func (h *CommentsHandler) showList(w http.ResponseWriter, r *http.Request, status int, errMsg, notice string) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	qs := r.URL.Query()

	st := comments.Status(qs.Get("status"))
	if st != "" && !st.Valid() {
		st = ""
	}
	page, _ := strconv.Atoi(qs.Get("page"))

	res, err := h.comments.List(ctx, acc, comments.ListParams{
		Status: st, PostID: qs.Get("post"), Search: qs.Get("q"), Page: page, PerPage: commentsPerPage,
	})
	if err != nil {
		if errors.Is(err, comments.ErrInvalidInput) {
			http.Redirect(w, r, "/admin/comments", http.StatusSeeOther)
			return
		}
		h.fail(w, r, err)
		return
	}

	p := &commentsPage{
		Shell:  h.newShell(r, "Komentar", dashboardCrumb),
		Status: string(st),
		Q:      strings.TrimSpace(qs.Get("q")),
		Post:   strings.ToLower(strings.TrimSpace(qs.Get("post"))),
		Total:  res.Total,
		Page:   res.Page,
		Notice: notice,
		Error:  errMsg,
	}
	for _, c := range res.Items {
		label, tone := commentStatusView(c.Status)
		p.Rows = append(p.Rows, commentRow{
			ID: c.ID, Author: c.AuthorName, Email: c.AuthorEmail,
			Excerpt: shortText(c.Content, 160), PostTitle: c.PostTitle, PostID: c.PostID,
			StatusLabel: label, Tone: tone, When: postDate(c.CreatedAt),
			Indent: postIndentClass(c.Depth), Trashed: c.Status == comments.StatusTrashed,
		})
	}

	var all int64
	for s, n := range res.Counts {
		if s != comments.StatusTrashed {
			all += n
		}
	}
	tabs := []struct {
		Label string
		S     comments.Status
	}{
		{"Semua", ""}, {"Menunggu", comments.StatusPending}, {"Disetujui", comments.StatusApproved},
		{"Spam", comments.StatusSpam}, {"Sampah", comments.StatusTrashed},
	}
	for _, t := range tabs {
		n := res.Counts[t.S]
		if t.S == "" {
			n = all
		}
		p.Tabs = append(p.Tabs, commentTab{Label: t.Label, Value: string(t.S), Count: n, Active: t.S == st})
	}

	pages := int((res.Total + int64(res.PerPage) - 1) / int64(res.PerPage))
	if res.Page > 1 {
		p.Prev = res.Page - 1
	}
	if res.Page < pages {
		p.Next = res.Page + 1
	}

	if isHTMX(r) && r.Header.Get("HX-Target") == "comment-list" {
		w.Header().Set("Cache-Control", "no-store")
		if err := h.render.RenderFragment(w, http.StatusOK, "admin/comments", "comment-list", p); err != nil {
			h.log.ErrorContext(ctx, "render comment-list", slog.Any("error", err))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		}
		return
	}
	h.page(w, r, status, "admin/comments", p)
}

// ---------- aksi ----------

// actionTarget memetakan nama aksi di formulir ke status tujuan.
func actionTarget(action string) (comments.Status, string, bool) {
	switch action {
	case "approve":
		return comments.StatusApproved, "approved", true
	case "unapprove":
		return comments.StatusPending, "pending", true
	case "spam":
		return comments.StatusSpam, "spam", true
	case "trash":
		return comments.StatusTrashed, "trashed", true
	}
	return "", "", false
}

// backURL hanya menerima path /admin/comments agar tidak jadi open redirect.
func backURL(r *http.Request, fallback string) string {
	n := r.PostFormValue("next")
	if n == "/admin/comments" || strings.HasPrefix(n, "/admin/comments?") {
		return n
	}
	return fallback
}

func withNotice(base, notice string) string {
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "notice=" + notice
}

// Moderate: POST /admin/comments/{id}/{action}
// action: approve, unapprove, spam, trash, restore, delete.
func (h *CommentsHandler) Moderate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	id := chi.URLParam(r, "id")
	action := chi.URLParam(r, "action")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	back := backURL(r, "/admin/comments")

	var (
		err    error
		notice string
	)
	switch action {
	case "restore":
		_, err = h.comments.Restore(ctx, acc, id)
		notice = "restored"
	case "delete":
		err = h.comments.DeletePermanently(ctx, acc, id)
		notice = "deleted"
		back = "/admin/comments?status=trashed"
	default:
		target, n, ok := actionTarget(action)
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, err = h.comments.Moderate(ctx, acc, id, target, "")
		notice = n
	}
	if err != nil {
		if msg, ok := commentUserError(err); ok {
			h.showList(w, r, http.StatusUnprocessableEntity, msg, "")
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, withNotice(back, notice), http.StatusSeeOther)
}

// Bulk: POST /admin/comments/bulk (field "ids" berulang, "action")
func (h *CommentsHandler) Bulk(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	ids := r.PostForm["ids"]
	action := r.PostFormValue("action")
	back := backURL(r, "/admin/comments")

	if len(ids) == 0 {
		h.showList(w, r, http.StatusUnprocessableEntity, "Pilih komentar dulu.", "")
		return
	}
	if len(ids) > commentsPerPage*5 {
		h.showList(w, r, http.StatusUnprocessableEntity, "Terlalu banyak komentar dipilih sekaligus.", "")
		return
	}

	ok, skipped := 0, 0
	for _, id := range ids {
		var err error
		switch action {
		case "restore":
			_, err = h.comments.Restore(ctx, acc, id)
		case "delete":
			err = h.comments.DeletePermanently(ctx, acc, id)
		default:
			target, _, valid := actionTarget(action)
			if !valid {
				http.Error(w, "Bad Request", http.StatusBadRequest)
				return
			}
			_, err = h.comments.Moderate(ctx, acc, id, target, "")
		}
		switch {
		case err == nil:
			ok++
		case errors.Is(err, rbac.ErrForbidden):
			h.forbidden(w, r)
			return
		case comments.IsClientError(err), errors.Is(err, comments.ErrNotFound):
			skipped++
		default:
			h.log.ErrorContext(ctx, "comments bulk", slog.Any("error", err))
			skipped++
		}
	}

	msg := strconv.Itoa(ok) + " komentar diproses."
	if skipped > 0 {
		msg = strconv.Itoa(ok) + " berhasil, " + strconv.Itoa(skipped) + " dilewati."
	}
	if skipped > 0 && ok == 0 {
		h.showList(w, r, http.StatusUnprocessableEntity, msg, "")
		return
	}
	h.render2(w, r, back, msg)
}

// render2 menampilkan daftar dengan pesan sukses bebas (tanpa redirect).
func (h *CommentsHandler) render2(w http.ResponseWriter, r *http.Request, back, msg string) {
	_ = back
	h.showList(w, r, http.StatusOK, "", msg)
}

// ---------- detail dan balasan ----------

type commentLogRow struct {
	From, To, Who, Reason, When string
}

type commentViewPage struct {
	Shell
	ID, Author, Email, Site, IP, UserAgent string
	Content, PostTitle, PostID, When       string
	StatusLabel, Tone                      string
	Status                                 string
	ParentID                               string
	Log                                    []commentLogRow
	CanReply                               bool
	ReplyName, ReplyEmail, ReplyText       string
	Notice, Error                          string
}

func (h *CommentsHandler) showView(w http.ResponseWriter, r *http.Request, status int, c *comments.Comment, replyText, errMsg, notice string) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)

	logs, err := h.comments.History(ctx, acc, c.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	label, tone := commentStatusView(c.Status)
	p := &commentViewPage{
		Shell:  h.newShell(r, "Komentar", dashboardCrumb, Crumb{Label: "Komentar", URL: "/admin/comments"}),
		ID:     c.ID, Author: c.AuthorName, Email: c.AuthorEmail, Site: c.AuthorURL,
		IP: c.AuthorIP, UserAgent: c.AuthorUserAgent, Content: c.Content,
		PostTitle: c.PostTitle, PostID: c.PostID, When: postDate(c.CreatedAt),
		StatusLabel: label, Tone: tone, Status: string(c.Status), ParentID: c.ParentID,
		CanReply:  c.Status == comments.StatusApproved && c.Depth+1 <= h.comments.MaxDepth(),
		ReplyText: replyText, Notice: notice, Error: errMsg,
	}
	if pr := auth.PrincipalFrom(ctx); pr != nil && pr.User != nil {
		p.ReplyName, p.ReplyEmail = pr.User.DisplayName, pr.User.Email
	}
	for _, e := range logs {
		who := "Sistem"
		if e.ModeratorID != "" {
			who = "Moderator"
		}
		from := "—"
		if e.From != "" {
			from, _ = commentStatusView(e.From)
		}
		to, _ := commentStatusView(e.To)
		p.Log = append(p.Log, commentLogRow{From: from, To: to, Who: who, Reason: e.Reason, When: postDate(e.CreatedAt)})
	}
	h.page(w, r, status, "admin/comment-view", p)
}

// View: GET /admin/comments/{id}
func (h *CommentsHandler) View(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := h.comments.Get(ctx, rbac.AccessFrom(ctx), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.showView(w, r, http.StatusOK, c, "", "", commentNotices[r.URL.Query().Get("notice")])
}

// Reply: POST /admin/comments/{id}/reply
func (h *CommentsHandler) Reply(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	id := chi.URLParam(r, "id")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	name, email := "", ""
	if pr := auth.PrincipalFrom(ctx); pr != nil && pr.User != nil {
		name, email = pr.User.DisplayName, pr.User.Email
	}
	text := r.PostFormValue("content")

	if _, err := h.comments.Reply(ctx, acc, id, name, email, text); err != nil {
		if msg, ok := commentUserError(err); ok {
			cur, gerr := h.comments.Get(ctx, acc, id)
			if gerr != nil {
				h.fail(w, r, gerr)
				return
			}
			h.showView(w, r, http.StatusUnprocessableEntity, cur, text, msg, "")
			return
		}
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/comments/"+id+"?notice=replied", http.StatusSeeOther)
}