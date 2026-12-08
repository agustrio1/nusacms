package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalStorageRoundTrip(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := NewLocalStorage(root, "/uploads/")
	if err != nil {
		t.Fatal(err)
	}
	key, _ := NewKey(time.Now(), ".png")
	data := pngBytes(t, 2, 2)

	n, err := s.Save(ctx, key, bytes.NewReader(data))
	if err != nil || n != int64(len(data)) {
		t.Fatalf("Save: n=%d err=%v", n, err)
	}
	if got := s.URL(key); got != "/uploads/"+key {
		t.Fatalf("URL = %q", got)
	}

	rc, err := s.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	back, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(back, data) {
		t.Fatal("isi berbeda setelah dibaca ulang")
	}

	// Tidak ada file sementara yang tertinggal.
	entries, _ := os.ReadDir(filepath.Dir(filepath.Join(root, filepath.FromSlash(key))))
	if len(entries) != 1 {
		t.Fatalf("diharapkan 1 file, ada %d", len(entries))
	}

	if err := s.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("hapus ulang tidak boleh error: %v", err)
	}
	if _, err := s.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("galat = %v", err)
	}
}

func TestLocalStorageRejectsBadKeys(t *testing.T) {
	ctx := context.Background()
	s, _ := NewLocalStorage(t.TempDir(), "/uploads")
	for _, k := range []string{"../evil.png", "2026/12/../../x.png", "/abs.png", "a.php"} {
		if _, err := s.Save(ctx, k, bytes.NewReader([]byte("x"))); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Save(%q) galat = %v", k, err)
		}
		if _, err := s.Open(ctx, k); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Open(%q) galat = %v", k, err)
		}
		if err := s.Delete(ctx, k); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Delete(%q) galat = %v", k, err)
		}
	}
}

func TestHandler(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, _ := NewLocalStorage(root, "/uploads")
	key, _ := NewKey(time.Now(), ".png")
	if _, err := s.Save(ctx, key, bytes.NewReader(pngBytes(t, 2, 2))); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/"+key, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "image/png" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("header keamanan kurang: %v", rec.Header())
	}

	for _, p := range []string{
		"/uploads/", "/uploads/2026", "/uploads/../x", "/uploads/" + key + "x",
		"/uploads/2026/12/" + "0123456789abcdef0123456789abcdef.png", // tidak ada
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, ingin 404", p, rec.Code)
		}
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/uploads/"+key, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d", rec.Code)
	}
}
