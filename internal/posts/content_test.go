package posts

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"nusacms/internal/blocks"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func prep(raw string) (*prepared, error) {
	return prepareContent(context.Background(), discard, blocks.DefaultRegistry(), nil, []byte(raw))
}

func TestPrepareContent(t *testing.T) {
	p, err := prep(`{"blocks":[{"type":"paragraph","data":{"text":"Halo <strong>dunia</strong>"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count != 1 || !strings.HasPrefix(string(p.Blocks), "[") {
		t.Fatalf("blok harus berupa array: %s", p.Blocks)
	}
	if p.Text != "Halo dunia" || !strings.Contains(p.HTML, "nusa-paragraph") {
		t.Fatalf("teks/HTML salah: %q %q", p.Text, p.HTML)
	}

	p, err = prep(`{"blocks":[{"type":"paragraph","data":{"text":"a<script>alert(1)</script>"}}]}`)
	if err != nil || strings.Contains(p.HTML, "<script") {
		t.Fatalf("script harus dibuang: %v %q", err, p.HTML)
	}

	p, err = prep("")
	if err != nil || p.Count != 0 || string(p.Blocks) != "[]" {
		t.Fatalf("konten kosong harus []: %v %s", err, p.Blocks)
	}

	if _, err := prep(`{"blocks":[{"type":"evil","data":{}}]}`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("tipe tak dikenal harus ErrInvalidInput, dapat %v", err)
	}
}

func TestHasHTMLBlock(t *testing.T) {
	p, _ := prep(`{"blocks":[{"type":"paragraph","data":{"text":"a"}}]}`)
	if p.HasHTML {
		t.Fatal("paragraf bukan blok html")
	}
	p, err := prep(`{"blocks":[{"type":"html","data":{"html":"<p>x</p>"}}]}`)
	if err != nil || !p.HasHTML {
		t.Fatalf("blok html harus terdeteksi: %v", err)
	}
	nested := `{"blocks":[{"type":"columns","data":{"columns":[{"blocks":[{"type":"html","data":{"html":"<p>x</p>"}}]},{"blocks":[]}]}}]}`
	p, err = prep(nested)
	if err != nil || !p.HasHTML {
		t.Fatalf("blok html di dalam kolom harus terdeteksi: %v", err)
	}
}

func TestWrapBlocksRoundTrip(t *testing.T) {
	p, err := prep(`{"blocks":[{"type":"separator","data":{}},{"type":"paragraph","data":{"text":"x"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := blocks.DefaultRegistry().Normalize(wrapBlocks(p.Blocks))
	if err != nil || len(doc.Blocks) != 2 {
		t.Fatalf("round trip gagal: %v %+v", err, doc)
	}
	if _, err := blocks.DefaultRegistry().Normalize(wrapBlocks(nil)); err != nil {
		t.Fatalf("array kosong harus valid: %v", err)
	}
}

func TestMakeExcerpt(t *testing.T) {
	if got, err := makeExcerpt("  ringkasan   manual ", "isi"); err != nil || got != "ringkasan manual" {
		t.Fatalf("manual: %q %v", got, err)
	}
	long := strings.Repeat("kata ", 100)
	got, err := makeExcerpt("", long)
	if err != nil || got == "" || len([]rune(got)) > 201 {
		t.Fatalf("otomatis harus terpotong: %q %v", got, err)
	}
	if _, err := makeExcerpt(strings.Repeat("x", 501), ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("ringkasan >500 harus ditolak")
	}
}

func TestNormalizeCategories(t *testing.T) {
	a := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	b := "22222222-2222-2222-2222-222222222222"

	ids, primary, err := normalizeCategories([]string{a, b, strings.ToUpper(a), " "}, "")
	if err != nil || len(ids) != 2 || primary != a {
		t.Fatalf("dapat %v %q %v", ids, primary, err)
	}
	if _, p, err := normalizeCategories([]string{a, b}, b); err != nil || p != b {
		t.Fatalf("utama eksplisit: %q %v", p, err)
	}
	if _, _, err := normalizeCategories([]string{a}, b); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("utama di luar pilihan harus ditolak")
	}
	if _, _, err := normalizeCategories([]string{"x"}, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("id tidak valid harus ditolak")
	}
	many := make([]string, 11)
	for i := range many {
		many[i] = strings.Replace(a, "aaaaaaaa", strings.Repeat(string(rune('a'+i)), 8), 1)
	}
	if _, _, err := normalizeCategories(many, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("lebih dari 10 kategori harus ditolak")
	}
}

func TestCleanLineAndSEO(t *testing.T) {
	if got, err := cleanLine("  a   b \n c ", 20, "x"); err != nil || got != "a b c" {
		t.Fatalf("cleanLine = %q %v", got, err)
	}
	if _, err := cleanLine("a\x00b", 20, "x"); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("karakter kontrol harus ditolak")
	}
	if _, err := cleanLine(strings.Repeat("x", 21), 20, "x"); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("terlalu panjang harus ditolak")
	}
	if _, err := normalizeSEO(SEO{CanonicalURL: "javascript:alert(1)"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("canonical non-http harus ditolak")
	}
	if s, err := normalizeSEO(SEO{Title: " t ", CanonicalURL: "https://contoh.id/a"}); err != nil || s.Title != "t" {
		t.Fatalf("SEO valid: %+v %v", s, err)
	}
}
