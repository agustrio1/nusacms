package handlers

import (
	"testing"
	"time"

	"nusacms/internal/dashboard"
)

func TestFormatInt(t *testing.T) {
	tests := map[int64]string{
		0:        "0",
		999:      "999",
		1000:     "1.000",
		1234567:  "1.234.567",
		-1500:    "-1.500",
		10000000: "10.000.000",
	}
	for in, want := range tests {
		if got := formatInt(in); got != want {
			t.Errorf("formatInt(%d) = %q, want %q", in, got, want)
		}
	}
}

func samplePoints() []dashboard.DayPoint {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return []dashboard.DayPoint{
		{Day: base, Posts: 0, Comments: 1},
		{Day: base.AddDate(0, 0, 1), Posts: 2, Comments: 0},
		{Day: base.AddDate(0, 0, 2), Posts: 1, Comments: 0},
	}
}

func TestBuildChartEmpty(t *testing.T) {
	v := buildChart(nil, true, true, dashboard.Range7d)
	if !v.Empty {
		t.Fatal("expected empty chart")
	}

	zero := []dashboard.DayPoint{{Day: time.Now()}, {Day: time.Now()}}
	if v := buildChart(zero, true, true, dashboard.Range7d); !v.Empty {
		t.Fatal("all-zero data should be empty")
	}
}

func TestBuildChartBars(t *testing.T) {
	v := buildChart(samplePoints(), true, true, dashboard.Range7d)
	if v.Empty {
		t.Fatal("expected data")
	}
	// 2 hari dengan artikel + 1 hari dengan komentar = 3 batang.
	if len(v.Bars) != 3 {
		t.Fatalf("expected 3 bars, got %d", len(v.Bars))
	}
	if len(v.Grid) != 5 {
		t.Fatalf("expected 5 grid lines, got %d", len(v.Grid))
	}
	if len(v.XLabels) == 0 {
		t.Fatal("expected x labels")
	}
}

func TestBuildChartHidesUnauthorizedSeries(t *testing.T) {
	v := buildChart(samplePoints(), true, false, dashboard.Range7d)
	for _, b := range v.Bars {
		if b.Series != "posts" {
			t.Fatalf("comments bar leaked: %+v", b)
		}
	}
	if len(v.Bars) != 2 {
		t.Fatalf("expected 2 post bars, got %d", len(v.Bars))
	}
}

func TestBuildCardsPermissions(t *testing.T) {
	cards := buildCards(dashboard.Counts{TotalPosts: 5}, dashCan{}, dashboard.Range30d)
	if len(cards) != 1 || !cards[0].Disabled {
		t.Fatalf("user without permissions should only see the analytics card, got %+v", cards)
	}

	all := buildCards(dashboard.Counts{PendingComments: 3}, dashCan{Posts: true, Pages: true, Comments: true, Users: true}, dashboard.Range30d)
	if len(all) != 8 {
		t.Fatalf("expected 8 cards, got %d", len(all))
	}
}