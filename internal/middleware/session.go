package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"nusacms/internal/auth"
)

// Session membaca cookie sesi dan menaruh Principal di context bila valid.
// Request tanpa sesi valid tetap diteruskan sebagai anonim; gunakan
// RequireAuth untuk rute yang wajib login.
func Session(svc *auth.Service, cookies auth.CookieConfig, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c, err := r.Cookie(cookies.Name); err == nil && c.Value != "" {
				p, aerr := svc.Authenticate(r.Context(), c.Value)
				switch {
				case aerr == nil:
					r = r.WithContext(auth.WithPrincipal(r.Context(), p))
				case errors.Is(aerr, auth.ErrSessionInvalid):
					cookies.Clear(w)
				default:
					// Gangguan database: perlakukan anonim, rute terproteksi tetap menolak.
					log.ErrorContext(r.Context(), "authenticate session", slog.Any("error", aerr))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAuth menolak request anonim. Browser biasa diarahkan ke /login;
// request HTMX mendapat 401 dengan HX-Redirect.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.PrincipalFrom(r.Context()) != nil {
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", "/login")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		target := "/login"
		if r.Method == http.MethodGet {
			target += "?next=" + url.QueryEscape(r.URL.RequestURI())
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
	})
}
