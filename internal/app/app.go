// Package app is the composition root: it wires dependencies together.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/auth"
	"nusacms/internal/blocks"
	"nusacms/internal/comments"
	"nusacms/internal/config"
	"nusacms/internal/dashboard"
	"nusacms/internal/database"
	"nusacms/internal/health"
	"nusacms/internal/install"
	"nusacms/internal/media"
	"nusacms/internal/middleware"
	"nusacms/internal/notifications"
	"nusacms/internal/pages"
	"nusacms/internal/posts"
	"nusacms/internal/rbac"
	"nusacms/internal/scheduler"
	"nusacms/internal/security"
	"nusacms/internal/taxonomy"
	"nusacms/web"
	"nusacms/web/handlers"
)

// App holds the running application's dependencies.
type App struct {
	cfg    config.Config
	log    *slog.Logger
	db     *database.DB
	server *http.Server
	runner *scheduler.Runner
}

// New connects to the database and builds the HTTP server.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	db, err := database.Connect(ctx, cfg.Database, log)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}

	a := &App{cfg: cfg, log: log, db: db}

	handler, err := a.routes()
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("routes: %w", err)
	}

	a.server = &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		MaxHeaderBytes:    cfg.HTTP.MaxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}
	return a, nil
}

// bodyLimit membatasi body request: 1 MiB untuk semua rute, kecuali upload
// media yang boleh sedikit di atas batas satu file (sisanya untuk overhead
// multipart).
func bodyLimit(next http.Handler) http.Handler {
	small := middleware.MaxBody(1 << 20)(next)
	big := middleware.MaxBody(media.MaxUploadBytes + 1<<20)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/admin/media/upload" {
			big.ServeHTTP(w, r)
			return
		}
		small.ServeHTTP(w, r)
	})
}

