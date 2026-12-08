package comments

import (
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func normUUID(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	return s, uuidRe.MatchString(s)
}

// nullStr: string kosong menjadi NULL.
func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func isBidi(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}

// cleanLine merapikan spasi dan menolak karakter kontrol atau bidi.
func cleanLine(s string, max int, field string) (string, error) {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	for _, r := range s {
		if unicode.IsControl(r) || isBidi(r) {
			return "", invalidf("%s mengandung karakter tidak valid", field)
		}
	}
	if utf8.RuneCountInString(s) > max {
		return "", invalidf("%s maksimal %d karakter", field, max)
	}
	return s, nil
}

// cleanContent: teks beberapa baris; hanya baris baru yang boleh dari
// karakter kontrol. Baris kosong beruntun dirapatkan.
func cleanContent(s string) (string, error) {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r", ""))
	if s == "" {
		return "", invalidf("komentar wajib diisi")
	}
	for _, r := range s {
		if (r != '\n' && r != '\t' && unicode.IsControl(r)) || isBidi(r) {
			return "", invalidf("komentar mengandung karakter tidak valid")
		}
	}
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	if utf8.RuneCountInString(s) > MaxContent {
		return "", invalidf("komentar maksimal %d karakter", MaxContent)
	}
	return s, nil
}

// normalizeEmail menerima alamat polos "nama@domain" saja.
func normalizeEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > MaxEmailLen || strings.ContainsAny(s, " \t\r\n<>\"") {
		return "", invalidf("alamat email tidak valid")
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" {
		return "", invalidf("alamat email tidak valid")
	}
	return strings.ToLower(s), nil
}

// cleanURL: kosong boleh; selain itu harus http atau https.
func cleanURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if len(s) > MaxURLLen || strings.ContainsAny(s, " \t\r\n\\") {
		return "", invalidf("alamat situs tidak valid")
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", invalidf("alamat situs harus diawali http:// atau https://")
	}
	return s, nil
}

// cleanIP mengembalikan bentuk kanonik alamat IP, atau kosong bila tidak valid.
func cleanIP(s string) string {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return ""
	}
	return a.Unmap().String()
}

// cleanUserAgent membuang karakter kontrol dan memotong panjangnya.
func cleanUserAgent(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || isBidi(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > MaxUserAgentLen {
		s = string([]rune(s)[:MaxUserAgentLen])
	}
	return s
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
