package auth

import (
	"net/http"
	"time"
)

// CookieConfig mengatur cookie sesi.
type CookieConfig struct {
	Name   string
	Secure bool
}

// NewCookieConfig memakai prefix __Host- saat Secure: cookie hanya berlaku
// untuk host persis, wajib Secure, dan Path "/".
func NewCookieConfig(secure bool) CookieConfig {
	name := "nusa_session"
	if secure {
		name = "__Host-nusa_session"
	}
	return CookieConfig{Name: name, Secure: secure}
}

// Set menulis cookie sesi. Jika persistent=false, cookie hilang saat browser ditutup.
func (c CookieConfig) Set(w http.ResponseWriter, token string, persistent bool, expires time.Time) {
	ck := &http.Cookie{
		Name:     c.Name,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteLaxMode,
	}
	if persistent {
		ck.Expires = expires
		ck.MaxAge = int(time.Until(expires).Seconds())
	}
	http.SetCookie(w, ck)
}

// Clear menghapus cookie sesi di browser.
func (c CookieConfig) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.Name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}
