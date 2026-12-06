package rbac

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
)

type fakeStore struct {
	roles     map[string]*Role
	rolePerms map[string][]string
	perms     []Permission
	userRoles map[string][]string
	seq       int
}

func newFake() *fakeStore {
	f := &fakeStore{
		roles:     map[string]*Role{},
		rolePerms: map[string][]string{},
		userRoles: map[string][]string{},
	}
	f.roles["r-super"] = &Role{ID: "r-super", Slug: SuperAdminSlug, Name: "Super Admin", IsSystem: true}
	f.roles["r-admin"] = &Role{ID: "r-admin", Slug: "administrator", Name: "Administrator", IsSystem: true}
	f.roles["r-editor"] = &Role{ID: "r-editor", Slug: "editor", Name: "Editor", IsSystem: true}
	for _, k := range []string{PermDashboardView, PermPostsEdit, PermRolesManage, PermUsersManage, PermSettingsManage} {
		f.perms = append(f.perms, Permission{ID: k, Key: k}) // di fake, ID = key
	}
	f.rolePerms["r-admin"] = []string{PermDashboardView, PermPostsEdit, PermRolesManage, PermUsersManage}
	f.rolePerms["r-editor"] = []string{PermDashboardView, PermPostsEdit}
	f.userRoles["root"] = []string{"r-super"}
	f.userRoles["adm"] = []string{"r-admin"}
	f.userRoles["ed"] = []string{"r-editor"}
	return f
}

func (f *fakeStore) InTx(_ context.Context, fn func(Store) error) error { return fn(f) }

func (f *fakeStore) UserRoleSlugs(_ context.Context, uid string) ([]string, error) {
	var out []string
	for _, id := range f.userRoles[uid] {
		out = append(out, f.roles[id].Slug)
	}
	return out, nil
}

func (f *fakeStore) UserPermissionKeys(_ context.Context, uid string) ([]string, error) {
	var out []string
	for _, id := range f.userRoles[uid] {
		out = append(out, f.rolePerms[id]...)
	}
	return out, nil
}

