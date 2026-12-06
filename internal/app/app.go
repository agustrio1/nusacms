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
	"nusacms/internal/config"
	"nusacms/internal/dashboard"
	"nusacms/internal/database"
	"nusacms/internal/health"
	"nusacms/internal/install"
	"nusacms/internal/middleware"
	"nusacms/internal/notifications"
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

	// Media loader nil sampai Phase 7: blok gambar dilewati saat render.
	postSvc := posts.NewService(posts.NewPGStore(a.db.Pool()), blocks.DefaultRegistry(), taxSvc, nil, a.log)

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
	adminH := handlers.NewAdminHandler(renderer, rbacSvc, notifications.NewService(a.db.Pool()), config.Version, a.log)
	dashH := handlers.NewDashboardHandler(adminH, dashSvc)
	taxH := handlers.NewTaxonomyHandler(adminH, taxSvc)
	postsH := handlers.NewPostsHandler(adminH, postSvc, taxSvc)
	loginLimiter := middleware.NewRateLimiter(ac.LoginRateLimit, time.Minute)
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

	// Health dan aset statis: di luar CSRF dan sesi agar tidak menerima cookie.
	hh := health.NewHandler(a.db, a.log, config.Version)
	r.Get("/healthz", hh.Live)
	r.Get("/readyz", hh.Ready)
	r.Get("/static/*", static.ServeHTTP)

	r.Group(func(r chi.Router) {
		// Selama belum ada pengguna, semua halaman diarahkan ke /install.
		r.Use(middleware.RequireInstalled(installSvc.IsInstalled, a.log))
		// Batas 1 MiB; rute upload media (Phase 7) memakai batas sendiri.
		r.Use(middleware.MaxBody(1 << 20))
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
