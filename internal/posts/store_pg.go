package posts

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
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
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
		switch {
		case pe.Code == "23505" && pe.ConstraintName == "posts_slug_key":
			return ErrConflict
		case pe.Code == "23503":
			return invalidf("kategori, tag, atau gambar yang dipilih tidak ditemukan")
		case pe.Code == "23514":
			return invalidf("data melanggar aturan database (%s)", pe.ConstraintName)
		}
	}
	return err
}

const postCols = `p.id::text, p.author_id::text, p.title, p.slug::text, p.excerpt,
	p.status, p.status_before_trash, p.is_featured, p.is_sticky, p.allow_comments,
	p.featured_media_id::text, p.seo_title, p.seo_description, p.canonical_url,
	p.published_at, p.created_at, p.updated_at, p.deleted_at`

func scanPost(r rowScanner, full bool) (Post, error) {
	var (
		p                                Post
		status                           string
		before, media, seoT, seoD, canon *string
		content, meta                    []byte
	)
	dest := []any{&p.ID, &p.AuthorID, &p.Title, &p.Slug, &p.Excerpt,
		&status, &before, &p.IsFeatured, &p.IsSticky, &p.AllowComments,
		&media, &seoT, &seoD, &canon,
		&p.PublishedAt, &p.CreatedAt, &p.UpdatedAt, &p.DeletedAt}
	if full {
		dest = append(dest, &content, &p.ContentHTML, &meta)
	}
	if err := r.Scan(dest...); err != nil {
		return Post{}, err
	}
	p.Status = Status(status)
	if before != nil {
		p.StatusBeforeTrash = Status(*before)
	}
	p.FeaturedMediaID = deref(media)
	p.SEO = SEO{Title: deref(seoT), Description: deref(seoD), CanonicalURL: deref(canon)}
	p.Blocks = content
	p.Meta = meta
	return p, nil
}

func (s *PGStore) Get(ctx context.Context, id string) (*Post, error) {
	uid, ok := normUUID(id)
	if !ok {
		return nil, ErrNotFound
	}
	p, err := scanPost(s.db.QueryRow(ctx,
		`SELECT `+postCols+`, p.content, p.content_html, p.meta FROM posts p WHERE p.id = $1::uuid`, uid), true)
	if err != nil {
		return nil, mapErr(err)
	}
	return &p, nil
}

func (s *PGStore) SlugTaken(ctx context.Context, slug, exceptID string) (bool, error) {
	var except *string
	if exceptID != "" {
		id, ok := normUUID(exceptID)
		if !ok {
			return false, ErrInvalidInput
		}
		except = &id
	}
	var taken bool
	err := s.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM posts
		               WHERE slug = $1::citext AND ($2::uuid IS NULL OR id <> $2::uuid))`,
		slug, except).Scan(&taken)
	return taken, err
}

var listOrder = map[string]string{
	"updated":   "p.updated_at DESC, p.id",
	"created":   "p.created_at DESC, p.id",
	"published": "p.published_at DESC NULLS LAST, p.id",
	"title":     "lower(p.title), p.id",
}

func (s *PGStore) List(ctx context.Context, p ListParams) ([]Post, int64, error) {
	var conds []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if p.Status != "" {
		conds = append(conds, "p.status = "+arg(string(p.Status)))
	} else {
		conds = append(conds, "p.status <> 'trashed'")
	}
	if p.AuthorID != "" {
		id, ok := normUUID(p.AuthorID)
		if !ok {
			return nil, 0, nil
		}
		conds = append(conds, "p.author_id = "+arg(id)+"::uuid")
	}
	if p.CategoryID != "" {
		id, ok := normUUID(p.CategoryID)
		if !ok {
			return nil, 0, nil
		}
		conds = append(conds, "EXISTS (SELECT 1 FROM post_categories pc WHERE pc.post_id = p.id AND pc.category_id = "+arg(id)+"::uuid)")
	}
	if p.TagID != "" {
		id, ok := normUUID(p.TagID)
		if !ok {
			return nil, 0, nil
		}
		conds = append(conds, "EXISTS (SELECT 1 FROM post_tags pt WHERE pt.post_id = p.id AND pt.tag_id = "+arg(id)+"::uuid)")
	}
	if q := strings.TrimSpace(p.Search); q != "" {
		a := arg(q)
		b := arg("%" + escapeLike(q) + "%")
		conds = append(conds, "(p.search_vector @@ plainto_tsquery('simple', "+a+") OR p.title ILIKE "+b+" ESCAPE '\\')")
	}
	where := " WHERE " + strings.Join(conds, " AND ")

	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM posts p`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	order, ok := listOrder[p.Sort]
	if !ok {
		order = listOrder["updated"]
	}
	limit, offset := arg(p.PerPage), arg((p.Page-1)*p.PerPage)
	rows, err := s.db.Query(ctx,
		`SELECT `+postCols+` FROM posts p`+where+` ORDER BY `+order+` LIMIT `+limit+` OFFSET `+offset, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Post
	for rows.Next() {
		post, err := scanPost(rows, false)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, post)
	}
	return out, total, rows.Err()
}

