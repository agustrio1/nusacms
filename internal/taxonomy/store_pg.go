package taxonomy

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"nusacms/internal/database/sqlc"
)

// PGStore mengimplementasikan Store dengan sqlc.
type PGStore struct {
	q *sqlc.Queries
}

func NewPGStore(db sqlc.DBTX) *PGStore {
	return &PGStore{q: sqlc.New(db)}
}

var _ Store = (*PGStore)(nil)

// --- kategori ---

func (s *PGStore) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.q.ListCategories(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, Category{
			ID:          uuidString(r.ID),
			ParentID:    uuidString(r.ParentID),
			Name:        r.Name,
			Slug:        r.Slug,
			Description: r.Description,
			SEO:         SEO{Title: textStr(r.SeoTitle), Description: textStr(r.SeoDescription), CanonicalURL: textStr(r.CanonicalUrl)},
			SortOrder:   int(r.SortOrder),
			PostCount:   r.PostCount,
			CreatedAt:   r.CreatedAt.Time,
			UpdatedAt:   r.UpdatedAt.Time,
		})
	}
	return out, nil
}

func (s *PGStore) GetCategory(ctx context.Context, id string) (*Category, error) {
	uid, err := toUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := s.q.GetCategoryByID(ctx, uid)
	if err != nil {
		return nil, mapErr(err)
	}
	c := categoryFromModel(row)
	return &c, nil
}

func (s *PGStore) CategorySlugTaken(ctx context.Context, slug, exceptID string) (bool, error) {
	except, err := optUUID(exceptID)
	if err != nil {
		return false, ErrInvalidInput
	}
	taken, err := s.q.CategorySlugExists(ctx, sqlc.CategorySlugExistsParams{Slug: slug, ExceptID: except})
	return taken, mapErr(err)
}

