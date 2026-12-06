package rbac

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// RoleInput adalah data pembuatan/pembaruan role. Slug hanya dipakai saat membuat.
type RoleInput struct {
	Slug        string
	Name        string
	Description string
}

// Service berisi logika manajemen role dan penugasan role.
type Service struct {
	store Store
	log   *slog.Logger
}

func NewService(store Store, log *slog.Logger) *Service {
	return &Service{store: store, log: log}
}

// NewAccess membuat Access untuk satu pengguna (satu request).
func (s *Service) NewAccess(userID string) *Access {
	return &Access{svc: s, userID: userID}
}

func (s *Service) loadUser(ctx context.Context, userID string) (bool, map[string]struct{}, error) {
	slugs, err := s.store.UserRoleSlugs(ctx, userID)
	if err != nil {
		return false, nil, err
	}
	if contains(slugs, SuperAdminSlug) {
		return true, nil, nil // bypass: tidak perlu memuat permission
	}
	keys, err := s.store.UserPermissionKeys(ctx, userID)
	if err != nil {
		return false, nil, err
	}
	perms := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		perms[k] = struct{}{}
	}
	return false, perms, nil
}

// --- membaca ---

func (s *Service) ListRoles(ctx context.Context, actor *Access) ([]Role, error) {
	if err := actor.RequireAny(ctx, PermRolesManage, PermUsersManage); err != nil {
		return nil, err
	}
	return s.store.ListRoles(ctx)
}

func (s *Service) ListPermissions(ctx context.Context, actor *Access) ([]Permission, error) {
	if err := actor.Require(ctx, PermRolesManage); err != nil {
		return nil, err
	}
	return s.store.ListPermissions(ctx)
}

func (s *Service) RolePermissionKeys(ctx context.Context, actor *Access, roleID string) ([]string, error) {
	if err := actor.Require(ctx, PermRolesManage); err != nil {
		return nil, err
	}
	return s.store.RolePermissionKeys(ctx, roleID)
}

// --- role ---

func (s *Service) CreateRole(ctx context.Context, actor *Access, in RoleInput) (*Role, error) {
	if err := actor.Require(ctx, PermRolesManage); err != nil {
		return nil, err
	}
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if err := validateRoleInput(in, true); err != nil {
		return nil, err
	}
	return s.store.CreateRole(ctx, in.Slug, in.Name, in.Description)
}

func (s *Service) UpdateRole(ctx context.Context, actor *Access, id string, in RoleInput) (*Role, error) {
	if err := actor.Require(ctx, PermRolesManage); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if err := validateRoleInput(in, false); err != nil {
		return nil, err
	}
	role, err := s.store.GetRole(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireEditable(ctx, actor, role); err != nil {
		return nil, err
	}
	return s.store.UpdateRole(ctx, id, in.Name, in.Description)
}

func (s *Service) DeleteRole(ctx context.Context, actor *Access, id string) error {
	if err := actor.Require(ctx, PermRolesManage); err != nil {
		return err
	}
	role, err := s.store.GetRole(ctx, id)
	if err != nil {
		return err
	}
	if role.IsSystem {
		return ErrProtectedRole
	}
	if err := s.requireEditable(ctx, actor, role); err != nil {
		return err
	}
	if err := s.store.DeleteRole(ctx, id); err != nil {
		if errors.Is(err, ErrProtectedRole) { // FK RESTRICT: masih punya anggota
			return ErrRoleInUse
		}
		return err
	}
	return nil
}

// SetRolePermissions mengganti seluruh permission sebuah role.
func (s *Service) SetRolePermissions(ctx context.Context, actor *Access, roleID string, keys []string) error {
	if err := actor.Require(ctx, PermRolesManage); err != nil {
		return err
	}
	role, err := s.store.GetRole(ctx, roleID)
	if err != nil {
		return err
	}
	if role.Slug == SuperAdminSlug {
		return ErrProtectedRole
	}
	if role.IsSystem && !actor.IsSuperAdmin(ctx) {
		return ErrForbidden
	}

	all, err := s.store.ListPermissions(ctx)
	if err != nil {
		return err
	}
	idByKey := make(map[string]string, len(all))
	for _, p := range all {
		idByKey[p.Key] = p.ID
	}

	seen := make(map[string]struct{}, len(keys))
	var ids, norm []string
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		id, ok := idByKey[k]
		if !ok {
			return fmt.Errorf("%w: %s", ErrUnknownPermission, k)
		}
		seen[k] = struct{}{}
		ids = append(ids, id)
		norm = append(norm, k)
	}

	// Plafon: aktor harus memegang semua permission lama DAN baru.
	current, err := s.store.RolePermissionKeys(ctx, roleID)
	if err != nil {
		return err
	}
	ceiling := append(append([]string{}, current...), norm...)
	if err := actor.RequireAll(ctx, ceiling); err != nil {
		return err
	}

	return s.store.InTx(ctx, func(tx Store) error {
		return tx.SetRolePermissions(ctx, roleID, ids)
	})
}

