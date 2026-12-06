// Package rbac berisi role, permission, dan otorisasi berbasis role.
package rbac

import (
	"context"
	"errors"
)

var (
	ErrForbidden         = errors.New("rbac: forbidden")
	ErrNotFound          = errors.New("rbac: not found")
	ErrConflict          = errors.New("rbac: conflict")
	ErrProtectedRole     = errors.New("rbac: protected role")
	ErrRoleInUse         = errors.New("rbac: role is in use")
	ErrLastSuperAdmin    = errors.New("rbac: cannot remove the last super admin")
	ErrUnknownPermission = errors.New("rbac: unknown permission")
	ErrInvalidInput      = errors.New("rbac: invalid input")
)

// Role adalah sebuah role. MemberCount hanya terisi oleh ListRoles.
type Role struct {
	ID          string
	Slug        string
	Name        string
	Description string
	IsSystem    bool
	MemberCount int64
}

// Permission adalah satu izin granular, mis. posts.edit.
type Permission struct {
	ID          string
	Key         string
	Description string
	Group       string
}

// Store adalah akses data yang dibutuhkan Service.
type Store interface {
	// InTx menjalankan fn dalam satu transaksi (commit jika nil, rollback jika error).
	InTx(ctx context.Context, fn func(Store) error) error

	UserRoleSlugs(ctx context.Context, userID string) ([]string, error)
	UserPermissionKeys(ctx context.Context, userID string) ([]string, error)

	ListRoles(ctx context.Context) ([]Role, error)
	GetRole(ctx context.Context, id string) (*Role, error)
	CreateRole(ctx context.Context, slug, name, description string) (*Role, error)
	UpdateRole(ctx context.Context, id, name, description string) (*Role, error)
	DeleteRole(ctx context.Context, id string) error

	ListPermissions(ctx context.Context) ([]Permission, error)
	RolePermissionKeys(ctx context.Context, roleID string) ([]string, error)
	// SetRolePermissions mengganti seluruh permission role; panggil di dalam InTx.
	SetRolePermissions(ctx context.Context, roleID string, permissionIDs []string) error

	AssignRole(ctx context.Context, userID, roleID, assignedBy string) error
	RemoveRole(ctx context.Context, userID, roleID string) error
	CountSuperAdmins(ctx context.Context) (int64, error)
	LockSuperAdminRole(ctx context.Context) error
}
