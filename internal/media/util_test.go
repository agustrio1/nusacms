package media

import (
	"errors"
	"strings"
	"testing"
)

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`50%_a\b`); got != `50\%\_a\\b` {
		t.Fatalf("escapeLike = %q", got)
	}
}

func TestNormUUID(t *testing.T) {
	good := "0123456789ABCDEF0123456789abcdef"
	if _, ok := normUUID(good); ok {
		t.Fatal("UUID tanpa tanda hubung harus ditolak")
	}
	id, ok := normUUID(" 01234567-89AB-CDEF-0123-456789ABCDEF ")
	if !ok || id != "01234567-89ab-cdef-0123-456789abcdef" {
		t.Fatalf("normUUID = %q, %v", id, ok)
	}
}

func TestCleanLine(t *testing.T) {
	if got, err := cleanLine("  a   b \n c ", 20, "x"); err != nil || got != "a b c" {
		t.Fatalf("cleanLine = %q, %v", got, err)
	}
	if _, err := cleanLine("a\x00b", 20, "x"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("karakter kontrol harus ditolak: %v", err)
	}
	if _, err := cleanLine("a\u202eb", 20, "x"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("karakter bidi harus ditolak: %v", err)
	}
	if _, err := cleanLine(strings.Repeat("x", 21), 20, "x"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("terlalu panjang harus ditolak: %v", err)
	}
}

func TestCleanText(t *testing.T) {
	got, err := cleanText("a\r\nb\n", 20, "x")
	if err != nil || got != "a\nb" {
		t.Fatalf("cleanText = %q, %v", got, err)
	}
	if _, err := cleanText("a\x07b", 20, "x"); err == nil {
		t.Fatal("karakter kontrol selain baris baru harus ditolak")
	}
}

func TestCheckFolderParent(t *testing.T) {
	a := Folder{ID: "a"}
	b := Folder{ID: "b", ParentID: "a"}
	c := Folder{ID: "c", ParentID: "b"}
	all := []Folder{a, b, c}

	if err := checkFolderParent("", all); err != nil {
		t.Fatalf("tingkat atas harus lolos: %v", err)
	}
	if err := checkFolderParent("a", all); err != nil {
		t.Fatalf("tingkat 2 harus lolos: %v", err)
	}
	if err := checkFolderParent("b", all); err != nil {
		t.Fatalf("tingkat 3 harus lolos: %v", err)
	}
	if err := checkFolderParent("c", all); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("tingkat 4 harus ditolak: %v", err)
	}
	if err := checkFolderParent("zzz", all); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("induk tidak ada harus ditolak: %v", err)
	}
}

func TestIsClientError(t *testing.T) {
	if !IsClientError(ErrTooLarge) || !IsClientError(invalidf("x")) {
		t.Fatal("galat input harus dikenali")
	}
	if IsClientError(errors.New("koneksi putus")) {
		t.Fatal("galat internal tidak boleh dianggap galat pengguna")
	}
}
