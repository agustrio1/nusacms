package blocks

import (
	"html"
	"strings"
	"unicode/utf8"
)

func (e *Env) stripHTML(s string) string {
	return strings.TrimSpace(html.UnescapeString(e.Reg.strict.Sanitize(s)))
}

func (r *Registry) collectText(env *Env, blocks []Block, out *[]string) {
	for _, b := range blocks {
		t, ok := r.types[b.Type]
		if !ok {
			continue
		}
		if te, ok := t.(TextExtractor); ok {
			if s := strings.TrimSpace(te.Text(env, b.Data)); s != "" {
				*out = append(*out, s)
			}
		}
	}
}

func (r *Registry) collectMedia(env *Env, blocks []Block, out *[]string) {
	for _, b := range blocks {
		t, ok := r.types[b.Type]
		if !ok {
			continue
		}
		if mr, ok := t.(MediaReferencer); ok {
			*out = append(*out, mr.MediaRefs(env, b.Data)...)
		}
	}
}

// PlainText menggabungkan teks polos semua blok (untuk excerpt dan pencarian).
func (r *Registry) PlainText(doc *Document) string {
	env := &Env{Reg: r}
	var parts []string
	r.collectText(env, doc.Blocks, &parts)
	return strings.Join(parts, "\n")
}

// MediaIDs mengembalikan media_id unik yang dipakai dokumen, agar pemanggil
// memuat semuanya dalam satu query lalu memberikan MapResolver ke Render.
func (r *Registry) MediaIDs(doc *Document) []string {
	env := &Env{Reg: r}
	var all []string
	r.collectMedia(env, doc.Blocks, &all)
	seen := make(map[string]struct{}, len(all))
	out := make([]string, 0, len(all))
	for _, id := range all {
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

// Excerpt memotong teks pada batas kata, maksimal max karakter.
func Excerpt(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	cut := string([]rune(text)[:max])
	if i := strings.LastIndex(cut, " "); i > max/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " .,;:!-") + "…"
}

// WordCount menghitung kata (untuk perkiraan waktu baca).
func WordCount(text string) int { return len(strings.Fields(text)) }