func (s *PGStore) StatusCounts(ctx context.Context, authorID string) (map[Status]int64, error) {
	var author *string
	if authorID != "" {
		id, ok := normUUID(authorID)
		if !ok {
			return map[Status]int64{}, nil
		}
		author = &id
	}
	rows, err := s.db.Query(ctx, `
		SELECT status, count(*) FROM posts
		WHERE ($1::uuid IS NULL OR author_id = $1::uuid)
		GROUP BY status`, author)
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

func (s *PGStore) Terms(ctx context.Context, postIDs []string) (map[string]Terms, error) {
	out := make(map[string]Terms)
	ids := make([]string, 0, len(postIDs))
	for _, raw := range postIDs {
		if id, ok := normUUID(raw); ok {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT pc.post_id::text, c.id::text, c.name, c.slug::text, pc.is_primary
		FROM post_categories pc
		JOIN categories c ON c.id = pc.category_id
		WHERE pc.post_id = ANY($1::text[]::uuid[])
		ORDER BY pc.post_id, pc.is_primary DESC, lower(c.name)`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pid string
		var r TermRef
		if err := rows.Scan(&pid, &r.ID, &r.Name, &r.Slug, &r.IsPrimary); err != nil {
			rows.Close()
			return nil, err
		}
		t := out[pid]
		t.Categories = append(t.Categories, r)
		out[pid] = t
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.Query(ctx, `
		SELECT pt.post_id::text, t.id::text, t.name::text, t.slug::text
		FROM post_tags pt
		JOIN tags t ON t.id = pt.tag_id
		WHERE pt.post_id = ANY($1::text[]::uuid[])
		ORDER BY pt.post_id, lower(t.name::text)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var r TermRef
		if err := rows.Scan(&pid, &r.ID, &r.Name, &r.Slug); err != nil {
			return nil, err
		}
		t := out[pid]
		t.Tags = append(t.Tags, r)
		out[pid] = t
	}
	return out, rows.Err()
}

func (s *PGStore) Create(ctx context.Context, rec Record) (string, error) {
	var id string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO posts (author_id, title, slug, excerpt, content, content_html,
			                   featured_media_id, is_featured, is_sticky, allow_comments,
			                   seo_title, seo_description, canonical_url)
			VALUES ($1::uuid, $2, $3::citext, $4, $5::jsonb, $6,
			        $7::uuid, $8, $9, $10, $11, $12, $13)
			RETURNING id::text`,
			rec.AuthorID, rec.Title, rec.Slug, rec.Excerpt, string(rec.Blocks), rec.ContentHTML,
			nullStr(rec.FeaturedMediaID), rec.IsFeatured, rec.IsSticky, rec.AllowComments,
			nullStr(rec.SEO.Title), nullStr(rec.SEO.Description), nullStr(rec.SEO.CanonicalURL),
		).Scan(&id); err != nil {
			return err
		}
		if err := setTerms(ctx, tx, id, rec); err != nil {
			return err
		}
		return saveRevision(ctx, tx, id, rec.Revision)
	})
	return id, mapErr(err)
}

func (s *PGStore) Update(ctx context.Context, id string, rec Record) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	return mapErr(s.withTx(ctx, func(tx pgx.Tx) error {
		var got string
		if err := tx.QueryRow(ctx, `
			UPDATE posts
			SET title = $2, slug = $3::citext, excerpt = $4, content = $5::jsonb, content_html = $6,
			    featured_media_id = $7::uuid, is_featured = $8, is_sticky = $9, allow_comments = $10,
			    seo_title = $11, seo_description = $12, canonical_url = $13
			WHERE id = $1::uuid AND status <> 'trashed'
			RETURNING id::text`,
			uid, rec.Title, rec.Slug, rec.Excerpt, string(rec.Blocks), rec.ContentHTML,
			nullStr(rec.FeaturedMediaID), rec.IsFeatured, rec.IsSticky, rec.AllowComments,
			nullStr(rec.SEO.Title), nullStr(rec.SEO.Description), nullStr(rec.SEO.CanonicalURL),
		).Scan(&got); err != nil {
			return err
		}
		if err := setTerms(ctx, tx, uid, rec); err != nil {
			return err
		}
		return saveRevision(ctx, tx, uid, rec.Revision)
	}))
}

func (s *PGStore) SetStatus(ctx context.Context, id string, ch StatusChange) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	tag, err := s.db.Exec(ctx, `
		UPDATE posts
		SET status = $3, published_at = $4, status_before_trash = $5, deleted_at = $6
		WHERE id = $1::uuid AND status = $2`,
		uid, string(ch.Expect), string(ch.New), ch.PublishedAt,
		nullStr(string(ch.BeforeTrash)), ch.DeletedAt)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrStale
	}
	return nil
}

func (s *PGStore) PublishDue(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE posts SET status = 'published'
		WHERE status = 'scheduled' AND published_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *PGStore) Delete(ctx context.Context, id string) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	tag, err := s.db.Exec(ctx, `DELETE FROM posts WHERE id = $1::uuid AND status = 'trashed'`, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- kategori, tag, dan revisi di dalam transaksi ---

func setTerms(ctx context.Context, q querier, postID string, rec Record) error {
	cats := nz(rec.CategoryIDs)
	prim := nullStr(rec.PrimaryCategoryID)
	if _, err := q.Exec(ctx,
		`DELETE FROM post_categories WHERE post_id = $1::uuid AND NOT (category_id = ANY($2::text[]::uuid[]))`,
		postID, cats); err != nil {
		return err
	}
	// Kosongkan flag utama lama dulu: unique index "satu utama per artikel"
	// bisa terlanggar di tengah upsert jika kategori utama berganti.
	if _, err := q.Exec(ctx, `
		UPDATE post_categories SET is_primary = false
		WHERE post_id = $1::uuid AND is_primary AND category_id IS DISTINCT FROM $2::uuid`,
		postID, prim); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO post_categories (post_id, category_id, is_primary)
		SELECT $1::uuid, u.id, COALESCE(u.id = $3::uuid, false)
		FROM unnest($2::text[]::uuid[]) AS u(id)
		ON CONFLICT (post_id, category_id) DO UPDATE SET is_primary = EXCLUDED.is_primary`,
		postID, cats, prim); err != nil {
		return err
	}

	tags := nz(rec.TagIDs)
	if _, err := q.Exec(ctx,
		`DELETE FROM post_tags WHERE post_id = $1::uuid AND NOT (tag_id = ANY($2::text[]::uuid[]))`,
		postID, tags); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `
		INSERT INTO post_tags (post_id, tag_id)
		SELECT $1::uuid, u.id FROM unnest($2::text[]::uuid[]) AS u(id)
		ON CONFLICT DO NOTHING`, postID, tags)
	return err
}

