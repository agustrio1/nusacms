package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"nusacms/internal/auth"
	"nusacms/internal/comments"
	"nusacms/internal/middleware"
	"nusacms/internal/rbac"
)

// PublicCommentsHandler menerima komentar dari pengunjung. Tampilan hasilnya
// digantikan tema di Phase 9.
type PublicCommentsHandler struct {
	svc   *comments.Service
	guard *comments.Guard
	log   *slog.Logger
}

func NewPublicCommentsHandler(svc *comments.Service, guard *comments.Guard, log *slog.Logger) *PublicCommentsHandler {
	return &PublicCommentsHandler{svc: svc, guard: guard, log: log}
}

func pubJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

func (h *PublicCommentsHandler) fail(w http.ResponseWriter, r *http.Request, status int, msg string) {
	if wantsJSON(r) {
		pubJSON(w, status, map[string]any{"ok": false, "error": msg})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, msg, status)
}

// safeLocalPath hanya menerima path lokal, agar tidak jadi open redirect.
func safeLocalPath(p string) string {
	p = strings.TrimSpace(p)
	if i := strings.IndexByte(p, '#'); i >= 0 {
		p = p[:i]
	}
	if p == "" || len(p) > 500 || p[0] != '/' || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\ ") {
		return "/"
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return "/"
		}
	}
	return p
}

func (h *PublicCommentsHandler) succeed(w http.ResponseWriter, r *http.Request, state string) {
	if wantsJSON(r) {
		pubJSON(w, http.StatusOK, map[string]any{"ok": true, "status": state})
		return
	}
	p := safeLocalPath(r.PostFormValue("redirect"))
	sep := "?"
	if strings.Contains(p, "?") {
		sep = "&"
	}
	http.Redirect(w, r, p+sep+"comment="+state+"#comments", http.StatusSeeOther)
}

// Token: GET /comments/token?post_id=... menerbitkan token formulir.
func (h *PublicCommentsHandler) Token(w http.ResponseWriter, r *http.Request) {
	id, ok := comments.ParseID(r.URL.Query().Get("post_id"))
	if !ok {
		pubJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "post_id tidak valid"})
		return
	}
	pubJSON(w, http.StatusOK, map[string]any{"ok": true, "token": h.guard.Token(id)})
}

// Submit: POST /comments
// Field: post_id, parent_id, author_name, author_email, author_url, content,
// form_token, nusa_hp (honeypot, harus kosong), redirect (path lokal), csrf_token.
func (h *PublicCommentsHandler) Submit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		h.fail(w, r, http.StatusBadRequest, "Data formulir tidak bisa dibaca.")
		return
	}
	v := r.PostForm

	in := comments.SubmitInput{
		PostID:    v.Get("post_id"),
		ParentID:  v.Get("parent_id"),
		Name:      v.Get("author_name"),
		Email:     v.Get("author_email"),
		URL:       v.Get("author_url"),
		Content:   v.Get("content"),
		IP:        middleware.ClientIP(r).String(),
		UserAgent: r.UserAgent(),
	}
	loggedIn := false
	if pr := auth.PrincipalFrom(ctx); pr != nil && pr.User != nil {
		loggedIn = true
		in.UserID, in.Name, in.Email = pr.User.ID, pr.User.DisplayName, pr.User.Email
	}
	trusted := rbac.AccessFrom(ctx).Can(ctx, comments.PermModerate)

	verdict, err := h.guard.Check(ctx, comments.GuardInput{
		PostID: in.PostID, Token: v.Get("form_token"), Honeypot: v.Get("nusa_hp"),
		Email: in.Email, Content: in.Content, IP: in.IP,
		LoggedIn: loggedIn, Trusted: trusted,
	})
	if err != nil {
		h.fail(w, r, errStatus(err), pubMessage(err))
		return
	}
	if verdict.Drop {
		h.succeed(w, r, "pending") // bot tidak diberi tahu
		return
	}

	in.Status = verdict.Status
	c, err := h.svc.Submit(ctx, in)
	if err != nil {
		h.fail(w, r, errStatus(err), pubMessage(err))
		if errStatus(err) == http.StatusInternalServerError {
			h.log.ErrorContext(ctx, "public comment", slog.Any("error", err))
		}
		return
	}

	state := "pending" // spam juga dilaporkan sebagai menunggu
	if c.Status == comments.StatusApproved {
		state = "approved"
	}
	h.succeed(w, r, state)
}

func errStatus(err error) int {
	switch {
	case errors.Is(err, comments.ErrFlood):
		return http.StatusTooManyRequests
	case errors.Is(err, comments.ErrNotFound):
		return http.StatusNotFound
	case comments.IsClientError(err):
		return http.StatusUnprocessableEntity
	}
	return http.StatusInternalServerError
}

func pubMessage(err error) string {
	switch {
	case errors.Is(err, comments.ErrFlood):
		return err.Error()
	case errors.Is(err, comments.ErrNotFound):
		return "Artikel tidak ditemukan."
	case comments.IsClientError(err):
		return strings.TrimPrefix(err.Error(), comments.ErrInvalidInput.Error()+": ")
	}
	return "Gagal menyimpan komentar."
}