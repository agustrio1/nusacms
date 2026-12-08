package comments

import (
	"context"

	"nusacms/internal/rbac"
)

// PermModerate: melihat, menyetujui, menandai spam, menyampahkan, memulihkan,
// dan menghapus komentar. Pastikan izin ini ada di seed permission; izin yang
// belum ada hanya bisa dipakai Super Admin.
const PermModerate = "comments.moderate"

func requireModerate(ctx context.Context, a *rbac.Access) error {
	return a.Require(ctx, PermModerate)
}
