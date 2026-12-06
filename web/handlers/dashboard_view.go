package handlers

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"nusacms/internal/dashboard"
)

type rangeOption struct {
	Value  string
	Label  string
	Active bool
}

func rangeOptions(current dashboard.Range) []rangeOption {
	defs := []struct {
		r     dashboard.Range
		label string
	}{
		{dashboard.Range7d, "7 hari"},
		{dashboard.Range30d, "30 hari"},
		{dashboard.Range90d, "90 hari"},
	}
	out := make([]rangeOption, 0, len(defs))
	for _, d := range defs {
		out = append(out, rangeOption{Value: string(d.r), Label: d.label, Active: d.r == current})
	}
	return out
}

func rangeLabel(r dashboard.Range) string {
	switch r {
	case dashboard.Range7d:
		return "7 hari"
	case dashboard.Range90d:
		return "90 hari"
	}
	return "30 hari"
}

// formatInt menulis angka dengan pemisah ribuan titik (1.234.567).
func formatInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// statCard adalah satu kartu statistik.
type statCard struct {
	Label    string
	Value    string
	Note     string
	Href     string
	Warn     bool
	Disabled bool
}

func newNote(n int64, rng dashboard.Range) string {
	if n <= 0 {
		return "Tidak ada yang baru dalam " + rangeLabel(rng)
	}
	return "+" + formatInt(n) + " dalam " + rangeLabel(rng)
}

// buildCards menyusun kartu sesuai hak akses pengguna.
func buildCards(c dashboard.Counts, can dashCan, rng dashboard.Range) []statCard {
	var cards []statCard

	if can.Posts {
		cards = append(cards,
			statCard{Label: "Total Artikel", Value: formatInt(c.TotalPosts), Note: newNote(c.NewPosts, rng), Href: "/admin/posts"},
			statCard{Label: "Terbit", Value: formatInt(c.PublishedPosts), Href: "/admin/posts"},
			statCard{Label: "Draf", Value: formatInt(c.DraftPosts), Href: "/admin/posts"},
		)
	}
	if can.Pages {
		cards = append(cards,
			statCard{Label: "Total Halaman", Value: formatInt(c.TotalPages), Note: newNote(c.NewPages, rng), Href: "/admin/pages"},
		)
	}
	if can.Comments {
		cards = append(cards,
			statCard{Label: "Total Komentar", Value: formatInt(c.TotalComments), Note: newNote(c.NewComments, rng), Href: "/admin/comments"},
			statCard{Label: "Menunggu Moderasi", Value: formatInt(c.PendingComments), Href: "/admin/comments", Warn: c.PendingComments > 0},
		)
	}
	if can.Users {
		cards = append(cards,
			statCard{Label: "Total Pengguna", Value: formatInt(c.TotalUsers), Note: newNote(c.NewUsers, rng), Href: "/admin/users"},
		)
	}

	// Tidak ada tabel analitik, jadi kartu ini sengaja nonaktif.
	cards = append(cards, statCard{
		Label: "Tayangan Bulanan", Value: "-", Note: "Analitik belum diaktifkan", Disabled: true,
	})
	return cards
}

// postStatus memetakan status artikel ke label dan nada badge.
func postStatus(status string) (label, tone string) {
	switch status {
	case "published":
		return "Terbit", "success"
	case "draft":
		return "Draf", "neutral"
	case "pending":
		return "Menunggu", "warning"
	case "scheduled":
		return "Terjadwal", "info"
	case "archived":
		return "Arsip", "neutral"
	}
	return status, "neutral"
}

func activityText(a dashboard.Activity) string {
	switch a.Kind {
	case "post":
		return fmt.Sprintf("%s membuat artikel “%s”", a.Actor, a.Label)
	case "page":
		return fmt.Sprintf("%s membuat halaman “%s”", a.Actor, a.Label)
	case "comment":
		return fmt.Sprintf("%s berkomentar pada “%s”", a.Actor, a.Label)
	}
	return a.Label
}

// Geometri grafik (satuan viewBox SVG).
const (
	chartW      = 640.0
	chartH      = 200.0
	chartLeft   = 32.0
	chartRight  = 8.0
	chartTop    = 8.0
	chartBottom = 24.0
)

type chartBar struct {
	X, Y, W, H string
	Series     string // "posts" atau "comments"
	Tip        string
}

type chartGrid struct {
	Y, TextY, Label string
}

type chartLabel struct {
	X, Label string
}

type chartView struct {
	Empty        bool
	ShowPosts    bool
	ShowComments bool
	Summary      string
	Bars         []chartBar
	Grid         []chartGrid
	XLabels      []chartLabel
}

