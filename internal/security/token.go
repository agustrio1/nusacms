package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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

// HashToken mengembalikan SHA-256 hex dari token. Simpan hasil ini di database,
// jangan simpan token aslinya. Token acak berentropi tinggi tidak butuh bcrypt/argon2.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}