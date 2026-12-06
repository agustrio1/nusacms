package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"nusacms/internal/auth"
	"nusacms/internal/rbac"
)

// Access memasang rbac.Access untuk pengguna yang sudah login.
// Pasang SETELAH middleware Session.
func Access(svc *rbac.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if p := auth.PrincipalFrom(r.Context()); p != nil {
				r = r.WithContext(rbac.WithAccess(r.Context(), svc.NewAccess(p.User.ID)))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequirePermission menolak request tanpa permission (403). Gunakan setelah
// RequireAuth. Gangguan database dibalas 500, bukan diloloskan.
func RequirePermission(perm string, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			err := rbac.AccessFrom(r.Context()).Require(r.Context(), perm)
			switch {
			case err == nil:
				next.ServeHTTP(w, r)
			case errors.Is(err, rbac.ErrForbidden):
				forbidden(w, r)
			default:
				log.ErrorContext(r.Context(), "authorization check failed", slog.String("permission", perm), slog.Any("error", err))
				WriteJSONError(w, r, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
			}
		})
	}
}

func forbidden(w http.ResponseWriter, r *http.Request) {
	const msg = "Anda tidak memiliki izin untuk melakukan tindakan ini."
	if r.Header.Get("HX-Request") == "true" || strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Error(w, msg, http.StatusForbidden)
		return
	}
	WriteJSONError(w, r, http.StatusForbidden, "forbidden", msg)
}
