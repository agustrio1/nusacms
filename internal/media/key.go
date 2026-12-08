package media

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Bentuk kunci: tahun/bulan/32-hex.ekstensi. Hanya bentuk ini yang
// diterima Storage, jadi tidak ada path traversal yang mungkin.
var keyRe = regexp.MustCompile(`^[0-9]{4}/[0-9]{2}/[0-9a-f]{32}\.(jpg|png|gif|webp)$`)

// ValidKey memeriksa apakah key berbentuk kunci buatan NewKey.
func ValidKey(key string) bool { return keyRe.MatchString(key) }

// NewKey membuat kunci acak untuk file baru. ext harus salah satu dari
// .jpg, .png, .gif, .webp.
func NewKey(now time.Time, ext string) (string, error) {
	ext = strings.ToLower(ext)
	switch ext {
	case ".jpg", ".png", ".gif", ".webp":
	default:
		return "", ErrUnsupportedType
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("media: random key: %w", err)
	}
	t := now.UTC()
	return fmt.Sprintf("%04d/%02d/%s%s", t.Year(), int(t.Month()), hex.EncodeToString(b[:]), ext), nil
}
