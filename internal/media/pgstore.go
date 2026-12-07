package media

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB dipenuhi *pgxpool.Pool.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type rowScanner interface{ Scan(dest ...any) error }

// PGStore mengimplementasikan Store dengan pgx.
type PGStore struct{ db DB }

func NewPGStore(db DB) *PGStore { return &PGStore{db: db} }

var _ Store = (*PGStore)(nil)

// mapErr: 23505 unique_violation (nama folder), 23503 foreign_key_violation
// (folder tidak ada), 23514 check_violation.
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
		case "23503":
			return invalidf("folder tidak ditemukan")
		case "23514":
			return invalidf("data melanggar aturan database (%s)", pe.ConstraintName)
		}
	}
	return err
}

// --- media ---

const mediaCols = `m.id::text, m.folder_id::text, m.uploaded_by::text, m.storage_key,
	m.original_filename, m.mime_type, m.extension, m.size_bytes, m.checksum_sha256,
	m.width, m.height, m.title, m.alt_text, m.caption, m.description,
	m.created_at, m.updated_at`

func scanMedia(r rowScanner) (Media, error) {
	var (
		m                    Media
		folder, uploader     *string
		width, height        *int32
	)
	if err := r.Scan(&m.ID, &folder, &uploader, &m.StorageKey,
		&m.OriginalFilename, &m.MIME, &m.Extension, &m.Size, &m.SHA256,
		&width, &height, &m.Title, &m.Alt, &m.Caption, &m.Description,
		&m.CreatedAt, &m.UpdatedAt); err != nil {
		return Media{}, err
	}
	m.FolderID = deref(folder)
	m.UploadedBy = deref(uploader)
	if width != nil {
		m.Width = int(*width)
	}
	if height != nil {
		m.Height = int(*height)
	}
	return m, nil
}