func insertRevision(ctx context.Context, q querier, postID string, rev RevisionRecord, autosave bool) error {
	_, err := q.Exec(ctx, `
		INSERT INTO post_revisions (post_id, revision_number, author_id, title, excerpt, content, meta, is_autosave)
		SELECT $1::uuid, COALESCE(max(revision_number), 0) + 1, $2::uuid,
		       $3::text, $4::text, $5::jsonb, $6::jsonb, $7::boolean
		FROM post_revisions WHERE post_id = $1::uuid`,
		postID, nullStr(rev.AuthorID), rev.Title, rev.Excerpt, string(rev.Blocks), string(rev.Meta), autosave)
	return err
}

// saveRevision menyimpan revisi manual (dilewati jika sama dengan revisi
// manual terakhir), membuang autosave lama, dan memangkas revisi lama.
// Pemanggil harus sudah mengunci baris artikel (UPDATE atau INSERT).
func saveRevision(ctx context.Context, q querier, postID string, rev RevisionRecord) error {
	var same bool
	err := q.QueryRow(ctx, `
		SELECT (title = $2 AND excerpt = $3 AND content = $4::jsonb AND meta = $5::jsonb)
		FROM post_revisions
		WHERE post_id = $1::uuid AND NOT is_autosave
		ORDER BY revision_number DESC LIMIT 1`,
		postID, rev.Title, rev.Excerpt, string(rev.Blocks), string(rev.Meta)).Scan(&same)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, derr := q.Exec(ctx,
		`DELETE FROM post_revisions WHERE post_id = $1::uuid AND is_autosave`, postID); derr != nil {
		return derr
	}
	if err == nil && same {
		return nil
	}
	if ierr := insertRevision(ctx, q, postID, rev, false); ierr != nil {
		return ierr
	}
	_, perr := q.Exec(ctx, `
		DELETE FROM post_revisions
		WHERE post_id = $1::uuid AND NOT is_autosave
		  AND revision_number <= (
		      SELECT revision_number FROM post_revisions
		      WHERE post_id = $1::uuid AND NOT is_autosave
		      ORDER BY revision_number DESC OFFSET $2 LIMIT 1)`, postID, MaxRevisions)
	return perr
}

