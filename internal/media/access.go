package media

import (
	"context"

	"nusacms/internal/rbac"
)

const (
	permView   = "media.view"   
	permUpload = "media.upload" 
	permManage = "media.manage" 
)

// Izin yang diekspor agar handler dan rute memakai nama yang sama.
const (
	PermView   = permView
	PermUpload = permUpload
	PermManage = permManage
)

// readPerms: siapa pun yang bisa bekerja dengan artikel perlu melihat
// pustaka (pemilih gambar).
var readPerms = []string{
	permView, permUpload, permManage,
	rbac.PermPostsCreate, rbac.PermPostsEdit, rbac.PermPostsEditOwn,
}

// ReadPerms mengembalikan salinan daftar izin baca (untuk penjaga rute).
func ReadPerms() []string { return append([]string(nil), readPerms...) }

func requireRead(ctx context.Context, a *rbac.Access) error {
	return a.RequireAny(ctx, readPerms...)
}

// requireModify: pemegang media.manage boleh semua; pengunggah dengan
// media.upload hanya untuk file miliknya.
func requireModify(ctx context.Context, a *rbac.Access, m *Media) error {
	if a.Can(ctx, permManage) {
		return nil
	}
	if m.UploadedBy != "" && m.UploadedBy == a.UserID() {
		return a.Require(ctx, permUpload)
	}
	// Menghasilkan galat izin standar dari rbac.
	return a.Require(ctx, permManage)
}