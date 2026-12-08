package comments

import (
	"context"
	"time"
)

var (
	_ SpamStore    = (*PGStore)(nil)
	_ AuthorLookup = (*PGStore)(nil)
)

// CountRecentByIP menghitung komentar dari satu IP sejak waktu tertentu
// (semua status, termasuk spam dan sampah).
func (s *PGStore) CountRecentByIP(ctx context.Context, ip string, since time.Time) (int64, error) {
	var n int64
	err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM comments WHERE author_ip = $1::text::inet AND created_at >= $2`,
		ip, since).Scan(&n)
	return n, err
}

// HasDuplicate: apakah komentar dengan isi dan email yang sama sudah ada di
// artikel yang sama sejak waktu tertentu.
func (s *PGStore) HasDuplicate(ctx context.Context, postID, email, content string, since time.Time) (bool, error) {
	var dup bool
	err := s.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM comments
		               WHERE post_id = $1::uuid AND author_email = $2::citext
		                 AND content = $3 AND created_at >= $4)`,
		postID, email, content, since).Scan(&dup)
	return dup, err
}

// HasApproved: apakah email ini pernah punya komentar yang disetujui.
func (s *PGStore) HasApproved(ctx context.Context, email string) (bool, error) {
	var ok bool
	err := s.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM comments WHERE author_email = $1::citext AND status = 'approved')`,
		email).Scan(&ok)
	return ok, err
}

// PostAuthor mengembalikan id penulis artikel.
func (s *PGStore) PostAuthor(ctx context.Context, postID string) (string, error) {
	uid, ok := normUUID(postID)
	if !ok {
		return "", ErrNotFound
	}
	var id string
	err := s.db.QueryRow(ctx, `SELECT author_id::text FROM posts WHERE id = $1::uuid`, uid).Scan(&id)
	return id, mapErr(err)
}