func (s *PGStore) CreateMedia(ctx context.Context, rec Record) (*Media, error) {
	m, err := scanMedia(s.db.QueryRow(ctx, `
		INSERT INTO media AS m (folder_id, uploaded_by, storage_key, original_filename,
		                        mime_type, extension, size_bytes, checksum_sha256,
		                        width, height, title)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+mediaCols,
		nullStr(rec.FolderID), nullStr(rec.UploadedBy), rec.StorageKey, rec.OriginalFilename,
		rec.MIME, rec.Extension, rec.Size, rec.SHA256,
		rec.Width, rec.Height, rec.Title))
	if err != nil {
		return nil, mapErr(err)
	}
	return &m, nil
}

func (s *PGStore) GetMedia(ctx context.Context, id string) (*Media, error) {
	uid, ok := normUUID(id)
	if !ok {
		return nil, ErrNotFound
	}
	m, err := scanMedia(s.db.QueryRow(ctx,
		`SELECT `+mediaCols+` FROM media m WHERE m.id = $1::uuid AND m.deleted_at IS NULL`, uid))
	if err != nil {
		return nil, mapErr(err)
	}
	return &m, nil
}

func (s *PGStore) ListMedia(ctx context.Context, p ListParams) ([]Media, int64, error) {
	conds := []string{"m.deleted_at IS NULL"}
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	switch p.FolderID {
	case "":
	case "none":
		conds = append(conds, "m.folder_id IS NULL")
	default:
		id, ok := normUUID(p.FolderID)
		if !ok {
			return nil, 0, nil
		}
		conds = append(conds, "m.folder_id = "+arg(id)+"::uuid")
	}
	if q := strings.TrimSpace(p.Search); q != "" {
		a := arg("%" + escapeLike(q) + "%")
		conds = append(conds, "(m.title ILIKE "+a+" ESCAPE '\\' OR m.original_filename ILIKE "+a+" ESCAPE '\\')")
	}
	where := " WHERE " + strings.Join(conds, " AND ")

	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM media m`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit, offset := arg(p.PerPage), arg((p.Page-1)*p.PerPage)
	rows, err := s.db.Query(ctx,
		`SELECT `+mediaCols+` FROM media m`+where+
			` ORDER BY m.created_at DESC, m.id LIMIT `+limit+` OFFSET `+offset, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []Media
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// MediaByIDs memuat banyak media sekaligus (satu query) untuk render.
// ID yang tidak valid atau sudah dihapus diabaikan.
func (s *PGStore) MediaByIDs(ctx context.Context, ids []string) ([]Media, error) {
	clean := make([]string, 0, len(ids))
	for _, raw := range ids {
		if id, ok := normUUID(raw); ok {
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 {
		return nil, nil
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+mediaCols+` FROM media m
		 WHERE m.id = ANY($1::text[]::uuid[]) AND m.deleted_at IS NULL`, clean)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Media
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateMedia(ctx context.Context, id string, in MetaInput) (*Media, error) {
	uid, ok := normUUID(id)
	if !ok {
		return nil, ErrNotFound
	}
	m, err := scanMedia(s.db.QueryRow(ctx, `
		UPDATE media m
		SET title = $2, alt_text = $3, caption = $4, description = $5, folder_id = $6::uuid
		WHERE m.id = $1::uuid AND m.deleted_at IS NULL
		RETURNING `+mediaCols,
		uid, in.Title, in.Alt, in.Caption, in.Description, nullStr(in.FolderID)))
	if err != nil {
		return nil, mapErr(err)
	}
	return &m, nil
}

func (s *PGStore) SoftDeleteMedia(ctx context.Context, id string) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	tag, err := s.db.Exec(ctx,
		`UPDATE media SET deleted_at = now() WHERE id = $1::uuid AND deleted_at IS NULL`, uid)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- folder ---

const folderCols = `f.id::text, f.parent_id::text, f.name,
	(SELECT count(*) FROM media m WHERE m.folder_id = f.id AND m.deleted_at IS NULL),
	f.created_at`

func scanFolder(r rowScanner) (Folder, error) {
	var f Folder
	var parent *string
	if err := r.Scan(&f.ID, &parent, &f.Name, &f.MediaCount, &f.CreatedAt); err != nil {
		return Folder{}, err
	}
	f.ParentID = deref(parent)
	return f, nil
}

func (s *PGStore) ListFolders(ctx context.Context) ([]Folder, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+folderCols+` FROM media_folders f ORDER BY lower(f.name), f.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Folder
	for rows.Next() {
		f, err := scanFolder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *PGStore) GetFolder(ctx context.Context, id string) (*Folder, error) {
	uid, ok := normUUID(id)
	if !ok {
		return nil, ErrNotFound
	}
	f, err := scanFolder(s.db.QueryRow(ctx,
		`SELECT `+folderCols+` FROM media_folders f WHERE f.id = $1::uuid`, uid))
	if err != nil {
		return nil, mapErr(err)
	}
	return &f, nil
}

func (s *PGStore) CreateFolder(ctx context.Context, parentID, name, createdBy string) (*Folder, error) {
	var id string
	err := s.db.QueryRow(ctx, `
		INSERT INTO media_folders (parent_id, name, created_by)
		VALUES ($1::uuid, $2, $3::uuid)
		RETURNING id::text`,
		nullStr(parentID), name, nullStr(createdBy)).Scan(&id)
	if err != nil {
		return nil, mapErr(err)
	}
	return s.GetFolder(ctx, id)
}

func (s *PGStore) RenameFolder(ctx context.Context, id, name string) (*Folder, error) {
	uid, ok := normUUID(id)
	if !ok {
		return nil, ErrNotFound
	}
	tag, err := s.db.Exec(ctx,
		`UPDATE media_folders SET name = $2 WHERE id = $1::uuid`, uid, name)
	if err != nil {
		return nil, mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetFolder(ctx, uid)
}

func (s *PGStore) DeleteFolder(ctx context.Context, id string) error {
	uid, ok := normUUID(id)
	if !ok {
		return ErrNotFound
	}
	tag, err := s.db.Exec(ctx, `DELETE FROM media_folders WHERE id = $1::uuid`, uid)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}