package middleware

import "net/http"

// MaxBody membatasi ukuran body request. Upload media akan memakai
// batas terpisah yang lebih besar di Phase 7.
func MaxBody(n int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, n)
			next.ServeHTTP(w, r)
		})
	}
}
