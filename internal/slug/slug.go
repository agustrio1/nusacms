// Package slug membuat slug URL dari judul dan memastikan keunikannya.
package slug

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// MaxLen adalah panjang maksimum slug.
const MaxLen = 80

// ErrNoUniqueSlug dikembalikan jika semua kandidat sudah terpakai.
var ErrNoUniqueSlug = errors.New("slug: no unique slug found")

var fold = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ç", "c",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ì", "i", "í", "i", "î", "i", "ï", "i",
	"ñ", "n", "ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ý", "y", "ÿ", "y", "ß", "ss",
)

// Make mengubah teks menjadi slug: huruf kecil ASCII, angka, dan tanda hubung.
// Hasil bisa kosong (mis. judul non-Latin); pemanggil menentukan cadangannya.
func Make(s string) string {
	s = fold.Replace(strings.ToLower(s))
	var b strings.Builder
	prevDash := true
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return trimTo(strings.Trim(b.String(), "-"), MaxLen)
}

func trimTo(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.Trim(s, "-")
}

// Unique mencari slug yang belum dipakai dengan menambah -2, -3, dst.
// taken harus memeriksa database; untuk menutup balapan dua request,
// pemanggil tetap bergantung pada unique constraint saat INSERT.
func Unique(ctx context.Context, base string, taken func(context.Context, string) (bool, error)) (string, error) {
	if base == "" {
		base = "item"
	}
	for i := 1; i <= 50; i++ {
		cand := base
		if i > 1 {
			suffix := "-" + strconv.Itoa(i)
			cand = trimTo(base, MaxLen-len(suffix)) + suffix
		}
		used, err := taken(ctx, cand)
		if err != nil {
			return "", err
		}
		if !used {
			return cand, nil
		}
	}
	return "", ErrNoUniqueSlug
}
