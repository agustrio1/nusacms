package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"nusacms/internal/auth"
	"nusacms/internal/dashboard"
	"nusacms/internal/middleware"
	"nusacms/internal/rbac"
)

// DashboardHandler menangani halaman dashboard dan fragmen HTMX-nya.
type DashboardHandler struct {
	*AdminHandler
	dash *dashboard.Service
}

// NewDashboardHandler membuat DashboardHandler.
func NewDashboardHandler(admin *AdminHandler, dash *dashboard.Service) *DashboardHandler {
	return &DashboardHandler{AdminHandler: admin, dash: dash}
}

// dashCan adalah izin yang menentukan widget mana yang tampil.
type dashCan struct {
	Posts      bool // posts.view
	OwnPosts   bool // posts.edit_own
	Pages      bool
	Comments   bool
	Users      bool
	Health     bool
	Plugins    bool
	Themes     bool
	Audit      bool
	QuickDraft bool
}

type recentPostRow struct {
	Title       string
	Author      string
	When        string
	StatusLabel string
	Tone        string
}

type activityRow struct {
	Text string
	When string
}

type auditRow struct {
	When   string
	Actor  string
	Action string
	Entity string
}

type loginView struct {
	HasPrevious  bool
	PreviousWhen string
	PreviousIP   string
	Failed       int64
}

type pluginView struct {
	Active int64
	Errors int64
	Names  []string
}

type themeView struct {
	Found   bool
	Name    string
	Version string
	Author  string
}

type draftForm struct {
	Title      string
	Note       string
	Error      string
	SavedTitle string
	Saved      bool
	Errors     map[string]string
}

type quickAction struct {
	Label string
	Path  string
	Badge string
}

var quickActionDefs = []struct {
	Label string
	Path  string
	Perms []string
}{
	{"Tulis artikel", "/admin/posts/create", []string{"posts.create"}},
	{"Buat halaman", "/admin/pages/create", []string{"pages.create", "pages.manage"}},
	{"Unggah media", "/admin/media", []string{"media.upload"}},
	{"Moderasi komentar", "/admin/comments", []string{"comments.moderate"}},
	{"Kelola pengguna", "/admin/users", []string{"users.manage"}},
	{"Kustomisasi tampilan", "/admin/appearance/customize", []string{"appearance.customize"}},
	{"Pengaturan situs", "/admin/settings", []string{"settings.manage"}},
}

// dashboardPage adalah data untuk halaman penuh maupun fragmen. Pada fragmen
// hanya bagian yang relevan yang diisi.
type dashboardPage struct {
	Shell
	Can dashCan

	Range          string
	Ranges         []rangeOption
	OverviewFailed bool
	Cards          []statCard
	Chart          chartView
	Pending        int64

	RecentPosts       []recentPostRow
	RecentPostsFailed bool
	Activity          []activityRow
	ActivityFailed    bool
	Audit             []auditRow
	AuditFailed       bool
	Login             loginView
	LoginFailed       bool
	Plugins           pluginView
	PluginsFailed     bool
	Theme             themeView
	ThemeFailed       bool
	Health            healthView
	HealthFailed      bool
	QuickActions      []quickAction
	Draft             draftForm
}