func (s *PGStore) SaveAutosave(ctx context.Context, postID string, rev RevisionRecord) error {
	uid, ok := normUUID(postID)
	if !ok {
		return ErrNotFound
	}
	return mapErr(s.withTx(ctx, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx,
			`SELECT 1 FROM posts WHERE id = $1::uuid FOR UPDATE`, uid).Scan(&one); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM post_revisions WHERE post_id = $1::uuid AND is_autosave`, uid); err != nil {
			return err
		}
		return insertRevision(ctx, tx, uid, rev, true)
	}))
}

func (s *PGStore) ListRevisions(ctx context.Context, postID string, limit int) ([]Revision, error) {
	uid, ok := normUUID(postID)
	if !ok {
		return nil, ErrNotFound
	}
	if limit < 1 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, post_id::text, revision_number, author_id::text, title, excerpt, is_autosave, created_at
		FROM post_revisions WHERE post_id = $1::uuid
		ORDER BY created_at DESC, revision_number DESC LIMIT $2`, uid, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Revision
	for rows.Next() {
		var r Revision
		var author *string
		if err := rows.Scan(&r.ID, &r.PostID, &r.Number, &author, &r.Title, &r.Excerpt, &r.IsAutosave, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.AuthorID = deref(author)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) GetRevision(ctx context.Context, postID string, number int) (*Revision, error) {
	uid, ok := normUUID(postID)
	if !ok {
		return nil, ErrNotFound
	}
	var r Revision
	var author *string
	var content, meta []byte
	err := s.db.QueryRow(ctx, `
		SELECT id::text, post_id::text, revision_number, author_id::text, title, excerpt,
		       content, meta, is_autosave, created_at
		FROM post_revisions WHERE post_id = $1::uuid AND revision_number = $2`, uid, number,
	).Scan(&r.ID, &r.PostID, &r.Number, &author, &r.Title, &r.Excerpt, &content, &meta, &r.IsAutosave, &r.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	r.AuthorID = deref(author)
	r.Blocks = content
	r.Meta = meta
	return &r, nil
}
