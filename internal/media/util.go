package media

import (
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

// cleanText: teks beberapa baris; hanya baris baru yang boleh dari karakter kontrol.
func cleanText(s string, max int, field string) (string, error) {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r", ""))
	for _, r := range s {
		if (r != '\n' && unicode.IsControl(r)) || isBidi(r) {
			return "", invalidf("%s mengandung karakter tidak valid", field)
		}
	}
	if utf8.RuneCountInString(s) > max {
		return "", invalidf("%s maksimal %d karakter", field, max)
	}
	return s, nil
}

// escapeLike meng-escape karakter khusus pola LIKE agar pencarian bersifat literal.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