// --- penugasan role ---

func (s *Service) AssignRole(ctx context.Context, actor *Access, userID, roleID string) error {
	if err := actor.Require(ctx, PermUsersManage); err != nil {
		return err
	}
	role, err := s.store.GetRole(ctx, roleID)
	if err != nil {
		return err
	}
	if err := s.authorizeUserRoleChange(ctx, actor, userID, role); err != nil {
		return err
	}
	return s.store.InTx(ctx, func(tx Store) error {
		return tx.AssignRole(ctx, userID, roleID, actor.UserID())
	})
}

func (s *Service) RemoveRole(ctx context.Context, actor *Access, userID, roleID string) error {
	if err := actor.Require(ctx, PermUsersManage); err != nil {
		return err
	}
	role, err := s.store.GetRole(ctx, roleID)
	if err != nil {
		return err
	}
	if err := s.authorizeUserRoleChange(ctx, actor, userID, role); err != nil {
		return err
	}

	if role.Slug != SuperAdminSlug {
		return s.store.InTx(ctx, func(tx Store) error {
			return tx.RemoveRole(ctx, userID, roleID)
		})
	}

	// Mencabut Super Admin: serialisasi dengan kunci agar dua pencabutan
	// bersamaan tidak menyisakan nol Super Admin.
	err = s.store.InTx(ctx, func(tx Store) error {
		if err := tx.LockSuperAdminRole(ctx); err != nil {
			return err
		}
		slugs, err := tx.UserRoleSlugs(ctx, userID)
		if err != nil {
			return err
		}
		if !contains(slugs, SuperAdminSlug) {
			return nil // pengguna memang bukan Super Admin
		}
		n, err := tx.CountSuperAdmins(ctx)
		if err != nil {
			return err
		}
		if n <= 1 {
			return ErrLastSuperAdmin
		}
		return tx.RemoveRole(ctx, userID, roleID)
	})
	if errors.Is(err, ErrProtectedRole) { // trigger database sebagai lapisan kedua
		return ErrLastSuperAdmin
	}
	return err
}

// --- aturan bersama ---

// requireEditable: role sistem hanya untuk Super Admin; selain itu aktor
// harus memegang semua permission role tersebut (tidak boleh mengubah role
// yang lebih berkuasa dari dirinya).
func (s *Service) requireEditable(ctx context.Context, actor *Access, role *Role) error {
	if actor.IsSuperAdmin(ctx) {
		return nil
	}
	if role.IsSystem {
		return ErrForbidden
	}
	keys, err := s.store.RolePermissionKeys(ctx, role.ID)
	if err != nil {
		return err
	}
	return actor.RequireAll(ctx, keys)
}

// authorizeUserRoleChange mencegah eskalasi hak saat memberi/mencabut role.
func (s *Service) authorizeUserRoleChange(ctx context.Context, actor *Access, userID string, role *Role) error {
	if actor.IsSuperAdmin(ctx) {
		return nil
	}
	if role.Slug == SuperAdminSlug {
		return ErrForbidden
	}
	targetRoles, err := s.store.UserRoleSlugs(ctx, userID)
	if err != nil {
		return err
	}
	if contains(targetRoles, SuperAdminSlug) {
		return ErrForbidden // hanya Super Admin yang boleh menyentuh Super Admin
	}
	keys, err := s.store.RolePermissionKeys(ctx, role.ID)
	if err != nil {
		return err
	}
	return actor.RequireAll(ctx, keys)
}

func validateRoleInput(in RoleInput, requireSlug bool) error {
	if requireSlug {
		if len(in.Slug) < 2 || len(in.Slug) > 40 || !slugRe.MatchString(in.Slug) {
			return fmt.Errorf("%w: slug harus 2-40 karakter huruf kecil, angka, dan tanda hubung", ErrInvalidInput)
		}
	}
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 60 {
		return fmt.Errorf("%w: nama harus 1-60 karakter", ErrInvalidInput)
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		return fmt.Errorf("%w: deskripsi maksimal 500 karakter", ErrInvalidInput)
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
