package middleware

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	l := NewRateLimiter(2, time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }

	for i := 0; i < 2; i++ {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("hit %d harus diizinkan", i+1)
		}
	}
	if ok, retry := l.Allow("a"); ok || retry <= 0 {
		t.Fatal("hit ke-3 harus ditolak dengan retry > 0")
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("key lain tidak boleh ikut terbatas")
	}

	now = now.Add(61 * time.Second)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("setelah window lewat harus diizinkan lagi")
	}
}
