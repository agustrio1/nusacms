package posts

import (
	"errors"
	"testing"
	"time"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to Status
		want     bool
	}{
		{StatusDraft, StatusPublished, true},
		{StatusDraft, StatusPending, true},
		{StatusPending, StatusDraft, true},
		{StatusScheduled, StatusScheduled, true},
		{StatusPublished, StatusArchived, true},
		{StatusArchived, StatusPublished, true},
		{StatusPublished, StatusPending, false},
		{StatusPublished, StatusScheduled, false},
		{StatusTrashed, StatusDraft, false},
		{StatusDraft, StatusArchived, false},
	}
	for _, c := range cases {
		if got := CanTransition(c.from, c.to); got != c.want {
			t.Errorf("CanTransition(%s,%s) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}

func TestPlanPublish(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	past := now.Add(-48 * time.Hour)
	future := now.Add(2 * time.Hour)

	st, pub, err := planPublish(StatusPublished, nil, nil, now)
	if err != nil || st != StatusPublished || !pub.Equal(now) {
		t.Fatalf("terbit sekarang: %v %v %v", st, pub, err)
	}
	if _, pub, _ := planPublish(StatusPublished, &past, nil, now); !pub.Equal(past) {
		t.Fatalf("tanggal terbit lama harus dipertahankan: %v", pub)
	}
	if _, pub, _ := planPublish(StatusPublished, &future, nil, now); !pub.Equal(now) {
		t.Fatalf("tanggal jadwal lama harus diganti sekarang: %v", pub)
	}
	if st, pub, err := planPublish(StatusPublished, nil, &future, now); err != nil || st != StatusScheduled || !pub.Equal(future) {
		t.Fatalf("published + masa depan harus scheduled: %v %v %v", st, pub, err)
	}
	if st, pub, err := planPublish(StatusPublished, nil, &past, now); err != nil || st != StatusPublished || !pub.Equal(past) {
		t.Fatalf("tanggal mundur: %v %v %v", st, pub, err)
	}

	if st, pub, err := planPublish(StatusScheduled, nil, &future, now); err != nil || st != StatusScheduled || !pub.Equal(future) {
		t.Fatalf("jadwal valid: %v %v %v", st, pub, err)
	}
	for name, req := range map[string]*time.Time{
		"nil":          nil,
		"lampau":       &past,
		"terlalu jauh": func() *time.Time { t := now.Add(6 * 366 * 24 * time.Hour); return &t }(),
	} {
		if _, _, err := planPublish(StatusScheduled, nil, req, now); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("jadwal %s harus ditolak, dapat %v", name, err)
		}
	}

	if st, pub, err := planPublish(StatusDraft, &past, nil, now); err != nil || st != StatusDraft || !pub.Equal(past) {
		t.Fatalf("target lain tidak mengubah published_at: %v %v %v", st, pub, err)
	}
}
