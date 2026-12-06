package blocks

import (
	"errors"
	"strings"
	"testing"
)

func norm(t *testing.T, js string) (*Registry, *Document, error) {
	t.Helper()
	r := DefaultRegistry()
	doc, err := r.Normalize([]byte(js))
	return r, doc, err
}

func render(t *testing.T, r *Registry, doc *Document, m MediaResolver) string {
	t.Helper()
	out, err := r.Render(doc, m)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return string(out)
}

func TestParagraphSanitized(t *testing.T) {
	r, doc, err := norm(t, `{"blocks":[{"id":"a","type":"paragraph","data":{"text":"Halo <script>alert(1)</script><b onclick=\"x()\">tebal</b> <a href=\"javascript:alert(1)\">x</a>"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	out := render(t, r, doc, nil)
	for _, bad := range []string{"<script", "onclick", "javascript:"} {
		if strings.Contains(out, bad) {
			t.Fatalf("keluaran masih memuat %q: %s", bad, out)
		}
	}
	if !strings.Contains(out, "<b>tebal</b>") {
		t.Fatalf("format inline yang diizinkan harus tetap ada: %s", out)
	}
}

func TestUnknownTypeAndField(t *testing.T) {
	var ve *ValidationError
	if _, _, err := norm(t, `{"blocks":[{"type":"evil","data":{}}]}`); !errors.As(err, &ve) {
		t.Fatalf("tipe tak dikenal harus ValidationError, dapat %v", err)
	}
	if _, _, err := norm(t, `{"blocks":[{"type":"paragraph","data":{"text":"a","onclick":"x"}}]}`); !errors.As(err, &ve) {
		t.Fatalf("field tak dikenal harus ditolak, dapat %v", err)
	}
	if _, _, err := norm(t, `bukan json`); !errors.As(err, &ve) {
		t.Fatalf("JSON rusak harus ValidationError, dapat %v", err)
	}
}

func TestHeadingLevel(t *testing.T) {
	var ve *ValidationError
	if _, _, err := norm(t, `{"blocks":[{"type":"heading","data":{"level":7,"text":"x"}}]}`); !errors.As(err, &ve) {
		t.Fatal("level 7 harus ditolak")
	}
	_, doc, err := norm(t, `{"blocks":[{"type":"heading","data":{"text":"x"}}]}`)
	if err != nil || !strings.Contains(string(doc.Blocks[0].Data), `"level":2`) {
		t.Fatalf("level default harus 2: %v %s", err, doc.Blocks[0].Data)
	}
}

func TestButtonURL(t *testing.T) {
	var ve *ValidationError
	if _, _, err := norm(t, `{"blocks":[{"type":"button","data":{"text":"Klik","url":"javascript:alert(1)"}}]}`); !errors.As(err, &ve) {
		t.Fatal("javascript: harus ditolak")
	}
	if _, _, err := norm(t, `{"blocks":[{"type":"button","data":{"text":"Klik","url":"//evil.example"}}]}`); !errors.As(err, &ve) {
		t.Fatal("URL protocol-relative harus ditolak")
	}
	if _, _, err := norm(t, `{"blocks":[{"type":"button","data":{"text":"Klik","url":"/kontak"}}]}`); err != nil {
		t.Fatalf("path lokal harus diterima: %v", err)
	}
}

func TestVideoNormalization(t *testing.T) {
	r, doc, err := norm(t, `{"blocks":[{"type":"video","data":{"url":"https://youtu.be/dQw4w9WgXcQ"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	out := render(t, r, doc, nil)
	if !strings.Contains(out, "youtube-nocookie.com/embed/dQw4w9WgXcQ") || strings.Contains(out, "youtu.be") {
		t.Fatalf("iframe harus dibuat dari ID: %s", out)
	}
	var ve *ValidationError
	if _, _, err := norm(t, `{"blocks":[{"type":"video","data":{"url":"https://evil.example/watch?v=dQw4w9WgXcQ"}}]}`); !errors.As(err, &ve) {
		t.Fatal("host selain YouTube/Vimeo harus ditolak")
	}
}

func TestColumnsDepth(t *testing.T) {
	if _, _, err := norm(t, `{"blocks":[{"type":"columns","data":{"columns":[{"blocks":[{"type":"paragraph","data":{"text":"a"}}]},{"blocks":[]}]}}]}`); err != nil {
		t.Fatalf("kolom biasa harus diterima: %v", err)
	}
	var ve *ValidationError
	nested := `{"blocks":[{"type":"columns","data":{"columns":[{"blocks":[{"type":"columns","data":{"columns":[{"blocks":[]},{"blocks":[]}]}}]},{"blocks":[]}]}}]}`
	if _, _, err := norm(t, nested); !errors.As(err, &ve) {
		t.Fatal("kolom bersarang harus ditolak")
	}
}

func TestDuplicateIDsRegenerated(t *testing.T) {
	_, doc, err := norm(t, `{"blocks":[{"id":"x","type":"separator","data":{}},{"id":"x","type":"separator","data":{}},{"type":"separator","data":{}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, b := range doc.Blocks {
		if b.ID == "" || seen[b.ID] {
			t.Fatalf("ID harus unik dan tidak kosong: %+v", doc.Blocks)
		}
		seen[b.ID] = true
	}
}

func TestHTMLBlockSanitized(t *testing.T) {
	r, doc, err := norm(t, `{"blocks":[{"type":"html","data":{"html":"<p>ok</p><script>alert(1)</script><iframe src=\"https://evil.example\"></iframe>"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	out := render(t, r, doc, nil)
	if !strings.Contains(out, "<p>ok</p>") || strings.Contains(out, "<script") || strings.Contains(out, "<iframe") {
		t.Fatalf("HTML bebas harus disanitasi: %s", out)
	}
}

func TestImageRenderAndEscaping(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	r, doc, err := norm(t, `{"blocks":[{"type":"image","data":{"media_id":"`+id+`","alt":"\"><script>x</script>"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if ids := r.MediaIDs(doc); len(ids) != 1 || ids[0] != id {
		t.Fatalf("MediaIDs salah: %v", ids)
	}
	out := render(t, r, doc, MapResolver{id: {URL: "/uploads/a.jpg", Width: 800, Height: 600}})
	if !strings.Contains(out, `src="/uploads/a.jpg"`) || strings.Contains(out, `"><script>`) {
		t.Fatalf("gambar harus dirender dan atribut di-escape: %s", out)
	}
	if out := render(t, r, doc, nil); strings.TrimSpace(out) != "" {
		t.Fatalf("media tak terselesaikan harus dilewati, dapat %q", out)
	}
}

func TestPlainTextAndExcerpt(t *testing.T) {
	r, doc, err := norm(t, `{"blocks":[{"type":"paragraph","data":{"text":"<b>Halo</b> &amp; dunia"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.PlainText(doc); got != "Halo & dunia" {
		t.Fatalf("PlainText = %q", got)
	}
	if got := Excerpt("satu dua tiga empat lima", 12); got != "satu dua…" {
		t.Fatalf("Excerpt = %q", got)
	}
}
