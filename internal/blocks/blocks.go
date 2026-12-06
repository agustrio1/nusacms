// Package blocks mendefinisikan model konten berbasis blok: validasi,
// sanitasi, dan render ke HTML. Klien tidak pernah dipercaya: semua data
// blok dinormalisasi di server sebelum disimpan.
package blocks

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
)

const (
	CurrentVersion = 1
	MaxDocBytes    = 1 << 20 // 1 MiB
	MaxBlocks      = 500
	// MaxDepth: 0 = tingkat atas, 1 = isi kolom. Kolom tidak boleh bersarang.
	MaxDepth = 2
)

var (
	typeNameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,30}(/[a-z][a-z0-9_-]{0,30})?$`)
	idRe       = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
)

// Block adalah satu blok. Data berbentuk JSON sesuai tipenya.
type Block struct {
	ID   string          `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// Document adalah isi sebuah artikel atau halaman.
type Document struct {
	Version int     `json:"version"`
	Blocks  []Block `json:"blocks"`
}

// JSON menghasilkan JSON kanonik untuk disimpan ke kolom JSONB.
func (d *Document) JSON() ([]byte, error) {
	b, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if len(b) > MaxDocBytes {
		return nil, invalidf("konten terlalu besar (maksimal %d KB)", MaxDocBytes/1024)
	}
	return b, nil
}

// ValidationError berisi pesan yang aman ditampilkan ke pengguna.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalidf(format string, a ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, a...)}
}

// MediaInfo adalah hasil penyelesaian media_id menjadi URL (dipercaya: dibuat server).
type MediaInfo struct {
	URL    string
	Width  int
	Height int
}

// MediaResolver menyelesaikan media_id saat render.
type MediaResolver interface {
	ResolveMedia(id string) (MediaInfo, bool)
}

// MapResolver adalah MediaResolver sederhana berbasis map (hasil muat sekali jalan).
type MapResolver map[string]MediaInfo

func (m MapResolver) ResolveMedia(id string) (MediaInfo, bool) {
	v, ok := m[id]
	return v, ok
}

// BlockType adalah satu tipe blok. Plugin mendaftarkan tipe baru lewat Registry.Register.
type BlockType interface {
	Name() string
	// Normalize memvalidasi dan membersihkan data; mengembalikan data kanonik.
	Normalize(env *Env, data json.RawMessage) (json.RawMessage, error)
	// Render menulis HTML dari data yang sudah dinormalisasi.
	Render(env *Env, w *strings.Builder, data json.RawMessage) error
}

// TextExtractor opsional: mengambil teks polos blok (excerpt, pencarian).
type TextExtractor interface {
	Text(env *Env, data json.RawMessage) string
}

// MediaReferencer opsional: daftar media_id yang dipakai blok.
type MediaReferencer interface {
	MediaRefs(env *Env, data json.RawMessage) []string
}

// Func adalah BlockType berbasis fungsi, memudahkan pendaftaran tipe baru.
type Func struct {
	TypeName    string
	NormalizeFn func(*Env, json.RawMessage) (json.RawMessage, error)
	RenderFn    func(*Env, *strings.Builder, json.RawMessage) error
	TextFn      func(*Env, json.RawMessage) string
	MediaFn     func(*Env, json.RawMessage) []string
}

func (f Func) Name() string { return f.TypeName }

func (f Func) Normalize(e *Env, d json.RawMessage) (json.RawMessage, error) {
	return f.NormalizeFn(e, d)
}

func (f Func) Render(e *Env, w *strings.Builder, d json.RawMessage) error {
	return f.RenderFn(e, w, d)
}

func (f Func) Text(e *Env, d json.RawMessage) string {
	if f.TextFn == nil {
		return ""
	}
	return f.TextFn(e, d)
}

func (f Func) MediaRefs(e *Env, d json.RawMessage) []string {
	if f.MediaFn == nil {
		return nil
	}
	return f.MediaFn(e, d)
}

