package posts

import (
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

// nz memastikan slice tidak nil (ANY(NULL) tidak menghapus apa pun).
func nz(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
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

func normalizeSEO(in SEO) (SEO, error) {
	title, err := cleanLine(in.Title, 200, "judul SEO")
	if err != nil {
		return in, err
	}
	desc, err := cleanLine(in.Description, 320, "deskripsi SEO")
	if err != nil {
		return in, err
	}
	canon := strings.TrimSpace(in.CanonicalURL)
	if canon != "" {
		u, err := url.Parse(canon)
		if err != nil || len(canon) > 2000 || strings.ContainsAny(canon, " \t\r\n") ||
			(u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return in, invalidf("URL kanonis harus berupa alamat http atau https yang valid")
		}
	}
	return SEO{Title: title, Description: desc, CanonicalURL: canon}, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
