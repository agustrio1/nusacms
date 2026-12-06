package rbac

// NewStaticAccess membuat Access tetap tanpa database. HANYA untuk tes paket
// lain; kode produksi harus memakai Service.NewAccess.
func NewStaticAccess(userID string, super bool, perms ...string) *Access {
	set := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		set[p] = struct{}{}
	}
	a := &Access{userID: userID, super: super, perms: set}
	a.once.Do(func() {}) // tandai sudah dimuat
	return a
}
