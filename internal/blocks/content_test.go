package blocks

import (
	"errors"
	"strings"
	"testing"
)

func TestContentArray(t *testing.T) {
	r := DefaultRegistry()

	doc, err := r.NormalizeContent([]byte(`[{"type":"paragraph","data":{"text":"a"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := doc.ContentJSON()
	if err != nil || !strings.HasPrefix(string(b), "[") {
		t.Fatalf("ContentJSON harus array: %s %v", b, err)
	}

	empty, err := r.NormalizeContent([]byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := empty.ContentJSON(); string(b) != "[]" {
		t.Fatalf("dokumen kosong harus [], dapat %s", b)
	}

	if _, err := r.NormalizeContent([]byte(`{"blocks":[]}`)); err != nil {
		t.Fatalf("bentuk objek editor harus diterima: %v", err)
	}

	var ve *ValidationError
	if _, err := r.NormalizeContent([]byte(`"bukan array"`)); !errors.As(err, &ve) {
		t.Fatalf("string harus ditolak, dapat %v", err)
	}
}
