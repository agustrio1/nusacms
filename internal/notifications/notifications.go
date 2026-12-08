// Package notifications membaca dan membuat notifikasi pengguna untuk header admin.
package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Item adalah satu notifikasi.
type Item struct {
	ID        string
	Title     string
	Body      string
	URL       string // sudah divalidasi database: path relatif atau http(s)
	Read      bool
	CreatedAt time.Time
}

// Summary berisi jumlah belum dibaca dan notifikasi terbaru.
type Summary struct {
	Unread int
	Latest []Item
}

// Service membaca notifikasi dari PostgreSQL.
type Service struct {
	pool *pgxpool.Pool
}

// NewService membuat Service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Create menambah satu notifikasi untuk userID. url boleh kosong; bila diisi
// harus lolos aturan database (path relatif atau http/https).
func (s *Service) Create(ctx context.Context, userID, title, body, url string) error {
	var u *string
	if url != "" {
		u = &url
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO notifications (user_id, title, body, url)
		 VALUES ($1::text::uuid, $2, $3, $4)`,
		userID, title, body, u)
	if err != nil {
		return fmt.Errorf("create notification: %w", err)
	}
	return nil
}

// Summary mengembalikan jumlah belum dibaca dan 5 notifikasi terbaru milik userID.
func (s *Service) Summary(ctx context.Context, userID string) (Summary, error) {
	var sum Summary

	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM notifications
		 WHERE user_id = $1::text::uuid AND read_at IS NULL`,
		userID,
	).Scan(&sum.Unread)
	if err != nil {
		return Summary{}, fmt.Errorf("count unread notifications: %w", err)
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id::text, title, body, COALESCE(url, ''), read_at IS NOT NULL, created_at
		 FROM notifications
		 WHERE user_id = $1::text::uuid
		 ORDER BY created_at DESC
		 LIMIT 5`,
		userID,
	)
	if err != nil {
		return Summary{}, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Title, &it.Body, &it.URL, &it.Read, &it.CreatedAt); err != nil {
			return Summary{}, fmt.Errorf("scan notification: %w", err)
		}
		sum.Latest = append(sum.Latest, it)
	}
	if err := rows.Err(); err != nil {
		return Summary{}, fmt.Errorf("iterate notifications: %w", err)
	}
	return sum, nil
}