func currentUserID(ctx context.Context) string {
	if p := auth.PrincipalFrom(ctx); p != nil {
		return fmt.Sprint(p.User.ID)
	}
	return ""
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func (h *DashboardHandler) abilities(r *http.Request) dashCan {
	ctx := r.Context()
	acc := rbac.AccessFrom(ctx)
	return dashCan{
		Posts:      acc.Can(ctx, "posts.view"),
		OwnPosts:   acc.Can(ctx, "posts.edit_own"),
		Pages:      canAny(ctx, acc, []string{"pages.view", "pages.manage"}),
		Comments:   acc.Can(ctx, "comments.moderate"),
		Users:      canAny(ctx, acc, []string{"users.view", "users.manage"}),
		Health:     acc.Can(ctx, "system.health"),
		Plugins:    acc.Can(ctx, "plugins.manage"),
		Themes:     acc.Can(ctx, "themes.manage"),
		Audit:      acc.Can(ctx, "audit.view"),
		QuickDraft: acc.Can(ctx, "posts.create"),
	}
}

// fragmentPage menyiapkan data untuk respons fragmen (tanpa Shell penuh).
func (h *DashboardHandler) fragmentPage(r *http.Request) *dashboardPage {
	return &dashboardPage{
		Shell: Shell{CSRFToken: middleware.CSRFTokenFromContext(r.Context())},
		Can:   h.abilities(r),
	}
}

// fragment menulis satu blok template. HTMX tidak menukar respons 4xx/5xx,
// jadi kegagalan widget ditampilkan di dalam fragmen dengan status 200.
func (h *DashboardHandler) fragment(w http.ResponseWriter, r *http.Request, name string, p *dashboardPage) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.render.RenderFragment(w, http.StatusOK, "admin/dashboard", name, p); err != nil {
		h.log.ErrorContext(r.Context(), "render dashboard fragment", slog.String("fragment", name), slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// Show: GET /admin/dashboard
func (h *DashboardHandler) Show(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := &dashboardPage{
		Shell: h.newShell(r, "Dashboard"),
		Can:   h.abilities(r),
	}

	h.loadOverview(ctx, p, dashboard.ParseRange(r.URL.Query().Get("range")))
	h.loadQuickActions(ctx, p)
	h.loadRecentPosts(ctx, p)
	h.loadActivity(ctx, p)
	h.loadAudit(ctx, p)
	h.loadLogin(ctx, p)
	h.loadPlugins(ctx, p)
	h.loadTheme(ctx, p)
	h.loadHealth(ctx, p)

	h.page(w, r, http.StatusOK, "admin/dashboard", p)
}

// Overview: GET /admin/dashboard/overview (HTMX)
func (h *DashboardHandler) Overview(w http.ResponseWriter, r *http.Request) {
	if !isHTMX(r) {
		http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
		return
	}
	p := h.fragmentPage(r)
	h.loadOverview(r.Context(), p, dashboard.ParseRange(r.URL.Query().Get("range")))
	h.fragment(w, r, "overview", p)
}

// RecentPosts: GET /admin/dashboard/recent-posts (HTMX)
func (h *DashboardHandler) RecentPosts(w http.ResponseWriter, r *http.Request) {
	if !isHTMX(r) {
		http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
		return
	}
	p := h.fragmentPage(r)
	h.loadRecentPosts(r.Context(), p)
	h.fragment(w, r, "recent-posts", p)
}

// Health: GET /admin/dashboard/health (HTMX)
func (h *DashboardHandler) Health(w http.ResponseWriter, r *http.Request) {
	if !isHTMX(r) {
		http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
		return
	}
	p := h.fragmentPage(r)
	h.loadHealth(r.Context(), p)
	h.fragment(w, r, "health", p)
}

// QuickDraft: POST /admin/dashboard/quick-draft
func (h *DashboardHandler) QuickDraft(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	title := strings.TrimSpace(r.PostFormValue("title"))
	note := strings.TrimSpace(r.PostFormValue("note"))

	p := h.fragmentPage(r)
	p.Draft = draftForm{Title: title, Note: note}

	if errs := dashboard.ValidateDraft(title, note); len(errs) > 0 {
		if !isHTMX(r) {
			http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
			return
		}
		p.Draft.Errors = errs
		h.fragment(w, r, "quick-draft", p)
		return
	}

	_, err := h.dash.CreateQuickDraft(ctx, rbac.AccessFrom(ctx), currentUserID(ctx), title, note)
	switch {
	case err == nil:
	case errors.Is(err, rbac.ErrForbidden):
		h.forbidden(w, r)
		return
	default:
		h.log.ErrorContext(ctx, "create quick draft", slog.Any("error", err))
		if !isHTMX(r) {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		p.Draft.Error = "Gagal menyimpan draf. Coba lagi."
		h.fragment(w, r, "quick-draft", p)
		return
	}

	if !isHTMX(r) {
		http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
		return
	}
	p.Draft = draftForm{Saved: true, SavedTitle: title}
	// Memberi tahu widget "Artikel terbaru" agar memuat ulang dirinya.
	w.Header().Set("HX-Trigger", "draft-created")
	h.fragment(w, r, "quick-draft", p)
}

func (h *DashboardHandler) loadOverview(ctx context.Context, p *dashboardPage, rng dashboard.Range) {
	p.Range = string(rng)
	p.Ranges = rangeOptions(rng)

	period := h.dash.Period(ctx, rng)

	counts, err := h.dash.Counts(ctx, period)
	if err != nil {
		h.log.ErrorContext(ctx, "dashboard counts", slog.Any("error", err))
		p.OverviewFailed = true
		return
	}
	p.Cards = buildCards(counts, p.Can, rng)
	if p.Can.Comments {
		p.Pending = counts.PendingComments
	}

	if p.Can.Posts || p.Can.Comments {
		points, err := h.dash.DailySeries(ctx, period)
		if err != nil {
			h.log.ErrorContext(ctx, "dashboard series", slog.Any("error", err))
			p.OverviewFailed = true
			return
		}
		p.Chart = buildChart(points, p.Can.Posts, p.Can.Comments, rng)
	}
}

func (h *DashboardHandler) loadQuickActions(ctx context.Context, p *dashboardPage) {
	acc := rbac.AccessFrom(ctx)
	for _, d := range quickActionDefs {
		if !canAny(ctx, acc, d.Perms) {
			continue
		}
		qa := quickAction{Label: d.Label, Path: d.Path}
		if d.Path == "/admin/comments" && p.Pending > 0 {
			qa.Badge = formatInt(p.Pending)
		}
		p.QuickActions = append(p.QuickActions, qa)
	}
}

func (h *DashboardHandler) loadRecentPosts(ctx context.Context, p *dashboardPage) {
	if !p.Can.Posts && !p.Can.OwnPosts {
		return
	}
	// Tanpa posts.view, hanya artikel milik sendiri yang boleh terlihat.
	owner := ""
	if !p.Can.Posts {
		owner = currentUserID(ctx)
	}
	rows, err := h.dash.RecentPosts(ctx, owner, 6)
	if err != nil {
		h.log.ErrorContext(ctx, "dashboard recent posts", slog.Any("error", err))
		p.RecentPostsFailed = true
		return
	}
	now := timeNow()
	for _, rp := range rows {
		label, tone := postStatus(rp.Status)
		p.RecentPosts = append(p.RecentPosts, recentPostRow{
			Title: rp.Title, Author: rp.Author, When: timeAgo(now, rp.CreatedAt),
			StatusLabel: label, Tone: tone,
		})
	}
}

func (h *DashboardHandler) loadActivity(ctx context.Context, p *dashboardPage) {
	if !p.Can.Posts {
		return
	}
	items, err := h.dash.RecentActivity(ctx, 8)
	if err != nil {
		h.log.ErrorContext(ctx, "dashboard activity", slog.Any("error", err))
		p.ActivityFailed = true
		return
	}
	now := timeNow()
	for _, a := range items {
		p.Activity = append(p.Activity, activityRow{Text: activityText(a), When: timeAgo(now, a.At)})
	}
}

func (h *DashboardHandler) loadAudit(ctx context.Context, p *dashboardPage) {
	if !p.Can.Audit {
		return
	}
	events, err := h.dash.AuditEvents(ctx, 8)
	if err != nil {
		h.log.ErrorContext(ctx, "dashboard audit", slog.Any("error", err))
		p.AuditFailed = true
		return
	}
	now := timeNow()
	for _, e := range events {
		entity := e.EntityType
		if e.EntityID != "" {
			entity += " " + e.EntityID
		}
		p.Audit = append(p.Audit, auditRow{When: timeAgo(now, e.At), Actor: e.Actor, Action: e.Action, Entity: entity})
	}
}

func (h *DashboardHandler) loadLogin(ctx context.Context, p *dashboardPage) {
	info, err := h.dash.LoginInfo(ctx, currentUserID(ctx))
	if err != nil {
		h.log.WarnContext(ctx, "dashboard login info", slog.Any("error", err))
		p.LoginFailed = true
		return
	}
	p.Login = loginView{Failed: info.FailedWeek}
	if info.HasPrevious {
		p.Login.HasPrevious = true
		p.Login.PreviousWhen = timeAgo(timeNow(), info.PreviousAt)
		p.Login.PreviousIP = info.PreviousIP
	}
}

func (h *DashboardHandler) loadPlugins(ctx context.Context, p *dashboardPage) {
	if !p.Can.Plugins {
		return
	}
	sum, err := h.dash.Plugins(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "dashboard plugins", slog.Any("error", err))
		p.PluginsFailed = true
		return
	}
	p.Plugins = pluginView{Active: sum.Active, Errors: sum.Errors, Names: sum.Names}
}

func (h *DashboardHandler) loadTheme(ctx context.Context, p *dashboardPage) {
	if !p.Can.Themes {
		return
	}
	t, err := h.dash.ActiveTheme(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "dashboard theme", slog.Any("error", err))
		p.ThemeFailed = true
		return
	}
	p.Theme = themeView{Found: t.Found, Name: t.Name, Version: t.Version, Author: t.Author}
}

func (h *DashboardHandler) loadHealth(ctx context.Context, p *dashboardPage) {
	if !p.Can.Health {
		return
	}
	hl, err := h.dash.Health(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "dashboard health", slog.Any("error", err))
		p.HealthFailed = true
		return
	}
	p.Health = buildHealth(hl, h.version)
}