package dashboard

import "testing"

func TestParseRange(t *testing.T) {
	tests := map[string]Range{
		"7d":    Range7d,
		"30d":   Range30d,
		"90d":   Range90d,
		"":      Range30d,
		"1y":    Range30d,
		"7d; x": Range30d,
	}
	for in, want := range tests {
		if got := ParseRange(in); got != want {
			t.Errorf("ParseRange(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRangeDays(t *testing.T) {
	if Range7d.Days() != 7 || Range30d.Days() != 30 || Range90d.Days() != 90 {
		t.Fatal("unexpected Days values")
	}
}

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"Halo Dunia":           "halo-dunia",
		"  Tes -- Slug!!  ":    "tes-slug",
		"Café 2026":            "caf-2026",
		"!!!":                  "draf",
		"":                     "draf",
		"A  B   C":             "a-b-c",
	}
	for in, want := range tests {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}

	long := slugify("kata " + string(make([]byte, 0)) + "panjang-sekali-panjang-sekali-panjang-sekali-panjang-sekali-panjang-sekali-panjang-sekali")
	if len(long) > 80 || long == "" || long[len(long)-1] == '-' {
		t.Errorf("long slug not capped cleanly: %q (%d)", long, len(long))
	}
}

func TestValidateDraft(t *testing.T) {
	if errs := ValidateDraft("Judul", "catatan"); len(errs) != 0 {
		t.Fatalf("expected valid, got %v", errs)
	}
	if errs := ValidateDraft("", ""); errs["title"] == "" {
		t.Fatal("empty title should be rejected")
	}
	longNote := make([]rune, MaxDraftNote+1)
	for i := range longNote {
		longNote[i] = 'a'
	}
	if errs := ValidateDraft("Judul", string(longNote)); errs["note"] == "" {
		t.Fatal("too long note should be rejected")
	}
}