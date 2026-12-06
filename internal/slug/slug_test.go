package slug

import (
	"context"
	"errors"
	"testing"
)

func TestMake(t *testing.T) {
	cases := map[string]string{
		"Halo Dunia! Café 2026":  "halo-dunia-cafe-2026",
		"  --Spasi   banyak--  ": "spasi-banyak",
		"日本語":                    "",
		"A/B & C":                "a-b-c",
	}
	for in, want := range cases {
		if got := Make(in); got != want {
			t.Errorf("Make(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUnique(t *testing.T) {
	used := map[string]bool{"halo": true, "halo-2": true}
	taken := func(_ context.Context, s string) (bool, error) { return used[s], nil }

	got, err := Unique(context.Background(), "halo", taken)
	if err != nil || got != "halo-3" {
		t.Fatalf("Unique = %q, %v", got, err)
	}
	if got, _ := Unique(context.Background(), "", taken); got != "item" {
		t.Fatalf("basis kosong harus 'item', dapat %q", got)
	}
	_, err = Unique(context.Background(), "x", func(context.Context, string) (bool, error) { return true, nil })
	if !errors.Is(err, ErrNoUniqueSlug) {
		t.Fatalf("harus ErrNoUniqueSlug, dapat %v", err)
	}
}
