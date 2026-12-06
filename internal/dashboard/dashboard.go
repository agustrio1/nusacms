// Package dashboard menyediakan data untuk dashboard admin. Semua angka
// berasal dari query PostgreSQL.
package dashboard

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	_ "time/tzdata" // zona waktu tertanam, agar LoadLocation tidak bergantung pada OS
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nusacms/internal/rbac"
)

// startedAt dipakai untuk menghitung uptime proses.
var startedAt = time.Now()

// Batas isian Quick Draft.
const (
	MaxDraftTitle = 200
	MaxDraftNote  = 500
)

// ErrInvalidDraft dikembalikan bila isian Quick Draft tidak valid.
var ErrInvalidDraft = errors.New("dashboard: invalid draft")

// Range adalah rentang tanggal filter dashboard.
type Range string

// Rentang yang didukung.
const (
	Range7d  Range = "7d"
	Range30d Range = "30d"
	Range90d Range = "90d"
)

// ParseRange mengubah teks menjadi Range; nilai tak dikenal menjadi 30 hari.
func ParseRange(s string) Range {
	switch Range(s) {
	case Range7d, Range90d:
		return Range(s)
	}
	return Range30d
}

// Days mengembalikan jumlah hari dalam rentang.
func (r Range) Days() int {
	switch r {
	case Range7d:
		return 7
	case Range90d:
		return 90
	}
	return 30
}

// Period adalah rentang waktu konkret dalam zona waktu situs.
type Period struct {
	Days     int
	TZ       string
	Loc      *time.Location
	Start    time.Time // awal hari pertama
	StartDay string    // YYYY-MM-DD
	EndDay   string    // YYYY-MM-DD (hari ini)
}

// Service membaca data dashboard.
type Service struct {
	pool *pgxpool.Pool
}

// NewService membuat Service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) siteTimezone(ctx context.Context) string {
	var tz string
	err := s.pool.QueryRow(ctx,
		`SELECT value #>> '{}' FROM settings WHERE key = 'site.timezone'`,
	).Scan(&tz)
	if err != nil || tz == "" {
		return "UTC"
	}
	return tz
}