// Registry menyimpan tipe blok dan kebijakan sanitasi.
type Registry struct {
	types  map[string]BlockType
	inline *bluemonday.Policy // HTML inline terbatas
	rich   *bluemonday.Policy // blok HTML bebas (UGC)
	strict *bluemonday.Policy // membuang semua tag (teks polos)
}

func NewRegistry() *Registry {
	return &Registry{
		types:  make(map[string]BlockType),
		inline: newInlinePolicy(),
		rich:   bluemonday.UGCPolicy(),
		strict: bluemonday.StrictPolicy(),
	}
}

// DefaultRegistry berisi 13 tipe blok bawaan.
func DefaultRegistry() *Registry {
	r := NewRegistry()
	for _, t := range builtinTypes() {
		if err := r.Register(t); err != nil {
			panic(err) // bug pemrograman: nama tipe bawaan tidak valid
		}
	}
	return r
}

// Register menambahkan tipe blok. Nama boleh berprefiks plugin: "seo-toolkit/faq".
func (r *Registry) Register(t BlockType) error {
	name := t.Name()
	if !typeNameRe.MatchString(name) {
		return fmt.Errorf("blocks: invalid type name %q", name)
	}
	if f, ok := t.(Func); ok && (f.NormalizeFn == nil || f.RenderFn == nil) {
		return fmt.Errorf("blocks: type %q needs NormalizeFn and RenderFn", name)
	}
	if _, dup := r.types[name]; dup {
		return fmt.Errorf("blocks: type %q already registered", name)
	}
	r.types[name] = t
	return nil
}

func newInlinePolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("strong", "em", "b", "i", "u", "s", "code", "br", "sub", "sup", "mark")
	p.AllowAttrs("href").OnElements("a")
	p.AllowStandardURLs()
	p.AllowRelativeURLs(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	p.RequireNoFollowOnFullyQualifiedLinks(true)
	return p
}

// Env membawa keadaan selama normalisasi atau render satu dokumen.
type Env struct {
	Reg   *Registry
	Depth int
	Media MediaResolver // hanya dipakai saat render
	Errs  []error       // masalah render per blok

	seen  map[string]struct{}
	count int
}

// Parse membaca JSON dokumen (dari klien atau database) tanpa membersihkannya.
func Parse(raw []byte) (*Document, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return &Document{Version: CurrentVersion}, nil
	}
	if len(raw) > MaxDocBytes {
		return nil, invalidf("konten terlalu besar (maksimal %d KB)", MaxDocBytes/1024)
	}
	var doc Document
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, invalidf("format konten tidak valid")
	}
	if doc.Version != 0 && doc.Version != CurrentVersion {
		return nil, invalidf("versi konten %d tidak didukung", doc.Version)
	}
	return &doc, nil
}

// Normalize mem-parse, memvalidasi, dan membersihkan dokumen dari klien.
// Hasilnya aman disimpan; kesalahan bertipe *ValidationError.
func (r *Registry) Normalize(raw []byte) (*Document, error) {
	doc, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	env := &Env{Reg: r, seen: make(map[string]struct{})}
	blocks, err := r.normalizeBlocks(env, doc.Blocks, "blocks")
	if err != nil {
		return nil, err
	}
	return &Document{Version: CurrentVersion, Blocks: blocks}, nil
}

func (r *Registry) normalizeBlocks(env *Env, in []Block, path string) ([]Block, error) {
	out := make([]Block, 0, len(in))
	for i, b := range in {
		env.count++
		if env.count > MaxBlocks {
			return nil, invalidf("terlalu banyak blok (maksimal %d)", MaxBlocks)
		}
		where := fmt.Sprintf("%s[%d]", path, i)
		t, ok := r.types[b.Type]
		if !ok {
			return nil, invalidf("%s: tipe blok %q tidak dikenal", where, truncate(b.Type, 40))
		}
		data, err := t.Normalize(env, b.Data)
		if err != nil {
			var ve *ValidationError
			if errors.As(err, &ve) {
				return nil, invalidf("%s (%s): %s", where, b.Type, ve.Msg)
			}
			return nil, err
		}
		out = append(out, Block{ID: env.uniqueID(b.ID), Type: b.Type, Data: data})
	}
	return out, nil
}