func (s *PGStore) CreateCategory(ctx context.Context, in CategoryInput) (*Category, error) {
	parent, err := optUUID(in.ParentID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	row, err := s.q.CreateCategory(ctx, sqlc.CreateCategoryParams{
		ParentID:       parent,
		Name:           in.Name,
		Slug:           in.Slug,
		Description:    in.Description,
		SeoTitle:       optText(in.SEO.Title),
		SeoDescription: optText(in.SEO.Description),
		CanonicalUrl:   optText(in.SEO.CanonicalURL),
		SortOrder:      int32(in.SortOrder),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	c := categoryFromModel(row)
	return &c, nil
}

func (s *PGStore) UpdateCategory(ctx context.Context, id string, in CategoryInput) (*Category, error) {
	uid, err := toUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	parent, err := optUUID(in.ParentID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	row, err := s.q.UpdateCategory(ctx, sqlc.UpdateCategoryParams{
		ID:             uid,
		ParentID:       parent,
		Name:           in.Name,
		Slug:           in.Slug,
		Description:    in.Description,
		SeoTitle:       optText(in.SEO.Title),
		SeoDescription: optText(in.SEO.Description),
		CanonicalUrl:   optText(in.SEO.CanonicalURL),
		SortOrder:      int32(in.SortOrder),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	c := categoryFromModel(row)
	return &c, nil
}

func (s *PGStore) DeleteCategory(ctx context.Context, id string) error {
	uid, err := toUUID(id)
	if err != nil {
		return ErrNotFound
	}
	return mapErr(s.q.DeleteCategory(ctx, uid))
}

// --- tag ---

func (s *PGStore) ListTags(ctx context.Context, search string, limit, offset int) ([]Tag, error) {
	rows, err := s.q.ListTags(ctx, sqlc.ListTagsParams{
		Search:     optText(search),
		PageLimit:  int32(limit),
		PageOffset: int32(offset),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]Tag, 0, len(rows))
	for _, r := range rows {
		out = append(out, Tag{
			ID:          uuidString(r.ID),
			Name:        r.Name,
			Slug:        r.Slug,
			Description: r.Description,
			SEO:         SEO{Title: textStr(r.SeoTitle), Description: textStr(r.SeoDescription), CanonicalURL: textStr(r.CanonicalUrl)},
			PostCount:   r.PostCount,
			CreatedAt:   r.CreatedAt.Time,
			UpdatedAt:   r.UpdatedAt.Time,
		})
	}
	return out, nil
}

func (s *PGStore) CountTags(ctx context.Context, search string) (int64, error) {
	n, err := s.q.CountTags(ctx, optText(search))
	return n, mapErr(err)
}

func (s *PGStore) GetTag(ctx context.Context, id string) (*Tag, error) {
	uid, err := toUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := s.q.GetTagByID(ctx, uid)
	if err != nil {
		return nil, mapErr(err)
	}
	t := tagFromModel(row)
	return &t, nil
}

func (s *PGStore) TagsByNames(ctx context.Context, lowerNames []string) ([]Tag, error) {
	rows, err := s.q.ListTagsByNames(ctx, lowerNames)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]Tag, 0, len(rows))
	for _, r := range rows {
		out = append(out, tagFromModel(r))
	}
	return out, nil
}

func (s *PGStore) TagSlugTaken(ctx context.Context, slug, exceptID string) (bool, error) {
	except, err := optUUID(exceptID)
	if err != nil {
		return false, ErrInvalidInput
	}
	taken, err := s.q.TagSlugExists(ctx, sqlc.TagSlugExistsParams{Slug: slug, ExceptID: except})
	return taken, mapErr(err)
}

func (s *PGStore) CreateTag(ctx context.Context, in TagInput) (*Tag, error) {
	row, err := s.q.CreateTag(ctx, sqlc.CreateTagParams{
		Name:           in.Name,
		Slug:           in.Slug,
		Description:    in.Description,
		SeoTitle:       optText(in.SEO.Title),
		SeoDescription: optText(in.SEO.Description),
		CanonicalUrl:   optText(in.SEO.CanonicalURL),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	t := tagFromModel(row)
	return &t, nil
}

func (s *PGStore) UpdateTag(ctx context.Context, id string, in TagInput) (*Tag, error) {
	uid, err := toUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := s.q.UpdateTag(ctx, sqlc.UpdateTagParams{
		ID:             uid,
		Name:           in.Name,
		Slug:           in.Slug,
		Description:    in.Description,
		SeoTitle:       optText(in.SEO.Title),
		SeoDescription: optText(in.SEO.Description),
		CanonicalUrl:   optText(in.SEO.CanonicalURL),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	t := tagFromModel(row)
	return &t, nil
}

func (s *PGStore) DeleteTag(ctx context.Context, id string) error {
	uid, err := toUUID(id)
	if err != nil {
		return ErrNotFound
	}
	return mapErr(s.q.DeleteTag(ctx, uid))
}

// --- konversi ---

// mapErr: 23505 unique_violation, 23514 check_violation (trigger siklus),
// 23503 foreign_key_violation (induk tidak ada).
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
		case "23505":
			return ErrConflict
		case "23514":
			return ErrCycle
		case "23503":
			return ErrInvalidInput
		}
	}
	return err
}

func toUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return u, fmt.Errorf("invalid uuid: %w", err)
	}
	return u, nil
}

// optUUID: string kosong menjadi NULL.
func optUUID(s string) (pgtype.UUID, error) {
	if s == "" {
		return pgtype.UUID{}, nil
	}
	return toUUID(s)
}

func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func optText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func textStr(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

func categoryFromModel(m sqlc.Category) Category {
	return Category{
		ID:          uuidString(m.ID),
		ParentID:    uuidString(m.ParentID),
		Name:        m.Name,
		Slug:        m.Slug,
		Description: m.Description,
		SEO:         SEO{Title: textStr(m.SeoTitle), Description: textStr(m.SeoDescription), CanonicalURL: textStr(m.CanonicalUrl)},
		SortOrder:   int(m.SortOrder),
		CreatedAt:   m.CreatedAt.Time,
		UpdatedAt:   m.UpdatedAt.Time,
	}
}

func tagFromModel(m sqlc.Tag) Tag {
	return Tag{
		ID:          uuidString(m.ID),
		Name:        m.Name,
		Slug:        m.Slug,
		Description: m.Description,
		SEO:         SEO{Title: textStr(m.SeoTitle), Description: textStr(m.SeoDescription), CanonicalURL: textStr(m.CanonicalUrl)},
		CreatedAt:   m.CreatedAt.Time,
		UpdatedAt:   m.UpdatedAt.Time,
	}
}
