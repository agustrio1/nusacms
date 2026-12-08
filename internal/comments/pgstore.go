package comments

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB dipenuhi *pgxpool.Pool.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Begin(ctx context.Context) (pgx.Tx, error)
}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type rowScanner interface{ Scan(dest ...any) error }

type PGStore struct{ db DB }

func NewPGStore(db DB) *PGStore { return &PGStore{db: db} }

var _ Store = (*PGStore)(nil)

func (s *PGStore) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23503":
			return invalidf("artikel atau komentar yang dibalas tidak ditemukan")
		case "23514":
			return invalidf("data melanggar aturan database (%s)", pe.ConstraintName)
		}
	}
	return err
}

const commentCols = `c.id::text, c.post_id::text, c.parent_id::text, c.user_id::text,
	c.author_name, c.author_email::text, c.author_url, host(c.author_ip),
	c.author_user_agent, c.content, c.status, c.status_before_trash, c.depth,
	c.moderated_by::text, c.moderated_at, c.created_at, c.updated_at,
	p.title, p.slug::text`

const commentFrom = ` FROM comments c JOIN posts p ON p.id = c.post_id`

func scanComment(r rowScanner) (Comment, error) {
	var (
		c                                  Comment
		parent, user, site, ip, before, by *string
		status                             string
		depth                              int16
	)
	if err := r.Scan(&c.ID, &c.PostID, &parent, &user,
		&c.AuthorName, &c.AuthorEmail, &site, &ip,
		&c.AuthorUserAgent, &c.Content, &status, &before, &depth,
		&by, &c.ModeratedAt, &c.CreatedAt, &c.UpdatedAt,
		&c.PostTitle, &c.PostSlug); err != nil {
		return Comment{}, err
	}
	c.ParentID = deref(parent)
	c.UserID = deref(user)
	c.AuthorURL = deref(site)
	c.AuthorIP = deref(ip)
	c.Status = Status(status)
	if before != nil {
		c.StatusBeforeTrash = Status(*before)
	}
	c.Depth = int(depth)
	c.ModeratedBy = deref(by)
	return c, nil
}

func (s *PGStore) Get(ctx context.Context, id string) (*Comment, error) {
	uid, ok := normUUID(id)
	if !ok {
		return nil, ErrNotFound
	}
	c, err := scanComment(s.db.QueryRow(ctx,
		`SELECT `+commentCols+commentFrom+` WHERE c.id = $1::uuid`, uid))
	if err != nil {
		return nil, mapErr(err)
	}
	return &c, nil
}

func (s *PGStore) List(ctx context.Context, p ListParams) ([]Comment, int64, error) {
	var conds []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if p.Status != "" {
		conds = append(conds, "c.status = "+arg(string(p.Status)))
	} else {
		conds = append(conds, "c.status <> 'trashed'")
	}
	if p.PostID != "" {
		id, ok := normUUID(p.PostID)
		if !ok {
			return nil, 0, nil
		}
		conds = append(conds, "c.post_id = "+arg(id)+"::uuid")
	}
	if q := strings.TrimSpace(p.Search); q != "" {
		a := arg("%" + escapeLike(q) + "%")
		conds = append(conds, "(c.author_name ILIKE "+a+" ESCAPE '\\' OR c.author_email::text ILIKE "+a+
			" ESCAPE '\\' OR c.content ILIKE "+a+" ESCAPE '\\')")
	}
	where := " WHERE " + strings.Join(conds, " AND ")

	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*)`+commentFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit, offset := arg(p.PerPage), arg((p.Page-1)*p.PerPage)
	rows, err := s.db.Query(ctx,
		`SELECT `+commentCols+commentFrom+where+
			` ORDER BY c.created_at DESC, c.id LIMIT `+limit+` OFFSET `+offset, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []Comment
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

func (s *PGStore) ListApproved(ctx context.Context, postID string) ([]Comment, error) {
	uid, ok := normUUID(postID)
	if !ok {
		return nil, nil
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+commentCols+commentFrom+
			` WHERE c.post_id = $1::uuid AND c.status = 'approved'
			  ORDER BY c.created_at, c.id LIMIT $2`, uid, MaxApproved)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Comment
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) StatusCounts(ctx context.Context) (map[Status]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT status, count(*) FROM comments GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[Status]int64)
	for rows.Next() {
		var st string
		var n int64
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[Status(st)] = n
	}
	return out, rows.Err()
}

// PostAcceptsComments: true bila artikel terbit dan komentarnya dibuka.
// ErrNotFound bila artikel tidak ada.
func (s *PGStore) PostAcceptsComments(ctx context.Context, postID string) (bool, error) {
	uid, ok := normUUID(postID)
	if !ok {
		return false, ErrNotFound
	}
	var open bool
	err := s.db.QueryRow(ctx,
		`SELECT (status = 'published' AND allow_comments) FROM posts WHERE id = $1::uuid`, uid).Scan(&open)
	if err != nil {
		return false, mapErr(err)
	}
	return open, nil
}

func insertLog(ctx context.Context, q querier, commentID string, moderatorID string, from, to Status, reason string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO comment_moderation_log (comment_id, moderator_id, from_status, to_status, reason)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)`,
		commentID, nullStr(moderatorID), nullStr(string(from)), string(to), reason)
	return err
}

func (s *PGStore) Create(ctx context.Context, rec Record) (string, error) {
	var id string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO comments (post_id, parent_id, user_id, author_name, author_email,
			                      author_url, author_ip, author_user_agent, content, status)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::citext,
			        $6, $7::text::inet, $8, $9, $10)
			RETURNING id::text`,
			rec.PostID, nullStr(rec.ParentID), nullStr(rec.UserID), rec.Name, rec.Email,
			nullStr(rec.URL), nullStr(rec.IP), rec.UserAgent, rec.Content, string(rec.Status),
		).Scan(&id); err != nil {
			return err
		}
		return insertLog(ctx, tx, id, rec.UserID, "", rec.Status, "komentar baru")
	})
	return id, mapErr(err)
}

func (s *PGStore) SetStatus(ctx context.Context, id string, ch StatusChange) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	var deleted *time.Time = ch.DeletedAt
	return mapErr(s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE comments
			SET status = $3, status_before_trash = $4, deleted_at = $5,
			    moderated_by = $6::uuid, moderated_at = now()
			WHERE id = $1::uuid AND status = $2`,
			uid, string(ch.Expect), string(ch.New), nullStr(string(ch.BeforeTrash)),
			deleted, nullStr(ch.ModeratorID))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrStale
		}
		return insertLog(ctx, tx, uid, ch.ModeratorID, ch.Expect, ch.New, ch.Reason)
	}))
}

func (s *PGStore) Delete(ctx context.Context, id string) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	tag, err := s.db.Exec(ctx, `DELETE FROM comments WHERE id = $1::uuid AND status = 'trashed'`, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) Log(ctx context.Context, commentID string) ([]LogEntry, error) {
	uid, ok := normUUID(commentID)
	if !ok {
		return nil, ErrNotFound
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, comment_id::text, moderator_id::text, from_status, to_status, reason, created_at
		FROM comment_moderation_log WHERE comment_id = $1::uuid
		ORDER BY created_at DESC, id DESC LIMIT 100`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LogEntry
	for rows.Next() {
		var e LogEntry
		var mod, from *string
		var to string
		if err := rows.Scan(&e.ID, &e.CommentID, &mod, &from, &to, &e.Reason, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.ModeratorID = deref(mod)
		if from != nil {
			e.From = Status(*from)
		}
		e.To = Status(to)
		out = append(out, e)
	}
	return out, rows.Err()
}