// Period menghitung rentang untuk r di zona waktu situs. Tidak pernah gagal:
// bila zona waktu tidak valid, dipakai UTC.
func (s *Service) Period(ctx context.Context, r Range) Period {
	tz := s.siteTimezone(ctx)
	loc, err := time.LoadLocation(tz)
	if err != nil {
		tz, loc = "UTC", time.UTC
	}
	now := time.Now().In(loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start := end.AddDate(0, 0, -(r.Days() - 1))
	return Period{
		Days:     r.Days(),
		TZ:       tz,
		Loc:      loc,
		Start:    start,
		StartDay: start.Format("2006-01-02"),
		EndDay:   end.Format("2006-01-02"),
	}
}

// Counts berisi total dan jumlah baru dalam periode.
type Counts struct {
	TotalPosts      int64
	PublishedPosts  int64
	DraftPosts      int64
	TotalPages      int64
	TotalComments   int64
	PendingComments int64
	TotalUsers      int64

	NewPosts    int64
	NewPages    int64
	NewComments int64
	NewUsers    int64
}

// Counts menghitung semua statistik dalam satu query.
func (s *Service) Counts(ctx context.Context, p Period) (Counts, error) {
	var c Counts
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM posts WHERE status <> 'trashed'),
			(SELECT count(*) FROM posts WHERE status = 'published'),
			(SELECT count(*) FROM posts WHERE status = 'draft'),
			(SELECT count(*) FROM pages WHERE status <> 'trashed'),
			(SELECT count(*) FROM comments WHERE status <> 'trashed'),
			(SELECT count(*) FROM comments WHERE status = 'pending'),
			(SELECT count(*) FROM users WHERE deleted_at IS NULL),
			(SELECT count(*) FROM posts WHERE status <> 'trashed' AND created_at >= $1::timestamptz),
			(SELECT count(*) FROM pages WHERE status <> 'trashed' AND created_at >= $1::timestamptz),
			(SELECT count(*) FROM comments WHERE status <> 'trashed' AND created_at >= $1::timestamptz),
			(SELECT count(*) FROM users WHERE deleted_at IS NULL AND created_at >= $1::timestamptz)`,
		p.Start,
	).Scan(
		&c.TotalPosts, &c.PublishedPosts, &c.DraftPosts, &c.TotalPages,
		&c.TotalComments, &c.PendingComments, &c.TotalUsers,
		&c.NewPosts, &c.NewPages, &c.NewComments, &c.NewUsers,
	)
	if err != nil {
		return Counts{}, fmt.Errorf("dashboard counts: %w", err)
	}
	return c, nil
}

// DayPoint adalah jumlah artikel dan komentar baru pada satu hari.
type DayPoint struct {
	Day      time.Time
	Posts    int64
	Comments int64
}

// DailySeries mengembalikan satu titik per hari dalam periode (hari kosong = 0).
func (s *Service) DailySeries(ctx context.Context, p Period) ([]DayPoint, error) {
	rows, err := s.pool.Query(ctx, `
		WITH days AS (
			SELECT d::date AS day
			FROM generate_series($1::text::date, $2::text::date, interval '1 day') AS d
		)
		SELECT days.day::text, COALESCE(po.n, 0), COALESCE(co.n, 0)
		FROM days
		LEFT JOIN (
			SELECT (created_at AT TIME ZONE $3::text)::date AS day, count(*) AS n
			FROM posts
			WHERE status <> 'trashed'
			  AND created_at >= ($1::text::date)::timestamp AT TIME ZONE $3::text
			  AND created_at <  (($2::text::date) + 1)::timestamp AT TIME ZONE $3::text
			GROUP BY 1
		) po ON po.day = days.day
		LEFT JOIN (
			SELECT (created_at AT TIME ZONE $3::text)::date AS day, count(*) AS n
			FROM comments
			WHERE status <> 'trashed'
			  AND created_at >= ($1::text::date)::timestamp AT TIME ZONE $3::text
			  AND created_at <  (($2::text::date) + 1)::timestamp AT TIME ZONE $3::text
			GROUP BY 1
		) co ON co.day = days.day
		ORDER BY days.day`,
		p.StartDay, p.EndDay, p.TZ,
	)
	if err != nil {
		return nil, fmt.Errorf("dashboard series: %w", err)
	}
	defer rows.Close()

	points := make([]DayPoint, 0, p.Days)
	for rows.Next() {
		var (
			dayText string
			pt      DayPoint
		)
		if err := rows.Scan(&dayText, &pt.Posts, &pt.Comments); err != nil {
			return nil, fmt.Errorf("scan series: %w", err)
		}
		day, err := time.ParseInLocation("2006-01-02", dayText, p.Loc)
		if err != nil {
			return nil, fmt.Errorf("parse day %q: %w", dayText, err)
		}
		pt.Day = day
		points = append(points, pt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate series: %w", err)
	}
	return points, nil
}

// RecentPost adalah satu artikel di daftar "Artikel terbaru".
type RecentPost struct {
	Title     string
	Status    string
	Author    string
	CreatedAt time.Time
}

// RecentPosts mengembalikan artikel terbaru. Bila ownerID tidak kosong, hanya
// artikel milik pengguna itu.
func (s *Service) RecentPosts(ctx context.Context, ownerID string, limit int) ([]RecentPost, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.title, p.status, u.display_name, p.created_at
		FROM posts p
		JOIN users u ON u.id = p.author_id
		WHERE p.status <> 'trashed'
		  AND ($1::text = '' OR p.author_id = NULLIF($1::text, '')::uuid)
		ORDER BY p.created_at DESC
		LIMIT $2`,
		ownerID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("recent posts: %w", err)
	}
	defer rows.Close()

	var out []RecentPost
	for rows.Next() {
		var rp RecentPost
		if err := rows.Scan(&rp.Title, &rp.Status, &rp.Author, &rp.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan recent post: %w", err)
		}
		out = append(out, rp)
	}
	return out, rows.Err()
}

// Activity adalah satu kejadian konten (artikel, halaman, atau komentar baru).
type Activity struct {
	Kind  string // post, page, comment
	Label string
	Actor string
	At    time.Time
}