func f1(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

func dayLabel(d time.Time) string {
	return fmt.Sprintf("%d %s", d.Day(), monthsID[d.Month()-1])
}

// buildChart membuat geometri grafik batang ganda. Seri yang tidak boleh
// dilihat pengguna dikosongkan.
func buildChart(points []dashboard.DayPoint, showPosts, showComments bool, rng dashboard.Range) chartView {
	view := chartView{ShowPosts: showPosts, ShowComments: showComments}

	var totalPosts, totalComments, maxY int64
	for _, p := range points {
		if showPosts {
			totalPosts += p.Posts
			maxY = max(maxY, p.Posts)
		}
		if showComments {
			totalComments += p.Comments
			maxY = max(maxY, p.Comments)
		}
	}

	var parts []string
	if showPosts {
		parts = append(parts, fmt.Sprintf("artikel baru: %s", formatInt(totalPosts)))
	}
	if showComments {
		parts = append(parts, fmt.Sprintf("komentar baru: %s", formatInt(totalComments)))
	}
	view.Summary = strings.Join(parts, ", ") + " dalam " + rangeLabel(rng) + " terakhir"

	if len(points) == 0 || maxY == 0 {
		view.Empty = true
		return view
	}

	step := (maxY + 3) / 4
	if step < 1 {
		step = 1
	}
	top := float64(step * 4)

	plotW := chartW - chartLeft - chartRight
	plotH := chartH - chartTop - chartBottom
	n := len(points)
	groupW := plotW / float64(n)
	barW := groupW * 0.38
	if barW < 1 {
		barW = 1
	}
	offset := groupW * 0.08

	for k := int64(0); k <= 4; k++ {
		y := chartTop + plotH - plotH*float64(k)/4
		view.Grid = append(view.Grid, chartGrid{Y: f1(y), TextY: f1(y + 3), Label: formatInt(step * k)})
	}

	for i, p := range points {
		x0 := chartLeft + float64(i)*groupW + offset

		var tipParts []string
		if showPosts {
			tipParts = append(tipParts, fmt.Sprintf("%d artikel", p.Posts))
		}
		if showComments {
			tipParts = append(tipParts, fmt.Sprintf("%d komentar", p.Comments))
		}
		tip := dayLabel(p.Day) + ": " + strings.Join(tipParts, ", ")

		if showPosts && p.Posts > 0 {
			h := float64(p.Posts) / top * plotH
			view.Bars = append(view.Bars, chartBar{
				X: f1(x0), Y: f1(chartTop + plotH - h), W: f1(barW), H: f1(h),
				Series: "posts", Tip: tip,
			})
		}
		if showComments && p.Comments > 0 {
			h := float64(p.Comments) / top * plotH
			view.Bars = append(view.Bars, chartBar{
				X: f1(x0 + barW + 0.5), Y: f1(chartTop + plotH - h), W: f1(barW), H: f1(h),
				Series: "comments", Tip: tip,
			})
		}
	}

	every := (n + 5) / 6
	if every < 1 {
		every = 1
	}
	for i := 0; i < n; i += every {
		cx := chartLeft + (float64(i)+0.5)*groupW
		view.XLabels = append(view.XLabels, chartLabel{X: f1(cx), Label: dayLabel(points[i].Day)})
	}
	return view
}

type healthRow struct {
	Label string
	Value string
	Tone  string // success, warning, danger, neutral
}

type healthView struct {
	StatusLabel string
	StatusTone  string
	Rows        []healthRow
}

func formatBytes(b uint64) string {
	const mb = 1024 * 1024
	if b < mb {
		return fmt.Sprintf("%.0f KB", float64(b)/1024)
	}
	return strings.Replace(fmt.Sprintf("%.1f MB", float64(b)/mb), ".", ",", 1)
}

func formatUptime(d time.Duration) string {
	d = d.Round(time.Minute)
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%d hari %d jam", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d jam %d menit", hours, mins)
	}
	return fmt.Sprintf("%d menit", mins)
}

func buildHealth(h dashboard.Health, cmsVersion string) healthView {
	v := healthView{StatusLabel: "Sehat", StatusTone: "success"}

	dbTone := "success"
	if h.DBLatency > 500*time.Millisecond {
		dbTone = "warning"
		v.StatusLabel, v.StatusTone = "Perlu perhatian", "warning"
	}

	migValue, migTone := "Tidak diketahui", "neutral"
	if h.MigrationKnown {
		migValue = fmt.Sprintf("Versi %d", h.MigrationVersion)
		migTone = "success"
		if h.MigrationDirty {
			migValue += " (kotor)"
			migTone = "danger"
			v.StatusLabel, v.StatusTone = "Perlu perhatian", "warning"
		}
	}

	v.Rows = []healthRow{
		{"Database", fmt.Sprintf("OK, %d ms", h.DBLatency.Milliseconds()), dbTone},
		{"Ukuran database", h.DBSize, "neutral"},
		{"Koneksi pool", fmt.Sprintf("%d aktif dari %d", h.PoolAcquired, h.PoolMax), "neutral"},
		{"Migrasi", migValue, migTone},
		{"Uptime", formatUptime(h.Uptime), "neutral"},
		{"Memori heap", formatBytes(h.HeapBytes), "neutral"},
		{"Goroutine", strconv.Itoa(h.Goroutines), "neutral"},
		{"Go", h.GoVersion + " " + h.Platform, "neutral"},
		{"NusaCMS", cmsVersion, "neutral"},
	}
	return v
}

// timeNow dipisah agar mudah diganti di tes.
func timeNow() time.Time { return time.Now() }