package handlers

import (
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"nusacms/internal/auth"
	"nusacms/internal/install"
	"nusacms/internal/middleware"
	"nusacms/web"
)

// InstallHandler menangani installer web pertama kali.
type InstallHandler struct {
	svc     *install.Service
	authSvc *auth.Service
	render  *web.Renderer
	cookies auth.CookieConfig
	token   string // kosong = tanpa kode pemasangan
	version string
	log     *slog.Logger
}

// NewInstallHandler membuat InstallHandler. token adalah INSTALL_TOKEN (boleh kosong).
func NewInstallHandler(svc *install.Service, authSvc *auth.Service, render *web.Renderer, cookies auth.CookieConfig, token, version string, log *slog.Logger) *InstallHandler {
	return &InstallHandler{
		svc:     svc,
		authSvc: authSvc,
		render:  render,
		cookies: cookies,
		token:   token,
		version: version,
		log:     log,
	}
}

type installPage struct {
	Title            string
	AssetVersion     string
	CSRFToken        string
	NeedToken        bool
	Error            string
	Errors           map[string]string
	SiteTitle        string
	Username         string
	Email            string
	DisplayName      string
	DiscourageSearch bool
}

// Show: GET /install
func (h *InstallHandler) Show(w http.ResponseWriter, r *http.Request) {
	if h.redirectIfInstalled(w, r) {
		return
	}
	h.renderPage(w, r, http.StatusOK, installPage{})
}

// Submit: POST /install
func (h *InstallHandler) Submit(w http.ResponseWriter, r *http.Request) {
	if h.redirectIfInstalled(w, r) {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderPage(w, r, http.StatusBadRequest, installPage{Error: "Permintaan tidak valid."})
		return
	}

	in := install.Input{
		SiteTitle:        r.PostFormValue("site_title"),
		Username:         r.PostFormValue("username"),
		Email:            r.PostFormValue("email"),
		DisplayName:      r.PostFormValue("display_name"),
		Password:         r.PostFormValue("password"),
		DiscourageSearch: r.PostFormValue("discourage_search") == "1",
	}.Normalized()

	// Password tidak pernah dikirim balik ke formulir.
	page := installPage{
		SiteTitle:        in.SiteTitle,
		Username:         in.Username,
		Email:            in.Email,
		DisplayName:      in.DisplayName,
		DiscourageSearch: in.DiscourageSearch,
	}

	errs := in.Validate(r.PostFormValue("password_confirm"))

	if h.token != "" {
		given := strings.TrimSpace(r.PostFormValue("install_token"))
		if subtle.ConstantTimeCompare([]byte(given), []byte(h.token)) != 1 {
			errs["install_token"] = "Kode pemasangan salah."
		}
	}

	if len(errs) > 0 {
		page.Errors = errs
		h.renderPage(w, r, http.StatusUnprocessableEntity, page)
		return
	}

	if err := h.svc.Install(r.Context(), in); err != nil {
		if errors.Is(err, install.ErrAlreadyInstalled) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		h.log.ErrorContext(r.Context(), "install failed", slog.Any("error", err))
		page.Error = "Pemasangan gagal. Periksa log server, lalu coba lagi."
		h.renderPage(w, r, http.StatusInternalServerError, page)
		return
	}

	// Masuk otomatis sebagai admin yang baru dibuat.
	res, err := h.authSvc.Login(r.Context(), auth.LoginInput{
		Identifier: in.Username,
		Password:   in.Password,
		UserAgent:  r.UserAgent(),
		IP:         middleware.ClientIP(r),
		RememberMe: false,
	})
	if err != nil {
		h.log.WarnContext(r.Context(), "auto login after install", slog.Any("error", err))
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	h.cookies.Set(w, res.Token, false, res.Session.ExpiresAt)
	http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
}

// redirectIfInstalled mengarahkan ke /login bila sudah terpasang. Mengembalikan
// true bila respons sudah ditulis.
func (h *InstallHandler) redirectIfInstalled(w http.ResponseWriter, r *http.Request) bool {
	ok, err := h.svc.IsInstalled(r.Context())
	if err != nil {
		h.log.ErrorContext(r.Context(), "check installed", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return true
	}
	if ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return true
	}
	return false
}

func (h *InstallHandler) renderPage(w http.ResponseWriter, r *http.Request, status int, p installPage) {
	p.Title = "Pasang NusaCMS"
	p.AssetVersion = h.version
	p.CSRFToken = middleware.CSRFTokenFromContext(r.Context())
	p.NeedToken = h.token != ""
	w.Header().Set("Cache-Control", "no-store")
	if err := h.render.Render(w, status, "install/install", p); err != nil {
		h.log.ErrorContext(r.Context(), "render install", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}