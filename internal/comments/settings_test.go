package comments

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSettingsValidate(t *testing.T) {
	if err := DefaultSettings().Validate(); err != nil {
		t.Fatalf("default harus valid: %v", err)
	}
	bad := []Settings{
		{Approval: "ngawur", MaxDepth: 3},
		{Approval: ApprovalManual, MaxDepth: -1},
		{Approval: ApprovalManual, MaxDepth: AbsoluteMaxDepth + 1},
	}
	for _, s := range bad {
		if err := s.Validate(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%+v harus ditolak (err=%v)", s, err)
		}
	}
}

type countStore struct {
	loads int
	s     Settings
}

func (c *countStore) LoadSettings(context.Context) (Settings, error) { c.loads++; return c.s, nil }
func (c *countStore) SaveSettings(_ context.Context, s Settings) error {
	c.s = s
	return nil
}

func TestSettingsProviderCache(t *testing.T) {
	ctx := context.Background()
	cs := &countStore{s: Settings{AllowGuests: false, Approval: ApprovalManual, MaxDepth: 2}}
	p := NewSettingsProvider(cs)
	clock := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return clock }

	if got := p.Get(ctx); got.MaxDepth != 2 || cs.loads != 1 {
		t.Fatalf("muat pertama: %+v loads=%d", got, cs.loads)
	}
	p.Get(ctx)
	if cs.loads != 1 {
		t.Fatalf("harus dari cache, loads=%d", cs.loads)
	}
	clock = clock.Add(time.Minute)
	p.Get(ctx)
	if cs.loads != 2 {
		t.Fatalf("cache kedaluwarsa harus memuat ulang, loads=%d", cs.loads)
	}

	if err := p.Save(ctx, Settings{Approval: "ngawur", MaxDepth: 1}); err == nil {
		t.Fatal("simpan tidak valid harus ditolak")
	}
	ok := Settings{AllowGuests: true, Approval: ApprovalPrevious, MaxDepth: 5, NotifyAuthor: true}
	if err := p.Save(ctx, ok); err != nil {
		t.Fatal(err)
	}
	if p.Current() != ok || p.Get(ctx) != ok {
		t.Fatal("cache harus langsung berisi nilai yang disimpan")
	}
}
