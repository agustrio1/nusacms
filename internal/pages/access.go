package pages

import (
	"context"

	"nusacms/internal/rbac"
)

// Nama izin halaman. Pastikan ketiganya ada di seed permission; izin yang
// belum ada hanya bisa dipakai Super Admin.
const (
	PermView   = "pages.view"   // melihat semua halaman
	PermCreate = "pages.create" // membuat halaman dan mengubah draf milik sendiri
	PermManage = "pages.manage" // terbit, ubah milik siapa pun, sampah, hapus permanen, blok HTML
)

// ReadPerms mengembalikan izin yang boleh membuka daftar dan editor halaman.
func ReadPerms() []string { return []string{PermView, PermCreate, PermManage} }

func actorID(a *rbac.Access) string { return a.UserID() }

// can: true hanya jika izin pasti ada (galat dianggap tidak punya izin).
func can(ctx context.Context, a *rbac.Access, perm string) bool {
	return a.Require(ctx, perm) == nil
}

// canSeeAll: boleh melihat halaman semua penulis.
func canSeeAll(ctx context.Context, a *rbac.Access) bool {
	return can(ctx, a, PermView) || can(ctx, a, PermManage)
}

func requireRead(ctx context.Context, a *rbac.Access, p *Page) error {
	if canSeeAll(ctx, a) {
		return nil
	}
	if p.AuthorID == actorID(a) {
		return a.Require(ctx, PermCreate)
	}
	return a.Require(ctx, PermView)
}

// logicalStatus: status yang dipakai untuk aturan izin. Halaman di sampah
// dinilai dari status sebelum dibuang.
func logicalStatus(p *Page) Status {
	if p.Status == StatusTrashed {
		if p.StatusBeforeTrash.Valid() {
			return p.StatusBeforeTrash
		}
		return StatusDraft
	}
	return p.Status
}

// requireModify: pemegang pages.manage boleh semua; penulis dengan
// pages.create hanya untuk draf miliknya.
func requireModify(ctx context.Context, a *rbac.Access, p *Page) error {
	if can(ctx, a, PermManage) {
		return nil
	}
	if p.AuthorID == actorID(a) && logicalStatus(p) == StatusDraft {
		return a.Require(ctx, PermCreate)
	}
	// Menghasilkan galat izin standar dari rbac.
	return a.Require(ctx, PermManage)
}
