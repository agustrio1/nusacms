package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
)

// RequireInstalled mengarahkan semua halaman ke /install selama belum ada
// pengguna. Rute /install sendiri selalu diteruskan.
func RequireInstalled(isInstalled func(context.Context) (bool, error), log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/install" || strings.HasPrefix(r.URL.Path, "/install/") {
				next.ServeHTTP(w, r)
				return
			}

			ok, err := isInstalled(r.Context())
			if err != nil {
				log.ErrorContext(r.Context(), "check installed", slog.Any("error", err))
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			if !ok {
				http.Redirect(w, r, "/install", http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