// Render menghasilkan HTML. Blok yang gagal dilewati dan dilaporkan di error
// gabungan; HTML tetap berisi blok yang berhasil, jadi halaman tetap tampil.
func (r *Registry) Render(doc *Document, media MediaResolver) (template.HTML, error) {
	env := &Env{Reg: r, Media: media}
	var b strings.Builder
	r.renderBlocks(env, &b, doc.Blocks)
	// Satu-satunya tempat HTML dipercaya: isinya sudah lewat sanitasi/escape di atas.
	return template.HTML(b.String()), errors.Join(env.Errs...)
}

func (r *Registry) renderBlocks(env *Env, w *strings.Builder, blocks []Block) {
	for _, b := range blocks {
		t, ok := r.types[b.Type]
		if !ok {
			continue // tipe dari plugin yang dinonaktifkan
		}
		var tmp strings.Builder
		if err := t.Render(env, &tmp, b.Data); err != nil {
			env.Errs = append(env.Errs, fmt.Errorf("block %s (%s): %w", b.ID, b.Type, err))
			continue
		}
		w.WriteString(tmp.String())
	}
}

// --- ID blok ---

func (e *Env) uniqueID(id string) string {
	if e.seen == nil {
		e.seen = make(map[string]struct{})
	}
	if !idRe.MatchString(id) {
		id = newID()
	}
	for {
		if _, dup := e.seen[id]; !dup {
			break
		}
		id = newID()
	}
	e.seen[id] = struct{}{}
	return id
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b) // Go 1.24+: tidak pernah mengembalikan error
	return base64.RawURLEncoding.EncodeToString(b)
}

// --- pembantu validasi ---

func decode(data json.RawMessage, v any) error {
	if len(bytes.TrimSpace(data)) == 0 || string(bytes.TrimSpace(data)) == "null" {
		data = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return invalidf("data blok tidak valid")
	}
	return nil
}

func marshal(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func enum(v, field, def string, allowed ...string) (string, error) {
	if v == "" {
		return def, nil
	}
	for _, a := range allowed {
		if v == a {
			return v, nil
		}
	}
	return "", invalidf("%s tidak valid", field)
}

func isBidi(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}

// clean membuang karakter kontrol dan kontrol arah teks (bidi). Baris baru
// dan tab dipertahankan hanya jika keepNL.
func clean(s string, keepNL bool) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\r':
		case r == '\n' || r == '\t':
			if keepNL {
				b.WriteRune(r)
			} else {
				b.WriteRune(' ')
			}
		case unicode.IsControl(r) || isBidi(r):
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// line: teks satu baris, dipangkas, dibatasi panjang.
func line(s string, max int) (string, error) {
	out := strings.TrimSpace(clean(s, false))
	if utf8.RuneCountInString(out) > max {
		return "", invalidf("teks terlalu panjang (maksimal %d karakter)", max)
	}
	return out, nil
}

// multiline: teks banyak baris apa adanya (untuk kode).
func multiline(s string, max int) (string, error) {
	out := clean(s, true)
	if utf8.RuneCountInString(out) > max {
		return "", invalidf("teks terlalu panjang (maksimal %d karakter)", max)
	}
	return out, nil
}

// inline: HTML inline terbatas, disanitasi.
func (e *Env) inline(s string, max int) (string, error) {
	s = clean(s, true)
	if utf8.RuneCountInString(s) > max {
		return "", invalidf("teks terlalu panjang (maksimal %d karakter)", max)
	}
	return strings.TrimSpace(e.Reg.inline.Sanitize(s)), nil
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
