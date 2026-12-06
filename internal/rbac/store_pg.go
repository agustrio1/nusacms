package rbac

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"nusacms/internal/database/sqlc"
)

// DB adalah koneksi yang dibutuhkan PGStore (*pgxpool.Pool memenuhinya).
type DB interface {
	sqlc.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// PGStore mengimplementasikan Store dengan sqlc.
type PGStore struct {
	db   DB
	q    *sqlc.Queries
	inTx bool
}

func NewPGStore(db DB) *PGStore {
	return &PGStore{db: db, q: sqlc.New(db)}
}

var _ Store = (*PGStore)(nil)

func (s *PGStore) InTx(ctx context.Context, fn func(Store) error) error {
	if s.inTx {
		return fn(s)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op setelah Commit
	if err := fn(&PGStore{q: sqlc.New(tx), inTx: true}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) UserRoleSlugs(ctx context.Context, userID string) ([]string, error) {
	uid, err := toUUID(userID)
	if err != nil {
		return nil, ErrNotFound
	}
	rows, err := s.q.ListUserRoles(ctx, uid)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Slug)
	}
	return out, nil
}

func (s *PGStore) UserPermissionKeys(ctx context.Context, userID string) ([]string, error) {
	uid, err := toUUID(userID)
	if err != nil {
		return nil, ErrNotFound
	}
	keys, err := s.q.ListUserPermissionKeys(ctx, uid)
	return keys, mapErr(err)
}

func (s *PGStore) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.q.ListRoles(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]Role, 0, len(rows))
	for _, r := range rows {
		out = append(out, Role{
			ID:          uuidString(r.ID),
			Slug:        r.Slug,
			Name:        r.Name,
			Description: r.Description,
			IsSystem:    r.IsSystem,
			MemberCount: r.MemberCount,
		})
	}
	return out, nil
}

func (s *PGStore) GetRole(ctx context.Context, id string) (*Role, error) {
	uid, err := toUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := s.q.GetRoleByID(ctx, uid)
	if err != nil {
		return nil, mapErr(err)
	}
	r := roleFromRow(row)
	return &r, nil
}

func (s *PGStore) CreateRole(ctx context.Context, slug, name, description string) (*Role, error) {
	row, err := s.q.CreateRole(ctx, sqlc.CreateRoleParams{Slug: slug, Name: name, Description: description})
	if err != nil {
		return nil, mapErr(err)
	}
	r := roleFromRow(row)
	return &r, nil
}

func (s *PGStore) UpdateRole(ctx context.Context, id, name, description string) (*Role, error) {
	uid, err := toUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := s.q.UpdateRole(ctx, sqlc.UpdateRoleParams{ID: uid, Name: name, Description: description})
	if err != nil {
		return nil, mapErr(err)
	}
	r := roleFromRow(row)
	return &r, nil
}

func (s *PGStore) DeleteRole(ctx context.Context, id string) error {
	uid, err := toUUID(id)
	if err != nil {
		return ErrNotFound
	}
	return mapErr(s.q.DeleteRole(ctx, uid))
}

func (s *PGStore) ListPermissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.q.ListPermissions(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]Permission, 0, len(rows))
	for _, p := range rows {
		out = append(out, Permission{
			ID:          uuidString(p.ID),
			Key:         p.Key,
			Description: p.Description,
			Group:       p.GroupName,
		})
	}
	return out, nil
}

func (s *PGStore) RolePermissionKeys(ctx context.Context, roleID string) ([]string, error) {
	uid, err := toUUID(roleID)
	if err != nil {
		return nil, ErrNotFound
	}
	keys, err := s.q.ListRolePermissionKeys(ctx, uid)
	return keys, mapErr(err)
}

func (s *PGStore) SetRolePermissions(ctx context.Context, roleID string, permissionIDs []string) error {
	rid, err := toUUID(roleID)
	if err != nil {
		return ErrNotFound
	}
	if err := s.q.ClearRolePermissions(ctx, rid); err != nil {
		return mapErr(err)
	}
	for _, id := range permissionIDs {
		pid, err := toUUID(id)
		if err != nil {
			return ErrNotFound
		}
		if err := s.q.AddRolePermission(ctx, sqlc.AddRolePermissionParams{RoleID: rid, PermissionID: pid}); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (s *PGStore) AssignRole(ctx context.Context, userID, roleID, assignedBy string) error {
	uid, err := toUUID(userID)
	if err != nil {
		return ErrNotFound
	}
	rid, err := toUUID(roleID)
	if err != nil {
		return ErrNotFound
	}
	var by pgtype.UUID // NULL jika kosong
	if assignedBy != "" {
		if by, err = toUUID(assignedBy); err != nil {
			return ErrNotFound
		}
	}
	return mapErr(s.q.AssignRoleToUser(ctx, sqlc.AssignRoleToUserParams{UserID: uid, RoleID: rid, AssignedBy: by}))
}

func (s *PGStore) RemoveRole(ctx context.Context, userID, roleID string) error {
	uid, err := toUUID(userID)
	if err != nil {
		return ErrNotFound
	}
	rid, err := toUUID(roleID)
	if err != nil {
		return ErrNotFound
	}
	return mapErr(s.q.RemoveRoleFromUser(ctx, sqlc.RemoveRoleFromUserParams{UserID: uid, RoleID: rid}))
}

func (s *PGStore) CountSuperAdmins(ctx context.Context) (int64, error) {
	n, err := s.q.CountSuperAdmins(ctx)
	return n, mapErr(err)
}

func (s *PGStore) LockSuperAdminRole(ctx context.Context) error {
	_, err := s.q.LockSuperAdminRole(ctx)
	return mapErr(err)
}

// --- konversi ---

// mapErr menerjemahkan error database ke error domain.
// 23505 = unique_violation, 23001 = restrict_violation (FK RESTRICT / trigger proteksi).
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
		case "23001":
			return ErrProtectedRole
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

func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func roleFromRow(r sqlc.Role) Role {
	return Role{
		ID:          uuidString(r.ID),
		Slug:        r.Slug,
		Name:        r.Name,
		Description: r.Description,
		IsSystem:    r.IsSystem,
	}
}