func (a *App) routes() (http.Handler, error) {
	ac := a.cfg.Auth

	hasher, err := security.NewPasswordHasher(security.DefaultPasswordParams())
	if err != nil {
		return nil, fmt.Errorf("password hasher: %w", err)
	}
	authSvc := auth.NewService(auth.NewPGStore(a.db.Pool()), hasher, auth.Config{
		SessionTTL:       ac.SessionTTL,
		RememberTTL:      ac.RememberTTL,
		IdleTimeout:      ac.IdleTimeout,
		MaxLoginAttempts: ac.MaxLoginAttempts,
		MaxIPAttempts:    ac.MaxIPAttempts,
		AttemptWindow:    ac.AttemptWindow,
		LockDuration:     ac.LockDuration,
	}, a.log)

	rbacSvc := rbac.NewService(rbac.NewPGStore(a.db.Pool()), a.log)
	installSvc := install.NewService(a.db.Pool(), hasher)
	dashSvc := dashboard.NewService(a.db.Pool())
	taxSvc := taxonomy.NewService(taxonomy.NewPGStore(a.db.Pool()), a.log)
	notifSvc := notifications.NewService(a.db.Pool())

	// Media (Phase 7).
	mediaStorage, err := media.NewLocalStorage(a.cfg.Media.Dir, a.cfg.Media.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("media storage: %w", err)
	}
	mediaStore := media.NewPGStore(a.db.Pool())
	mediaSvc := media.NewService(mediaStore, mediaStorage, a.log)
	mediaLoader := media.NewLoader(mediaStore, mediaStorage)

	// Konten: artikel (6) dan halaman (6I) berbagi registri blok dan loader media.
	blockReg := blocks.DefaultRegistry()
	postSvc := posts.NewService(posts.NewPGStore(a.db.Pool()), blockReg, taxSvc, mediaLoader, a.log)
	pageSvc := pages.NewService(pages.NewPGStore(a.db.Pool()), blockReg, mediaLoader, a.log)

	// Komentar (Phase 8). Pengaturan Diskusi dibagi antara service dan guard
	// (8D); notifikasi ke penulis artikel lewat notifSvc.
	commentStore := comments.NewPGStore(a.db.Pool())
	discussion := comments.NewSettingsProvider(commentStore)
	commentSvc := comments.NewService(commentStore, a.log, comments.DefaultMaxDepth)
	commentSvc.SetSettings(discussion)
	commentSvc.SetNotifier(notifSvc, commentStore)
	commentGuard := comments.NewGuard(ac.CSRFSecret, commentStore)
	commentGuard.SetSettings(discussion)

	// Pekerjaan latar belakang (Phase 6G): penerbitan artikel terjadwal.
	a.runner = scheduler.New(a.log)
	if err := a.runner.Add(scheduler.Job{
		Name:     "publish-scheduled-posts",
		Interval: 30 * time.Second,
		Run: func(ctx context.Context) error {
			_, err := postSvc.PublishDue(ctx)
			return err
		},
	}); err != nil {
		return nil, fmt.Errorf("scheduler: %w", err)
	}

	cookies := auth.NewCookieConfig(ac.CookieSecure)

	csrfName := "nusa_csrf"
	if ac.CookieSecure {
		csrfName = "__Host-nusa_csrf"
	}
	csrfMW, err := middleware.CSRF(middleware.CSRFConfig{
		Secret:         []byte(ac.CSRFSecret),
		CookieName:     csrfName,
		Secure:         ac.CookieSecure,
		ExemptPrefixes: []string{"/api/"}, // API memakai token, bukan cookie (Phase 13)
	})
	if err != nil {
		return nil, fmt.Errorf("csrf: %w", err)
	}

	renderer, err := web.NewRenderer()
	if err != nil {
		return nil, fmt.Errorf("renderer: %w", err)
	}

	staticCache := "no-cache"
	if a.cfg.IsProduction() {
		staticCache = "public, max-age=3600"
	}
	static, err := web.StaticHandler(staticCache)
	if err != nil {
		return nil, fmt.Errorf("static: %w", err)
	}

	authH := handlers.NewAuthHandler(authSvc, renderer, cookies, a.log)
	installH := handlers.NewInstallHandler(installSvc, authSvc, renderer, cookies, config.InstallToken(), config.Version, a.log)
	adminH := handlers.NewAdminHandler(renderer, rbacSvc, notifSvc, config.Version, a.log)
	dashH := handlers.NewDashboardHandler(adminH, dashSvc)
	taxH := handlers.NewTaxonomyHandler(adminH, taxSvc)
	postsH := handlers.NewPostsHandler(adminH, postSvc, taxSvc)
	pagesH := handlers.NewPagesHandler(adminH, pageSvc)
	commentsH := handlers.NewCommentsHandler(adminH, commentSvc)
	pubCommentsH := handlers.NewPublicCommentsHandler(commentSvc, commentGuard, a.log)
	discussionH := handlers.NewDiscussionHandler(adminH, discussion)
	mediaH := handlers.NewMediaHandler(adminH, mediaSvc)
	loginLimiter := middleware.NewRateLimiter(ac.LoginRateLimit, time.Minute)
	commentLimiter := middleware.NewRateLimiter(5, time.Minute)       // POST /comments per IP
	commentTokenLimiter := middleware.NewRateLimiter(30, time.Minute) // GET /comments/token per IP
	clientKey := func(r *http.Request) string { return middleware.ClientIP(r).String() }

	r := chi.NewRouter()

	// Order matters: the logger wraps Recovery so it records the 500.
	r.Use(middleware.RequestID)
	r.Use(middleware.RequestLogger(a.log))
	r.Use(middleware.Recovery(a.log))
	r.Use(middleware.SecurityHeaders(a.cfg.IsProduction()))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteJSONError(w, r, http.StatusNotFound, "not_found", "Resource not found.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteJSONError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	})

	// Health, aset statis, dan file upload: di luar CSRF dan sesi agar tidak menerima cookie.
	hh := health.NewHandler(a.db, a.log, config.Version)
	r.Get("/healthz", hh.Live)
	r.Get("/readyz", hh.Ready)
	r.Get("/static/*", static.ServeHTTP)
	r.Get(a.cfg.Media.BaseURL+"/*", mediaStorage.Handler().ServeHTTP)

	r.Group(func(r chi.Router) {
		// Selama belum ada pengguna, semua halaman diarahkan ke /install.
		r.Use(middleware.RequireInstalled(installSvc.IsInstalled, a.log))
		// Batas 1 MiB; upload media punya batas sendiri (lihat bodyLimit).
		r.Use(bodyLimit)
		r.Use(csrfMW)
		r.Use(middleware.Session(authSvc, cookies, a.log))
		r.Use(middleware.Access(rbacSvc))

		// Placeholder until the public frontend exists (Phase 9).
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("NusaCMS " + config.Version + " is running\n"))
		})

		r.Get("/install", installH.Show)
		r.With(middleware.RateLimit(loginLimiter, clientKey)).Post("/install", installH.Submit)

		r.Get("/login", authH.ShowLogin)
		r.With(middleware.RateLimit(loginLimiter, clientKey)).Post("/login", authH.Login)
		r.Post("/logout", authH.Logout)

		// Komentar publik (Phase 8C). POST tetap lewat CSRF; token formulir
		// dan honeypot diperiksa di comments.Guard.
		r.With(middleware.RateLimit(commentTokenLimiter, clientKey)).Get("/comments/token", pubCommentsH.Token)
		r.With(middleware.RateLimit(commentLimiter, clientKey)).Post("/comments", pubCommentsH.Submit)

		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			// Placeholder "segera hadir" dipasang PERTAMA. Di chi, pendaftaran
			// rute yang sama belakangan menimpa yang lebih dulu, jadi rute
			// asli di bawah ini yang menang.
			adminH.MountPlaceholders(r)

			r.Get("/admin", func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
			})

			// Dashboard dan fragmen HTMX-nya; setiap rute punya cek izin sendiri.
			dashView := adminH.RequireAny(rbac.PermDashboardView)
			r.With(dashView).Get("/admin/dashboard", dashH.Show)
			r.With(dashView).Get("/admin/dashboard/overview", dashH.Overview)
			r.With(adminH.RequireAny("posts.view", "posts.edit_own")).Get("/admin/dashboard/recent-posts", dashH.RecentPosts)
			r.With(adminH.RequireAny("system.health")).Get("/admin/dashboard/health", dashH.Health)
			r.With(adminH.RequireAny("posts.create")).Post("/admin/dashboard/quick-draft", dashH.QuickDraft)

			r.With(adminH.RequireAny(rbac.PermRolesManage)).Get("/admin/roles", adminH.Roles)

			// Kategori dan tag (Phase 6D).
			catManage := adminH.RequireAny(rbac.PermCategoriesManage)
			r.With(catManage).Get("/admin/categories", taxH.Categories)
			r.With(catManage).Post("/admin/categories", taxH.CategoryCreate)
			r.With(catManage).Get("/admin/categories/{id}/edit", taxH.CategoryEdit)
			r.With(catManage).Post("/admin/categories/{id}", taxH.CategoryUpdate)
			r.With(catManage).Post("/admin/categories/{id}/delete", taxH.CategoryDelete)

			tagManage := adminH.RequireAny(rbac.PermTagsManage)
			r.With(tagManage).Get("/admin/tags", taxH.Tags)
			r.With(tagManage).Post("/admin/tags", taxH.TagCreate)
			r.With(tagManage).Get("/admin/tags/{id}/edit", taxH.TagEdit)
			r.With(tagManage).Post("/admin/tags/{id}", taxH.TagUpdate)
			r.With(tagManage).Post("/admin/tags/{id}/delete", taxH.TagDelete)

			// Artikel (Phase 6E). Izin per-artikel diperiksa lagi di posts.Service.
			postAny := adminH.RequireAny(rbac.PermPostsView, rbac.PermPostsCreate, rbac.PermPostsEdit, rbac.PermPostsEditOwn)
			postCreate := adminH.RequireAny(rbac.PermPostsCreate)
			r.With(postAny).Get("/admin/posts", postsH.List)
			r.With(postCreate).Get("/admin/posts/create", postsH.New)
			r.With(postCreate).Post("/admin/posts", postsH.Create)
			// Pratinjau (Phase 6H). Rute statis /preview menang atas /{id} di chi.
			r.With(postCreate).Post("/admin/posts/preview", postsH.PreviewDraft)
			r.With(postAny).Get("/admin/posts/{id}/preview", postsH.Preview)
			r.With(postAny).Post("/admin/posts/{id}/preview", postsH.PreviewDraft)
			r.With(postAny).Get("/admin/posts/{id}/edit", postsH.Edit)
			r.With(postAny).Post("/admin/posts/{id}", postsH.Update)
			r.With(postAny).Post("/admin/posts/{id}/status", postsH.Status)
			r.With(postAny).Post("/admin/posts/{id}/restore", postsH.Restore)
			r.With(postAny).Post("/admin/posts/{id}/delete", postsH.Delete)
			r.With(postAny).Post("/admin/posts/{id}/autosave", postsH.Autosave)
			r.With(postAny).Post("/admin/posts/{id}/revisions/{n}/restore", postsH.RestoreRevision)

			// Halaman (Phase 6I). Izin per-halaman diperiksa lagi di pages.Service.
			// Rute statis (create, preview) menang atas /{id} di chi.
			pageRead := adminH.RequireAny(pages.ReadPerms()...)
			pageCreate := adminH.RequireAny(pages.PermCreate, pages.PermManage)
			r.With(pageRead).Get("/admin/pages", pagesH.List)
			r.With(pageCreate).Get("/admin/pages/create", pagesH.New)
			r.With(pageCreate).Post("/admin/pages", pagesH.Create)
			r.With(pageCreate).Post("/admin/pages/preview", pagesH.PreviewDraft)
			r.With(pageRead).Get("/admin/pages/{id}/preview", pagesH.Preview)
			r.With(pageRead).Post("/admin/pages/{id}/preview", pagesH.PreviewDraft)
			r.With(pageRead).Get("/admin/pages/{id}/edit", pagesH.Edit)
			r.With(pageRead).Post("/admin/pages/{id}", pagesH.Update)
			r.With(pageRead).Post("/admin/pages/{id}/status", pagesH.Status)
			r.With(pageRead).Post("/admin/pages/{id}/restore", pagesH.Restore)
			r.With(pageRead).Post("/admin/pages/{id}/delete", pagesH.Delete)
			r.With(pageRead).Post("/admin/pages/{id}/autosave", pagesH.Autosave)
			r.With(pageRead).Post("/admin/pages/{id}/revisions/{n}/restore", pagesH.RestoreRevision)

			// Media (Phase 7). Izin per-file diperiksa lagi di media.Service.
			// Rute statis (upload, folders, picker) menang atas /{id} di chi.
			mediaRead := adminH.RequireAny(media.ReadPerms()...)
			mediaUpload := adminH.RequireAny(media.PermUpload)
			mediaManage := adminH.RequireAny(media.PermManage)
			r.With(mediaRead).Get("/admin/media", mediaH.List)
			r.With(mediaRead).Get("/admin/media/picker", mediaH.Picker)
			r.With(mediaUpload).Post("/admin/media/upload", mediaH.Upload)
			r.With(mediaManage).Post("/admin/media/folders", mediaH.FolderCreate)
			r.With(mediaManage).Post("/admin/media/folders/{id}/delete", mediaH.FolderDelete)
			r.With(mediaRead).Get("/admin/media/{id}/edit", mediaH.Edit)
			r.With(mediaRead).Post("/admin/media/{id}", mediaH.Update)
			r.With(mediaRead).Post("/admin/media/{id}/delete", mediaH.Delete)

			// Komentar (Phase 8B). Izin diperiksa lagi di comments.Service.
			// Rute statis (bulk) menang atas /{id} di chi.
			cmtModerate := adminH.RequireAny(comments.PermModerate)
			r.With(cmtModerate).Get("/admin/comments", commentsH.List)
			r.With(cmtModerate).Post("/admin/comments/bulk", commentsH.Bulk)
			r.With(cmtModerate).Get("/admin/comments/{id}", commentsH.View)
			r.With(cmtModerate).Post("/admin/comments/{id}/reply", commentsH.Reply)
			r.With(cmtModerate).Post("/admin/comments/{id}/{action}", commentsH.Moderate)

			// Pengaturan Diskusi (Phase 8D).
			settingsManage := adminH.RequireAny("settings.manage")
			r.With(settingsManage).Get("/admin/settings/discussion", discussionH.Show)
			r.With(settingsManage).Post("/admin/settings/discussion", discussionH.Save)
		})
	})

	return r, nil
}

// Run serves HTTP dan menjalankan job latar belakang sampai ctx dibatalkan,
// lalu shutdown dengan rapi.
func (a *App) Run(ctx context.Context) error {
	runCtx, stop := context.WithCancel(ctx)
	defer stop()

	a.runner.Start(runCtx)

	errCh := make(chan error, 1)
	go func() {
		a.log.Info("http server listening", slog.String("addr", a.cfg.HTTP.Addr))
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		stop()
		a.runner.Wait()
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		a.log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if err := a.server.Shutdown(shutdownCtx); err != nil {
		stop()
		a.runner.Wait()
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	stop()
	a.runner.Wait() // tunggu job yang sedang berjalan, sebelum DB ditutup di Close()
	a.log.Info("http server stopped")
	return nil
}

// Close releases resources. Call after Run returns.
func (a *App) Close() {
	a.db.Close()
	a.log.Info("database connection closed")
}
