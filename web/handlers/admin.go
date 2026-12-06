package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/auth"
	"nusacms/internal/middleware"
	"nusacms/internal/notifications"
	"nusacms/internal/rbac"
	"nusacms/web"
)

// AdminHandler menangani halaman admin (shell, role, placeholder).
type AdminHandler struct {
	render       *web.Renderer
	rbac         *rbac.Service
	notif        *notifications.Service
	log          *slog.Logger
	version      string
	assetVersion string
}

// NewAdminHandler membuat AdminHandler. version dipakai juga sebagai
// parameter cache-busting aset (?v=).
func NewAdminHandler(render *web.Renderer, rbacSvc *rbac.Service, notif *notifications.Service, version string, log *slog.Logger) *AdminHandler {
	return &AdminHandler{
		render:       render,
		rbac:         rbacSvc,
		notif:        notif,
		log:          log,
		version:      version,
		assetVersion: version,
	}
}

// Crumb adalah satu tautan breadcrumb.
type Crumb struct {
	Label string
	URL   string
}

// NotifItem adalah satu notifikasi yang siap ditampilkan.
type NotifItem struct {
	Title string
	Body  string
	URL   string
	When  string
	Read  bool
}

// NotifView adalah ringkasan notifikasi di header.
type NotifView struct {
	Unread int
	Items  []NotifItem
}

// Shell berisi data yang dibutuhkan layout admin di setiap halaman.
// Tanam (embed) struct ini di data halaman.
type Shell struct {
	Title        string
	Crumbs       []Crumb
	CSRFToken    string
	Version      string
	AssetVersion string
	UserName     string
	Initial      string
	Path         string
	Nav          []NavGroupView
	QuickCreate  []QuickLink
	Notif        NotifView
}

func (h *AdminHandler) newShell(r *http.Request, title string, crumbs ...Crumb) Shell {
	ctx := r.Context()
	s := Shell{
		Title:        title,
		Crumbs:       crumbs,
		CSRFToken:    middleware.CSRFTokenFromContext(ctx),
		Version:      h.version,
		AssetVersion: h.assetVersion,
		Path:         r.URL.Path,
	}

	if p := auth.PrincipalFrom(ctx); p != nil {
		s.UserName = p.User.DisplayName
		s.Initial = initial(p.User.DisplayName)
		// ID bisa bertipe string atau uuid; Sprint menghasilkan string untuk keduanya.
		s.Notif = h.loadNotifications(ctx, fmt.Sprint(p.User.ID))
	}

	acc := rbac.AccessFrom(ctx)
	s.Nav = buildNav(ctx, acc, r.URL.Path)
	s.QuickCreate = buildQuickCreate(ctx, acc)
	return s
}

// loadNotifications tidak pernah menggagalkan halaman: bila query error,
// header cukup tampil tanpa notifikasi.
func (h *AdminHandler) loadNotifications(ctx context.Context, userID string) NotifView {
	sum, err := h.notif.Summary(ctx, userID)
	if err != nil {
		h.log.WarnContext(ctx, "load notifications", slog.Any("error", err))
		return NotifView{}
	}
	v := NotifView{Unread: sum.Unread}
	now := time.Now()
	for _, it := range sum.Latest {
		v.Items = append(v.Items, NotifItem{
			Title: it.Title,
			Body:  it.Body,
			URL:   it.URL,
			When:  timeAgo(now, it.CreatedAt),
			Read:  it.Read,
		})
	}
	return v
}

// page merender halaman admin. Halaman admin tidak boleh di-cache.
func (h *AdminHandler) page(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.render.Render(w, status, name, data); err != nil {
		h.log.ErrorContext(r.Context(), "render page", slog.String("template", name), slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

type noticePage struct {
	Shell
	Heading string
	Message string
}

var dashboardCrumb = Crumb{Label: "Dashboard", URL: "/admin/dashboard"}

func (h *AdminHandler) forbidden(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "true" {
		http.Error(w, "Anda tidak memiliki izin untuk melakukan tindakan ini.", http.StatusForbidden)
		return
	}
	h.page(w, r, http.StatusForbidden, "admin/notice", noticePage{
		Shell:   h.newShell(r, "Akses ditolak", dashboardCrumb),
		Heading: "Akses ditolak",
		Message: "Anda tidak memiliki izin untuk membuka halaman ini.",
	})
}

// RequireAny menolak request kecuali pengguna punya salah satu permission.
// Gangguan database dibalas 500, bukan diloloskan. Daftar kosong = bebas.
func (h *AdminHandler) RequireAny(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(perms) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			err := rbac.AccessFrom(r.Context()).RequireAny(r.Context(), perms...)
			switch {
			case err == nil:
				next.ServeHTTP(w, r)
			case errors.Is(err, rbac.ErrForbidden):
				h.forbidden(w, r)
			default:
				h.log.ErrorContext(r.Context(), "authorization check failed", slog.Any("error", err))
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		})
	}
}

// Placeholder menampilkan halaman "segera hadir" untuk menu yang belum dibuat.
func (h *AdminHandler) Placeholder(item NavItem) http.HandlerFunc {
	msg := "Halaman ini belum dijadwalkan."
	if item.Phase != "" {
		msg = fmt.Sprintf("Halaman ini dijadwalkan pada Phase %s.", item.Phase)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		h.page(w, r, http.StatusOK, "admin/notice", noticePage{
			Shell:   h.newShell(r, item.Label, dashboardCrumb),
			Heading: "Segera hadir",
			Message: msg,
		})
	}
}

// MountPlaceholders memasang rute untuk semua menu yang belum Ready, tetap
// dilindungi permission, serta rute pencarian global.
func (h *AdminHandler) MountPlaceholders(r chi.Router) {
	for _, g := range adminNav {
		for _, item := range g.Items {
			if item.Ready {
				continue
			}
			r.With(h.RequireAny(item.Perms...)).Get(item.Path, h.Placeholder(item))
		}
	}
	r.With(h.RequireAny("dashboard.view")).
		Get("/admin/search", h.Placeholder(NavItem{Label: "Pencarian"}))
}

type roleRow struct {
	Slug    string
	Members int
	System  bool
}

type rolesPage struct {
	Shell
	Roles []roleRow
}

// Roles: GET /admin/roles (daftar role, hanya baca).
func (h *AdminHandler) Roles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.rbac.ListRoles(r.Context(), rbac.AccessFrom(r.Context()))
	if err != nil {
		if errors.Is(err, rbac.ErrForbidden) {
			h.forbidden(w, r)
			return
		}
		h.log.ErrorContext(r.Context(), "list roles", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	rows := make([]roleRow, 0, len(roles))
	for _, role := range roles {
		rows = append(rows, roleRow{
			Slug:    string(role.Slug),
			Members: int(role.MemberCount),
			System:  role.IsSystem,
		})
	}

	h.page(w, r, http.StatusOK, "admin/roles", rolesPage{
		Shell: h.newShell(r, "Role", dashboardCrumb),
		Roles: rows,
	})
}

func initial(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	r, _ := utf8.DecodeRuneInString(name)
	return strings.ToUpper(string(r))
}

var monthsID = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func timeAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "baru saja"
	case d < time.Hour:
		return fmt.Sprintf("%d menit lalu", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d jam lalu", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d hari lalu", int(d.Hours()/24))
	default:
		return fmt.Sprintf("%d %s %d", t.Day(), monthsID[t.Month()-1], t.Year())
	}
}