// RecentActivity menggabungkan artikel, halaman, dan komentar terbaru.
func (s *Service) RecentActivity(ctx context.Context, limit int) ([]Activity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT kind, label, actor, at FROM (
			(SELECT 'post' AS kind, p.title AS label, u.display_name AS actor, p.created_at AS at
			 FROM posts p JOIN users u ON u.id = p.author_id
			 WHERE p.status <> 'trashed'
			 ORDER BY p.created_at DESC LIMIT $1)
			UNION ALL
			(SELECT 'page', pg.title, u.display_name, pg.created_at
			 FROM pages pg JOIN users u ON u.id = pg.author_id
			 WHERE pg.status <> 'trashed'
			 ORDER BY pg.created_at DESC LIMIT $1)
			UNION ALL
			(SELECT 'comment', p.title, c.author_name, c.created_at
			 FROM comments c JOIN posts p ON p.id = c.post_id
			 WHERE c.status <> 'trashed'
			 ORDER BY c.created_at DESC LIMIT $1)
		) x
		ORDER BY at DESC
		LIMIT $1`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("recent activity: %w", err)
	}
	defer rows.Close()

	var out []Activity
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.Kind, &a.Label, &a.Actor, &a.At); err != nil {
			return nil, fmt.Errorf("scan activity: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AuditEvent adalah satu baris audit_logs.
type AuditEvent struct {
	Actor      string
	Action     string
	EntityType string
	EntityID   string
	At         time.Time
}

// AuditEvents mengembalikan peristiwa audit terbaru.
func (s *Service) AuditEvents(ctx context.Context, limit int) ([]AuditEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(actor_label, ''), 'sistem'), action, entity_type,
		       COALESCE(entity_id, ''), created_at
		FROM audit_logs
		ORDER BY created_at DESC
		LIMIT $1`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("audit events: %w", err)
	}
	defer rows.Close()

	var out []AuditEvent
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.Actor, &e.Action, &e.EntityType, &e.EntityID, &e.At); err != nil {
			return nil, fmt.Errorf("scan audit event: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LoginInfo berisi login sebelumnya dan jumlah gagal login 7 hari terakhir.
type LoginInfo struct {
	HasPrevious bool
	PreviousAt  time.Time
	PreviousIP  string
	FailedWeek  int64
}

// LoginInfo membaca riwayat login pengguna dari login_attempts. Login yang
// sedang berjalan adalah baris sukses terbaru, jadi "sebelumnya" adalah yang kedua.
func (s *Service) LoginInfo(ctx context.Context, userID string) (LoginInfo, error) {
	var info LoginInfo

	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(host(ip_address), ''), created_at
		FROM login_attempts
		WHERE success AND user_id = $1::text::uuid
		ORDER BY created_at DESC
		OFFSET 1 LIMIT 1`,
		userID,
	).Scan(&info.PreviousIP, &info.PreviousAt)
	switch {
	case err == nil:
		info.HasPrevious = true
	case errors.Is(err, pgx.ErrNoRows):
	default:
		return LoginInfo{}, fmt.Errorf("previous login: %w", err)
	}

	err = s.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM login_attempts
		WHERE NOT success
		  AND created_at > now() - interval '7 days'
		  AND (
		      user_id = $1::text::uuid
		      OR identifier IN (
		          SELECT username FROM users WHERE id = $1::text::uuid
		          UNION
		          SELECT email FROM users WHERE id = $1::text::uuid
		      )
		  )`,
		userID,
	).Scan(&info.FailedWeek)
	if err != nil {
		return LoginInfo{}, fmt.Errorf("failed logins: %w", err)
	}
	return info, nil
}

// PluginSummary meringkas plugin.
type PluginSummary struct {
	Active int64
	Errors int64
	Names  []string
}

// Plugins mengembalikan jumlah plugin aktif, yang bermasalah, dan 5 nama aktif.
func (s *Service) Plugins(ctx context.Context) (PluginSummary, error) {
	var sum PluginSummary
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'active'),
		       count(*) FILTER (WHERE status = 'error')
		FROM plugins`,
	).Scan(&sum.Active, &sum.Errors)
	if err != nil {
		return PluginSummary{}, fmt.Errorf("plugin counts: %w", err)
	}

	rows, err := s.pool.Query(ctx,
		`SELECT name || ' ' || version FROM plugins WHERE status = 'active' ORDER BY name LIMIT 5`)
	if err != nil {
		return PluginSummary{}, fmt.Errorf("plugin names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return PluginSummary{}, fmt.Errorf("scan plugin: %w", err)
		}
		sum.Names = append(sum.Names, n)
	}
	return sum, rows.Err()
}

// ThemeSummary meringkas tema aktif.
type ThemeSummary struct {
	Found   bool
	Name    string
	Version string
	Author  string
}

// ActiveTheme mengembalikan tema aktif; Found=false bila belum ada.
func (s *Service) ActiveTheme(ctx context.Context) (ThemeSummary, error) {
	var t ThemeSummary
	err := s.pool.QueryRow(ctx,
		`SELECT name, version, author FROM themes WHERE is_active LIMIT 1`,
	).Scan(&t.Name, &t.Version, &t.Author)
	switch {
	case err == nil:
		t.Found = true
		return t, nil
	case errors.Is(err, pgx.ErrNoRows):
		return ThemeSummary{}, nil
	default:
		return ThemeSummary{}, fmt.Errorf("active theme: %w", err)
	}
}

// Health berisi indikator kesehatan sistem.
type Health struct {
	DBLatency        time.Duration
	DBSize           string
	PoolAcquired     int32
	PoolMax          int32
	MigrationKnown   bool
	MigrationVersion int64
	MigrationDirty   bool
	Goroutines       int
	HeapBytes        uint64
	Uptime           time.Duration
	GoVersion        string
	Platform         string
}

// Health mengukur kesehatan database dan proses.
func (s *Service) Health(ctx context.Context) (Health, error) {
	var h Health

	start := time.Now()
	if err := s.pool.Ping(ctx); err != nil {
		return Health{}, fmt.Errorf("ping database: %w", err)
	}
	h.DBLatency = time.Since(start)

	if err := s.pool.QueryRow(ctx,
		`SELECT pg_size_pretty(pg_database_size(current_database()))`,
	).Scan(&h.DBSize); err != nil {
		return Health{}, fmt.Errorf("database size: %w", err)
	}

	// Tabel milik golang-migrate; bila tidak ada, versi dianggap tidak diketahui.
	var (
		version int64
		dirty   bool
	)
	if err := s.pool.QueryRow(ctx,
		`SELECT version, dirty FROM schema_migrations LIMIT 1`,
	).Scan(&version, &dirty); err == nil {
		h.MigrationKnown = true
		h.MigrationVersion = version
		h.MigrationDirty = dirty
	}

	st := s.pool.Stat()
	h.PoolAcquired = st.AcquiredConns()
	h.PoolMax = st.MaxConns()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	h.HeapBytes = m.HeapAlloc
	h.Goroutines = runtime.NumGoroutine()
	h.Uptime = time.Since(startedAt)
	h.GoVersion = runtime.Version()
	h.Platform = runtime.GOOS + "/" + runtime.GOARCH
	return h, nil
}

// ValidateDraft memeriksa isian Quick Draft; map kosong berarti valid.
func ValidateDraft(title, note string) map[string]string {
	errs := map[string]string{}
	if n := utf8.RuneCountInString(title); n < 1 || n > MaxDraftTitle {
		errs["title"] = "Judul wajib diisi (maksimal 200 karakter)."
	}
	if utf8.RuneCountInString(note) > MaxDraftNote {
		errs["note"] = "Catatan maksimal 500 karakter."
	}
	return errs
}

// CreateQuickDraft menyimpan artikel berstatus draf. Izin posts.create
// diperiksa di sini juga, bukan hanya di middleware. Catatan disimpan di
// excerpt; isi artikel diisi editor di Phase 6.
func (s *Service) CreateQuickDraft(ctx context.Context, acc *rbac.Access, authorID, title, note string) (string, error) {
	if err := acc.Require(ctx, "posts.create"); err != nil {
		return "", err
	}
	title = strings.TrimSpace(title)
	note = strings.TrimSpace(note)
	if len(ValidateDraft(title, note)) > 0 {
		return "", ErrInvalidDraft
	}

	const q = `
		INSERT INTO posts (author_id, title, slug, excerpt, status)
		VALUES ($1::text::uuid, $2, $3::text, $4, 'draft')
		ON CONFLICT (slug) DO NOTHING
		RETURNING id::text`

	base := slugify(title)
	for attempt := 0; attempt < 5; attempt++ {
		slug := base
		if attempt > 0 {
			var b [2]byte
			if _, err := rand.Read(b[:]); err != nil {
				return "", fmt.Errorf("random slug suffix: %w", err)
			}
			slug = base + "-" + hex.EncodeToString(b[:])
		}

		var id string
		err := s.pool.QueryRow(ctx, q, authorID, title, slug, note).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // slug sudah dipakai, coba lagi dengan akhiran acak
		}
		if err != nil {
			return "", fmt.Errorf("insert quick draft: %w", err)
		}
		return id, nil
	}
	return "", errors.New("quick draft: could not allocate a unique slug")
}

// slugify membuat slug ASCII dari judul (huruf kecil, angka, tanda hubung).
func slugify(s string) string {
	var b strings.Builder
	prevDash := true // mencegah tanda hubung di awal
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 80 {
		out = strings.Trim(out[:80], "-")
	}
	if out == "" {
		return "draf"
	}
	return out
}
