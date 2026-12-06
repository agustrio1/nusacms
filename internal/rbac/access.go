package rbac

import (
	"context"
	"fmt"
	"sync"
)

type accessKey struct{}

// WithAccess menyimpan Access di context request.
func WithAccess(ctx context.Context, a *Access) context.Context {
	return context.WithValue(ctx, accessKey{}, a)
}

// AccessFrom mengambil Access; nil jika request anonim.
func AccessFrom(ctx context.Context) *Access {
	a, _ := ctx.Value(accessKey{}).(*Access)
	return a
}

// Access menjawab pertanyaan "apakah pengguna ini boleh X" untuk satu request.
// Data dimuat sekali, saat pertama dibutuhkan. Semua method aman dipanggil
// pada nil (dianggap tidak punya hak) dan gagal tertutup bila database error.
type Access struct {
	svc    *Service
	userID string

	once  sync.Once
	super bool
	perms map[string]struct{}
	err   error
}

func (a *Access) load(ctx context.Context) {
	a.once.Do(func() {
		a.super, a.perms, a.err = a.svc.loadUser(ctx, a.userID)
		if a.err != nil {
			a.err = fmt.Errorf("load access: %w", a.err)
		}
	})
}

// UserID mengembalikan ID pengguna pemilik Access ini.
func (a *Access) UserID() string {
	if a == nil {
		return ""
	}
	return a.userID
}

// IsSuperAdmin: true jika pengguna memegang role super-admin.
func (a *Access) IsSuperAdmin(ctx context.Context) bool {
	if a == nil {
		return false
	}
	a.load(ctx)
	return a.err == nil && a.super
}

// Can: true jika pengguna memiliki permission. Cocok untuk menyembunyikan
// menu di UI; penegakan sebenarnya tetap lewat Require.
func (a *Access) Can(ctx context.Context, perm string) bool {
	if a == nil {
		return false
	}
	a.load(ctx)
	if a.err != nil {
		return false
	}
	if a.super {
		return true
	}
	_, ok := a.perms[perm]
	return ok
}

// CanOrOwn: izinkan jika pemilik permission "semua" (mis. posts.edit), atau
// pemilik permission "milik sendiri" (posts.edit_own) dan resource miliknya.
func (a *Access) CanOrOwn(ctx context.Context, all, own, ownerID string) bool {
	if a.Can(ctx, all) {
		return true
	}
	return ownerID != "" && ownerID == a.UserID() && a.Can(ctx, own)
}

// Require mengembalikan nil jika diizinkan, ErrForbidden jika tidak, atau
// error pemuatan data (bukan ErrForbidden) bila database bermasalah.
func (a *Access) Require(ctx context.Context, perm string) error {
	if a == nil {
		return ErrForbidden
	}
	a.load(ctx)
	if a.err != nil {
		return a.err
	}
	if a.Can(ctx, perm) {
		return nil
	}
	return ErrForbidden
}

// RequireAny: cukup salah satu permission.
func (a *Access) RequireAny(ctx context.Context, perms ...string) error {
	if a == nil {
		return ErrForbidden
	}
	a.load(ctx)
	if a.err != nil {
		return a.err
	}
	for _, p := range perms {
		if a.Can(ctx, p) {
			return nil
		}
	}
	return ErrForbidden
}

// RequireAll: semua permission wajib dimiliki.
func (a *Access) RequireAll(ctx context.Context, perms []string) error {
	if a == nil {
		return ErrForbidden
	}
	a.load(ctx)
	if a.err != nil {
		return a.err
	}
	for _, p := range perms {
		if !a.Can(ctx, p) {
			return ErrForbidden
		}
	}
	return nil
}
