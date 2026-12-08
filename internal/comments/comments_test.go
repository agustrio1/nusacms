package comments

import (
	"errors"
	"strings"
	"testing"
)

func TestCanMove(t *testing.T) {
	ok := [][2]Status{
		{StatusPending, StatusApproved}, {StatusPending, StatusSpam}, {StatusPending, StatusTrashed},
		{StatusApproved, StatusPending}, {StatusApproved, StatusSpam}, {StatusApproved, StatusTrashed},
		{StatusSpam, StatusPending}, {StatusSpam, StatusApproved}, {StatusSpam, StatusTrashed},
	}
	for _, c := range ok {
		if !canMove(c[0], c[1]) {
			t.Errorf("%s -> %s harus boleh", c[0], c[1])
		}
	}
	bad := [][2]Status{
		{StatusPending, StatusPending}, {StatusTrashed, StatusApproved},
		{StatusTrashed, StatusPending}, {StatusApproved, "ngawur"}, {"ngawur", StatusPending},
	}
	for _, c := range bad {
		if canMove(c[0], c[1]) {
			t.Errorf("%s -> %s harus ditolak", c[0], c[1])
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got, err := normalizeEmail(" Budi@Contoh.ID "); err != nil || got != "budi@contoh.id" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "tanpa-at", "a b@c.id", "Budi <b@c.id>", "<b@c.id>", `"x"@c.id`, strings.Repeat("a", 250) + "@c.id"} {
		if _, err := normalizeEmail(bad); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%q harus ditolak (err=%v)", bad, err)
		}
	}
}

func TestCleanURL(t *testing.T) {
	for _, good := range []string{"", "https://contoh.id", "http://a.b/c?d=1"} {
		if _, err := cleanURL(good); err != nil {
			t.Errorf("%q harus lolos: %v", good, err)
		}
	}
	for _, bad := range []string{"javascript:alert(1)", "ftp://x.y", "//x.y", "https://", "https://a b.id", "contoh.id"} {
		if _, err := cleanURL(bad); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%q harus ditolak (err=%v)", bad, err)
		}
	}
}

func TestCleanContent(t *testing.T) {
	got, err := cleanContent("  halo\r\n\n\n\n\ndunia  ")
	if err != nil || got != "halo\n\ndunia" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "   ", "a\x00b", "a\u202eb", strings.Repeat("x", MaxContent+1)} {
		if _, err := cleanContent(bad); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%q harus ditolak (err=%v)", bad, err)
		}
	}
}

func TestCleanIP(t *testing.T) {
	cases := map[string]string{
		"203.0.113.9":        "203.0.113.9",
		" 2001:db8::1 ":      "2001:db8::1",
		"::ffff:203.0.113.9": "203.0.113.9",
		"bukan-ip":           "",
		"":                   "",
	}
	for in, want := range cases {
		if got := cleanIP(in); got != want {
			t.Errorf("cleanIP(%q) = %q, ingin %q", in, got, want)
		}
	}
}

func TestCleanUserAgent(t *testing.T) {
	if got := cleanUserAgent("Mozilla\x00/5.0\n"); got != "Mozilla/5.0" {
		t.Fatalf("got %q", got)
	}
	if n := len([]rune(cleanUserAgent(strings.Repeat("a", 1000)))); n != MaxUserAgentLen {
		t.Fatalf("panjang = %d", n)
	}
}

func TestNewServiceDepth(t *testing.T) {
	if NewService(nil, nil, -1).MaxDepth() != DefaultMaxDepth {
		t.Error("negatif harus jadi default")
	}
	if NewService(nil, nil, 99).MaxDepth() != DefaultMaxDepth {
		t.Error("terlalu besar harus jadi default")
	}
	if NewService(nil, nil, 0).MaxDepth() != 0 || NewService(nil, nil, 10).MaxDepth() != 10 {
		t.Error("0 dan 10 harus diterima")
	}
}

func TestStatusValid(t *testing.T) {
	if !StatusSpam.Valid() || Status("trash").Valid() || Status("").Valid() {
		t.Fatal("Status.Valid salah (nama di database: trashed)")
	}
}

func TestIsClientError(t *testing.T) {
	if !IsClientError(invalidf("x")) || !IsClientError(ErrClosed) || IsClientError(errors.New("koneksi putus")) {
		t.Fatal("IsClientError salah")
	}
}
