package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// CSRFConfig mengatur proteksi CSRF (signed double-submit cookie).
type CSRFConfig struct {
	Secret         []byte   // minimal 32 byte, dari environment
	CookieName     string   // default "nusa_csrf"
	FieldName      string   // default "csrf_token"
	HeaderName     string   // default "X-CSRF-Token"
	Secure         bool     // true di production (HTTPS)
	ExemptPrefixes []string // mis. "/api/" (memakai token API, bukan cookie)
}

type csrfContextKey struct{}

// CSRFTokenFromContext dipakai template untuk mengisi field/meta tag.
func CSRFTokenFromContext(ctx context.Context) string {
	v, _ := ctx.Value(csrfContextKey{}).(string)
	return v
}

// CSRF mengembalikan middleware. Method aman (GET/HEAD/OPTIONS) hanya
// mendapat token; method lain wajib mengirim token yang cocok.
func CSRF(cfg CSRFConfig) (func(http.Handler) http.Handler, error) {
	if len(cfg.Secret) < 32 {
		return nil, errors.New("csrf: secret minimal 32 byte")
	}
	if cfg.CookieName == "" {
		cfg.CookieName = "nusa_csrf"
	}
	if cfg.FieldName == "" {
		cfg.FieldName = "csrf_token"
	}
	if cfg.HeaderName == "" {
		cfg.HeaderName = "X-CSRF-Token"
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, p := range cfg.ExemptPrefixes {
				if strings.HasPrefix(r.URL.Path, p) {
					next.ServeHTTP(w, r)
					return
				}
			}

			token, ok := readCSRFCookie(r, cfg)
			if !ok {
				t, err := newCSRFToken(cfg.Secret)
				if err != nil {
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				token = t
				http.SetCookie(w, &http.Cookie{
					Name:     cfg.CookieName,
					Value:    token,
					Path:     "/",
					HttpOnly: true,
					Secure:   cfg.Secure,
					SameSite: http.SameSiteLaxMode,
				})
			}
			r = r.WithContext(context.WithValue(r.Context(), csrfContextKey{}, token))

			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}

			if !sameOrigin(r) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			submitted := r.Header.Get(cfg.HeaderName)
			if submitted == "" {
				submitted = r.PostFormValue(cfg.FieldName)
			}
			if subtle.ConstantTimeCompare([]byte(submitted), []byte(token)) != 1 {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

func newCSRFToken(secret []byte) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	r := base64.RawURLEncoding.EncodeToString(raw)
	return r + "." + csrfSign(secret, r), nil
}

func csrfSign(secret []byte, raw string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(raw))
	return hex.EncodeToString(m.Sum(nil))
}

func readCSRFCookie(r *http.Request, cfg CSRFConfig) (string, bool) {
	c, err := r.Cookie(cfg.CookieName)
	if err != nil {
		return "", false
	}
	raw, sig, found := strings.Cut(c.Value, ".")
	if !found || raw == "" {
		return "", false
	}
	if !hmac.Equal([]byte(sig), []byte(csrfSign(cfg.Secret, raw))) {
		return "", false
	}
	return c.Value, true
}

// sameOrigin menolak request lintas-origin jika header Origin ada.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // token tetap wajib cocok
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return u.Host == r.Host
}