func (f *fakeStore) ListRoles(context.Context) ([]Role, error) {
	var out []Role
	for _, r := range f.roles {
		c := *r
		for _, ids := range f.userRoles {
			for _, id := range ids {
				if id == r.ID {
					c.MemberCount++
				}
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func (f *fakeStore) GetRole(_ context.Context, id string) (*Role, error) {
	r, ok := f.roles[id]
	if !ok {
		return nil, ErrNotFound
	}
	c := *r
	return &c, nil
}

func (f *fakeStore) CreateRole(_ context.Context, slug, name, desc string) (*Role, error) {
	for _, r := range f.roles {
		if r.Slug == slug {
			return nil, ErrConflict
		}
	}
	f.seq++
	id := fmt.Sprintf("r-new-%d", f.seq)
	r := &Role{ID: id, Slug: slug, Name: name, Description: desc}
	f.roles[id] = r
	c := *r
	return &c, nil
}

func (f *fakeStore) UpdateRole(_ context.Context, id, name, desc string) (*Role, error) {
	r, ok := f.roles[id]
	if !ok {
		return nil, ErrNotFound
	}
	r.Name, r.Description = name, desc
	c := *r
	return &c, nil
}

func (f *fakeStore) DeleteRole(_ context.Context, id string) error {
	for _, ids := range f.userRoles {
		for _, rid := range ids {
			if rid == id {
				return ErrProtectedRole // meniru FK RESTRICT
			}
		}
	}
	delete(f.roles, id)
	delete(f.rolePerms, id)
	return nil
}

func (f *fakeStore) ListPermissions(context.Context) ([]Permission, error) { return f.perms, nil }

func (f *fakeStore) RolePermissionKeys(_ context.Context, roleID string) ([]string, error) {
	return append([]string(nil), f.rolePerms[roleID]...), nil
}

func (f *fakeStore) SetRolePermissions(_ context.Context, roleID string, ids []string) error {
	f.rolePerms[roleID] = append([]string(nil), ids...) // ID = key di fake
	return nil
}

func (f *fakeStore) AssignRole(_ context.Context, userID, roleID, _ string) error {
	f.userRoles[userID] = append(f.userRoles[userID], roleID)
	return nil
}

func (f *fakeStore) RemoveRole(_ context.Context, userID, roleID string) error {
	var kept []string
	for _, id := range f.userRoles[userID] {
		if id != roleID {
			kept = append(kept, id)
		}
	}
	f.userRoles[userID] = kept
	return nil
}

func (f *fakeStore) CountSuperAdmins(context.Context) (int64, error) {
	var n int64
	for _, ids := range f.userRoles {
		for _, id := range ids {
			if id == "r-super" {
				n++
			}
		}
	}
	return n, nil
}

func (f *fakeStore) LockSuperAdminRole(context.Context) error { return nil }

func newSvc() *Service {
	return NewService(newFake(), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestAccessAndRequire(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()
	root, adm, ed := svc.NewAccess("root"), svc.NewAccess("adm"), svc.NewAccess("ed")

	if !root.Can(ctx, "plugin.apa-saja") {
		t.Fatal("super admin harus lolos semua permission")
	}
	if !adm.Can(ctx, PermRolesManage) || adm.Can(ctx, PermSettingsManage) {
		t.Fatal("administrator: roles.manage ya, settings.manage tidak")
	}
	if err := ed.Require(ctx, PermRolesManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("editor harus ErrForbidden, dapat %v", err)
	}
	var none *Access
	if err := none.Require(ctx, PermDashboardView); !errors.Is(err, ErrForbidden) {
		t.Fatal("Access nil harus ErrForbidden")
	}
}

func TestSystemRoleProtection(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()
	root, adm := svc.NewAccess("root"), svc.NewAccess("adm")

	if err := svc.SetRolePermissions(ctx, root, "r-super", []string{PermDashboardView}); !errors.Is(err, ErrProtectedRole) {
		t.Fatalf("permission super-admin harus terlindungi, dapat %v", err)
	}
	if err := svc.SetRolePermissions(ctx, adm, "r-editor", []string{PermDashboardView}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("administrator tidak boleh ubah role sistem, dapat %v", err)
	}
	if err := svc.DeleteRole(ctx, adm, "r-editor"); !errors.Is(err, ErrProtectedRole) {
		t.Fatalf("role sistem tidak boleh dihapus, dapat %v", err)
	}
}

func TestCustomRoleCeiling(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()
	root, adm, ed := svc.NewAccess("root"), svc.NewAccess("adm"), svc.NewAccess("ed")

	if _, err := svc.CreateRole(ctx, ed, RoleInput{Slug: "x-role", Name: "X"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("editor tidak boleh membuat role, dapat %v", err)
	}
	role, err := svc.CreateRole(ctx, adm, RoleInput{Slug: "moderator", Name: "Moderator"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRolePermissions(ctx, adm, role.ID, []string{PermPostsEdit}); err != nil {
		t.Fatalf("memberi permission yang dimiliki harus boleh: %v", err)
	}
	if err := svc.SetRolePermissions(ctx, adm, role.ID, []string{PermSettingsManage}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("memberi permission di atas plafon harus ditolak, dapat %v", err)
	}
	if err := svc.SetRolePermissions(ctx, root, role.ID, []string{"tidak.ada"}); !errors.Is(err, ErrUnknownPermission) {
		t.Fatalf("permission tak dikenal harus ditolak, dapat %v", err)
	}
	if _, err := svc.CreateRole(ctx, adm, RoleInput{Slug: "Bad Slug!", Name: "X"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("slug tidak valid harus ErrInvalidInput, dapat %v", err)
	}
}

func TestRoleAssignmentRules(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()
	root, adm := svc.NewAccess("root"), svc.NewAccess("adm")

	if err := svc.AssignRole(ctx, adm, "u1", "r-super"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("administrator tidak boleh memberi super-admin, dapat %v", err)
	}
	if err := svc.AssignRole(ctx, adm, "u1", "r-editor"); err != nil {
		t.Fatalf("administrator boleh memberi role di bawahnya: %v", err)
	}
	if err := svc.RemoveRole(ctx, adm, "root", "r-super"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("administrator tidak boleh menyentuh super admin, dapat %v", err)
	}

	if err := svc.AssignRole(ctx, root, "u1", "r-super"); err != nil {
		t.Fatal(err)
	}
	u1 := svc.NewAccess("u1") // Access baru agar memuat role terbaru
	if err := svc.RemoveRole(ctx, u1, "root", "r-super"); err != nil {
		t.Fatalf("masih ada dua super admin, pencabutan harus boleh: %v", err)
	}
	if err := svc.RemoveRole(ctx, u1, "u1", "r-super"); !errors.Is(err, ErrLastSuperAdmin) {
		t.Fatalf("super admin terakhir harus terlindungi, dapat %v", err)
	}
}

func TestDeleteRoleInUse(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()
	root, adm := svc.NewAccess("root"), svc.NewAccess("adm")

	role, err := svc.CreateRole(ctx, adm, RoleInput{Slug: "temp", Name: "Temp"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AssignRole(ctx, root, "u2", role.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteRole(ctx, adm, role.ID); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("role yang masih punya anggota harus ErrRoleInUse, dapat %v", err)
	}
}
