package posts

import (
	"context"

	"nusacms/internal/rbac"
)

// Satu-satunya file di paket ini yang bergantung pada detail paket rbac.
var (
	permPublish = rbac.PermPostsPublish
	permDelete  = rbac.PermPostsDelete
)

func actorID(a *rbac.Access) string { return a.UserID() }

// can: true hanya jika izin pasti ada (galat dianggap tidak punya izin).
func can(ctx context.Context, a *rbac.Access, perm string) bool {
	return a.Require(ctx, perm) == nil
}

// canSeeAll: boleh melihat artikel semua penulis.
func canSeeAll(ctx context.Context, a *rbac.Access) bool {
	return can(ctx, a, rbac.PermPostsView) || can(ctx, a, rbac.PermPostsEdit)
}

func requireRead(ctx context.Context, a *rbac.Access, p *Post) error {
	if canSeeAll(ctx, a) {
		return nil
	}
	if p.AuthorID == actorID(a) {
		return a.RequireAny(ctx, rbac.PermPostsCreate, rbac.PermPostsEditOwn)
	}
	return a.Require(ctx, rbac.PermPostsView)
}

// logicalStatus: status yang dipakai untuk aturan izin. Artikel di sampah
// dinilai dari status sebelum dibuang.
func logicalStatus(p *Post) Status {
	if p.Status == StatusTrashed {
		if p.StatusBeforeTrash.Valid() {
			return p.StatusBeforeTrash
		}
		return StatusDraft
	}
	return p.Status
}

// requireModify: izin mengubah artikel (isi, status draft/pending, sampah).
// Pemegang edit boleh semua; penulis dengan edit_own hanya untuk artikelnya
// sendiri selama masih draft atau pending.
func requireModify(ctx context.Context, a *rbac.Access, p *Post) error {
	if can(ctx, a, rbac.PermPostsEdit) {
		return nil
	}
	if p.AuthorID == actorID(a) {
		switch logicalStatus(p) {
		case StatusDraft, StatusPending:
			return a.Require(ctx, rbac.PermPostsEditOwn)
		}
	}
	// Menghasilkan galat izin standar dari rbac.
	return a.Require(ctx, rbac.PermPostsEdit)
}
