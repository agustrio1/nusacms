// Package handlers berisi HTTP handler untuk lapisan web.
package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"nusacms/internal/auth"
	"nusacms/internal/middleware"
	"nusacms/web"
)

const defaultRedirect = "/admin"

// AuthHandler menangani login dan logout.
type AuthHandler struct {
	svc     *auth.Service
	render  *web.Renderer
	cookies auth.CookieConfig
	log     *slog.Logger
}

func NewAuthHandler(svc *auth.Service, render *web.Renderer, cookies auth.CookieConfig, log *slog.Logger) *AuthHandler {
	return &AuthHandler{svc: svc, render: render, cookies: cookies, log: log}
}

type loginPage struct {
	Title      string
	CSRFToken  string
	Next       string
	Error      string
	Identifier string
	Remember   bool
}

// ShowLogin: GET /login
func (h *AuthHandler) ShowLogin(w http.ResponseWriter, r *http.Request) {
	if auth.PrincipalFrom(r.Context()) != nil {
		http.Redirect(w, r, defaultRedirect, http.StatusSeeOther)
		return
	}
	h.renderLogin(w, r, http.StatusOK, loginPage{Next: safeNext(r.URL.Query().Get("next"))})
}

// Login: POST /login
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderLogin(w, r, http.StatusBadRequest, loginPage{Error: "Permintaan tidak valid."})
		return
	}
	identifier := strings.TrimSpace(r.PostFormValue("identifier"))
	next := safeNext(r.PostFormValue("next"))
	remember := r.PostFormValue("remember") == "1"

	res, err := h.svc.Login(r.Context(), auth.LoginInput{
		Identifier: identifier,
		Password:   r.PostFormValue("password"),
		UserAgent:  r.UserAgent(),
		IP:         middleware.ClientIP(r),
		RememberMe: remember,
	})
	if err != nil {
		page := loginPage{Next: next, Identifier: identifier, Remember: remember}
		status := http.StatusUnauthorized
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			page.Error = "Email/username atau password salah."
		case errors.Is(err, auth.ErrTooManyAttempts):
			status = http.StatusTooManyRequests
			page.Error = "Terlalu banyak percobaan login. Coba lagi beberapa menit lagi."
		case errors.Is(err, auth.ErrEmailNotVerified):
			status = http.StatusForbidden
			page.Error = "Email Anda belum diverifikasi."
		default:
			status = http.StatusInternalServerError
			page.Error = "Terjadi kesalahan. Coba lagi nanti."
			h.log.ErrorContext(r.Context(), "login failed", slog.Any("error", err))
		}
		h.renderLogin(w, r, status, page)
		return
	}

	// Cabut sesi lama (jika ada) agar tidak menggantung.
	if old := auth.PrincipalFrom(r.Context()); old != nil {
		if err := h.svc.Logout(r.Context(), old.Session.ID); err != nil {
			h.log.WarnContext(r.Context(), "revoke previous session", slog.Any("error", err))
		}
	}

	h.cookies.Set(w, res.Token, remember, res.Session.ExpiresAt)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// Logout: POST /logout (dilindungi CSRF)
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if p := auth.PrincipalFrom(r.Context()); p != nil {
		if err := h.svc.Logout(r.Context(), p.Session.ID); err != nil {
			h.log.ErrorContext(r.Context(), "logout", slog.Any("error", err))
		}
	}
	h.cookies.Clear(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *AuthHandler) renderLogin(w http.ResponseWriter, r *http.Request, status int, p loginPage) {
	p.Title = "Masuk"
	p.CSRFToken = middleware.CSRFTokenFromContext(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	if err := h.render.Render(w, status, "auth/login", p); err != nil {
		h.log.ErrorContext(r.Context(), "render login", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// safeNext hanya menerima path relatif di situs ini (mencegah open redirect).
func safeNext(raw string) string {
	if raw == "" || len(raw) > 200 || raw[0] != '/' || strings.HasPrefix(raw, "//") ||
		strings.ContainsAny(raw, "\\\r\n") {
		return defaultRedirect
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" {
		return defaultRedirect
	}
	return raw
}