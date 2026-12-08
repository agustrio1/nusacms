package pages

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
		case pe.Code == "23505" && pe.ConstraintName == "pages_slug_key":
			return ErrConflict
		case pe.Code == "23503":
			return invalidf("halaman induk atau gambar yang dipilih tidak ditemukan")
		case pe.Code == "23514" && strings.Contains(pe.Message, "cycle"):
			return invalidf("hierarki halaman membentuk siklus")
		case pe.Code == "23514":
			return invalidf("data melanggar aturan database (%s)", pe.ConstraintName)
		}
	}
	return err
}

const pageCols = `p.id::text, p.parent_id::text, p.author_id::text, p.title, p.slug::text,
	p.template, p.menu_order, p.status, p.status_before_trash, p.featured_media_id::text,
	p.seo_title, p.seo_description, p.canonical_url,
	p.published_at, p.created_at, p.updated_at, p.deleted_at,
	p.content, p.content_html, p.meta`

func scanPage(r rowScanner) (Page, error) {
	var (
		p                                        Page
		status                                   string
		parent, before, media, seoT, seoD, canon *string
		content, meta                            []byte
	)
	if err := r.Scan(&p.ID, &parent, &p.AuthorID, &p.Title, &p.Slug,
		&p.Template, &p.MenuOrder, &status, &before, &media,
		&seoT, &seoD, &canon,
		&p.PublishedAt, &p.CreatedAt, &p.UpdatedAt, &p.DeletedAt,
		&content, &p.ContentHTML, &meta); err != nil {
		return Page{}, err
	}
	p.ParentID = deref(parent)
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

const nodeCols = `p.id::text, p.parent_id::text, p.author_id::text, p.title, p.slug::text,
	p.template, p.menu_order, p.status, p.updated_at`

func scanNode(r rowScanner) (Node, error) {
	var (
		n      Node
		parent *string
		status string
	)
	if err := r.Scan(&n.ID, &parent, &n.AuthorID, &n.Title, &n.Slug,
		&n.Template, &n.MenuOrder, &status, &n.UpdatedAt); err != nil {
		return Node{}, err
	}
	n.ParentID = deref(parent)
	n.Status = Status(status)
	return n, nil
}

func (s *PGStore) Get(ctx context.Context, id string) (*Page, error) {
	uid, ok := normUUID(id)
	if !ok {
		return nil, ErrNotFound
	}
	p, err := scanPage(s.db.QueryRow(ctx,
		`SELECT `+pageCols+` FROM pages p WHERE p.id = $1::uuid`, uid))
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
		SELECT EXISTS (SELECT 1 FROM pages
		               WHERE slug = $1::citext AND ($2::uuid IS NULL OR id <> $2::uuid))`,
		slug, except).Scan(&taken)
	return taken, err
}

func (s *PGStore) List(ctx context.Context, p ListParams) ([]Node, error) {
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
			return nil, nil
		}
		conds = append(conds, "p.author_id = "+arg(id)+"::uuid")
	}
	if q := strings.TrimSpace(p.Search); q != "" {
		a := arg(q)
		b := arg("%" + escapeLike(q) + "%")
		conds = append(conds, "(p.search_vector @@ plainto_tsquery('simple', "+a+") OR p.title ILIKE "+b+" ESCAPE '\\')")
	}
	where := " WHERE " + strings.Join(conds, " AND ")
	limit := arg(MaxListed + 1)

	rows, err := s.db.Query(ctx,
		`SELECT `+nodeCols+` FROM pages p`+where+
			` ORDER BY p.menu_order, lower(p.title), p.id LIMIT `+limit, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Tree memuat semua halaman (versi ringan, termasuk sampah) untuk validasi
// hierarki dan pilihan induk.
func (s *PGStore) Tree(ctx context.Context) ([]Node, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+nodeCols+` FROM pages p ORDER BY p.menu_order, lower(p.title), p.id LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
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
		SELECT status, count(*) FROM pages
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

func (s *PGStore) Create(ctx context.Context, rec Record) (string, error) {
	var id string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO pages (author_id, parent_id, title, slug, template, menu_order,
			                   content, content_html, featured_media_id,
			                   seo_title, seo_description, canonical_url)
			VALUES ($1::uuid, $2::uuid, $3, $4::citext, $5, $6,
			        $7::jsonb, $8, $9::uuid, $10, $11, $12)
			RETURNING id::text`,
			rec.AuthorID, nullStr(rec.ParentID), rec.Title, rec.Slug, rec.Template, rec.MenuOrder,
			string(rec.Blocks), rec.ContentHTML, nullStr(rec.FeaturedMediaID),
			nullStr(rec.SEO.Title), nullStr(rec.SEO.Description), nullStr(rec.SEO.CanonicalURL),
		).Scan(&id); err != nil {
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
			UPDATE pages
			SET parent_id = $2::uuid, title = $3, slug = $4::citext, template = $5, menu_order = $6,
			    content = $7::jsonb, content_html = $8, featured_media_id = $9::uuid,
			    seo_title = $10, seo_description = $11, canonical_url = $12
			WHERE id = $1::uuid AND status <> 'trashed'
			RETURNING id::text`,
			uid, nullStr(rec.ParentID), rec.Title, rec.Slug, rec.Template, rec.MenuOrder,
			string(rec.Blocks), rec.ContentHTML, nullStr(rec.FeaturedMediaID),
			nullStr(rec.SEO.Title), nullStr(rec.SEO.Description), nullStr(rec.SEO.CanonicalURL),
		).Scan(&got); err != nil {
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
	var pub, del *time.Time = ch.PublishedAt, ch.DeletedAt
	tag, err := s.db.Exec(ctx, `
		UPDATE pages
		SET status = $3, published_at = $4, status_before_trash = $5, deleted_at = $6
		WHERE id = $1::uuid AND status = $2`,
		uid, string(ch.Expect), string(ch.New), pub,
		nullStr(string(ch.BeforeTrash)), del)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrStale
	}
	return nil
}

func (s *PGStore) Delete(ctx context.Context, id string) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	tag, err := s.db.Exec(ctx, `DELETE FROM pages WHERE id = $1::uuid AND status = 'trashed'`, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- revisi ---

func insertRevision(ctx context.Context, q querier, pageID string, rev RevisionRecord, autosave bool) error {
	_, err := q.Exec(ctx, `
		INSERT INTO page_revisions (page_id, revision_number, author_id, title, content, meta, is_autosave)
		SELECT $1::uuid, COALESCE(max(revision_number), 0) + 1, $2::uuid,
		       $3::text, $4::jsonb, $5::jsonb, $6::boolean
		FROM page_revisions WHERE page_id = $1::uuid`,
		pageID, nullStr(rev.AuthorID), rev.Title, string(rev.Blocks), string(rev.Meta), autosave)
	return err
}

// saveRevision menyimpan revisi manual (dilewati jika sama dengan revisi
// manual terakhir), membuang autosave lama, dan memangkas revisi lama.
// Pemanggil harus sudah mengunci baris halaman (UPDATE atau INSERT).
func saveRevision(ctx context.Context, q querier, pageID string, rev RevisionRecord) error {
	var same bool
	err := q.QueryRow(ctx, `
		SELECT (title = $2 AND content = $3::jsonb AND meta = $4::jsonb)
		FROM page_revisions
		WHERE page_id = $1::uuid AND NOT is_autosave
		ORDER BY revision_number DESC LIMIT 1`,
		pageID, rev.Title, string(rev.Blocks), string(rev.Meta)).Scan(&same)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, derr := q.Exec(ctx,
		`DELETE FROM page_revisions WHERE page_id = $1::uuid AND is_autosave`, pageID); derr != nil {
		return derr
	}
	if err == nil && same {
		return nil
	}
	if ierr := insertRevision(ctx, q, pageID, rev, false); ierr != nil {
		return ierr
	}
	_, perr := q.Exec(ctx, `
		DELETE FROM page_revisions
		WHERE page_id = $1::uuid AND NOT is_autosave
		  AND revision_number <= (
		      SELECT revision_number FROM page_revisions
		      WHERE page_id = $1::uuid AND NOT is_autosave
		      ORDER BY revision_number DESC OFFSET $2 LIMIT 1)`, pageID, MaxRevisions)
	return perr
}

func (s *PGStore) SaveAutosave(ctx context.Context, pageID string, rev RevisionRecord) error {
	uid, ok := normUUID(pageID)
	if !ok {
		return ErrNotFound
	}
	return mapErr(s.withTx(ctx, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx,
			`SELECT 1 FROM pages WHERE id = $1::uuid FOR UPDATE`, uid).Scan(&one); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM page_revisions WHERE page_id = $1::uuid AND is_autosave`, uid); err != nil {
			return err
		}
		return insertRevision(ctx, tx, uid, rev, true)
	}))
}

func (s *PGStore) ListRevisions(ctx context.Context, pageID string, limit int) ([]Revision, error) {
	uid, ok := normUUID(pageID)
	if !ok {
		return nil, ErrNotFound
	}
	if limit < 1 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, page_id::text, revision_number, author_id::text, title, is_autosave, created_at
		FROM page_revisions WHERE page_id = $1::uuid
		ORDER BY created_at DESC, revision_number DESC LIMIT $2`, uid, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Revision
	for rows.Next() {
		var r Revision
		var author *string
		if err := rows.Scan(&r.ID, &r.PageID, &r.Number, &author, &r.Title, &r.IsAutosave, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.AuthorID = deref(author)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) GetRevision(ctx context.Context, pageID string, number int) (*Revision, error) {
	uid, ok := normUUID(pageID)
	if !ok {
		return nil, ErrNotFound
	}
	var r Revision
	var author *string
	var content, meta []byte
	err := s.db.QueryRow(ctx, `
		SELECT id::text, page_id::text, revision_number, author_id::text, title,
		       content, meta, is_autosave, created_at
		FROM page_revisions WHERE page_id = $1::uuid AND revision_number = $2`, uid, number,
	).Scan(&r.ID, &r.PageID, &r.Number, &author, &r.Title, &content, &meta, &r.IsAutosave, &r.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	r.AuthorID = deref(author)
	r.Blocks = content
	r.Meta = meta
	return &r, nil
}
