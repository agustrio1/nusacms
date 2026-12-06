package middleware

import (
	"net/http"
	"net/netip"
)

// ClientIP mengembalikan IP koneksi langsung (RemoteAddr).
// Header seperti X-Forwarded-For sengaja tidak dipercaya karena bisa
// dipalsukan; dukungan reverse proxy tepercaya ditambahkan di Phase 14.
func ClientIP(r *http.Request) netip.Addr {
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().Unmap()
	}
	if a, err := netip.ParseAddr(r.RemoteAddr); err == nil {
		return a.Unmap()
	}
	return netip.Addr{}
}
