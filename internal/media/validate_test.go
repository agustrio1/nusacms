package media

import (
	"bytes"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 5, 4)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gifBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gif.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInspectAccepts(t *testing.T) {
	cases := []struct {
		name, file, mime, ext string
		data                  []byte
		w, h                  int
	}{
		{"png", "Foto Liburan.PNG", "image/png", ".png", pngBytes(t, 7, 3), 7, 3},
		{"jpeg", "a.jpg", "image/jpeg", ".jpg", jpegBytes(t), 5, 4},
		{"jpeg ext panjang", "a.jpeg", "image/jpeg", ".jpg", jpegBytes(t), 5, 4},
		{"gif", `C:\x\anim.gif`, "image/gif", ".gif", gifBytes(t), 3, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u, err := Inspect(bytes.NewReader(c.data), c.file, 0)
			if err != nil {
				t.Fatal(err)
			}
			if u.MIME != c.mime || u.Ext != c.ext || u.Width != c.w || u.Height != c.h {
				t.Fatalf("hasil tak sesuai: %+v", u)
			}
			if len(u.SHA256) != 64 {
				t.Fatalf("sha256 salah: %q", u.SHA256)
			}
		})
	}
}

func TestInspectRejects(t *testing.T) {
	good := pngBytes(t, 4, 4)
	cases := []struct {
		name, file string
		data       []byte
		max        int64
		want       error
	}{
		{"ekstensi tak diizinkan", "a.svg", []byte("<svg onload=alert(1)/>"), 0, ErrUnsupportedType},
		{"tanpa ekstensi", "a", good, 0, ErrUnsupportedType},
		{"html menyamar", "a.jpg", []byte("<html><script>alert(1)</script></html>"), 0, ErrUnsupportedType},
		{"teks menyamar png", "a.png", []byte("bukan gambar"), 0, ErrUnsupportedType},
		{"png bernama jpg", "a.jpg", good, 0, ErrTypeMismatch},
		{"rusak", "a.png", good[:12], 0, ErrInvalidImage},
		{"kosong", "a.png", nil, 0, ErrInvalidImage},
		{"terlalu besar", "a.png", good, 10, ErrTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Inspect(bytes.NewReader(c.data), c.file, c.max)
			if !errors.Is(err, c.want) {
				t.Fatalf("galat = %v, ingin %v", err, c.want)
			}
		})
	}
}

func TestDisplayName(t *testing.T) {
	cases := map[string]string{
		"Foto  Liburan.jpg":     "Foto Liburan",
		`C:\Users\x\kucing.png`: "kucing",
		"../../etc/passwd.png":  "passwd",
		"":                      "media",
		".png":                  "media",
		"a\x00b.png":            "ab",
	}
	for in, want := range cases {
		if got := DisplayName(in); got != want {
			t.Errorf("DisplayName(%q) = %q, ingin %q", in, got, want)
		}
	}
	if n := len([]rune(DisplayName(strings.Repeat("x", 500) + ".png"))); n != 200 {
		t.Errorf("panjang = %d, ingin 200", n)
	}
}

func TestKeys(t *testing.T) {
	k, err := NewKey(time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC), ".JPG")
	if err != nil {
		t.Fatal(err)
	}
	if !ValidKey(k) || !strings.HasPrefix(k, "2026/12/") || !strings.HasSuffix(k, ".jpg") {
		t.Fatalf("kunci tak valid: %q", k)
	}
	k2, _ := NewKey(time.Now(), ".jpg")
	if k == k2 {
		t.Fatal("kunci harus acak")
	}
	if _, err := NewKey(time.Now(), ".php"); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("galat = %v", err)
	}
	for _, bad := range []string{
		"", "../x.jpg", "2026/12/../../etc/passwd", "/etc/passwd",
		"2026/12/abc.jpg", "2026/12/" + strings.Repeat("a", 32) + ".php",
		"2026/12/" + strings.Repeat("A", 32) + ".jpg",
	} {
		if ValidKey(bad) {
			t.Errorf("kunci %q seharusnya ditolak", bad)
		}
	}
}
