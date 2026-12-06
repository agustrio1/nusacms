package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// NewToken menghasilkan token acak (n byte entropi) dalam base64 URL-safe.
// Token inilah yang dikirim ke klien (cookie / link email).
func NewToken(n int) (string, error) {
	if n < 16 {
		n = 16
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NewSecret menghasilkan n byte acak mentah (mis. untuk sessions.csrf_secret).
func NewSecret(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("generate secret: %w", err)
	}
	return b, nil
}

// HashTokenBytes mengembalikan SHA-256 (32 byte) dari token, sesuai kolom
// bytea token_hash. Simpan hasil ini di database, bukan token aslinya.
func HashTokenBytes(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
