package handlers

import (
	"context"
	"strings"

	"nusacms/internal/rbac"
)

// NavItem adalah satu menu. Perms bersifat "salah satu cukup"; kosong berarti
// semua pengguna yang sudah login. Ready=false membuat rute dipasang sebagai
// halaman "segera hadir" sampai fiturnya dibuat.
type NavItem struct {
	Label string
	Path  string
	Perms []string
	Ready bool
	Phase string
}

// NavGroup adalah satu kelompok menu di sidebar. Single=true menampilkan
// item pertamanya sebagai tautan langsung (tanpa submenu).
type NavGroup struct {
	Key    string
	Label  string
	Icon   string
	Single bool
	Items  []NavItem
}

// adminNav adalah satu-satunya definisi menu admin. Kunci permission memakai
// key dari seed di database.
var adminNav = []NavGroup{
	{Key: "dashboard", Label: "Dashboard", Icon: "dashboard", Single: true, Items: []NavItem{
		{Label: "Dashboard", Path: "/admin/dashboard", Perms: []string{"dashboard.view"}, Ready: true},
	}},
	{Key: "content", Label: "Konten", Icon: "content", Items: []NavItem{
		{Label: "Semua Artikel", Path: "/admin/posts", Perms: []string{"posts.view", "posts.edit_own"}, Phase: "6"},
		{Label: "Tambah Artikel", Path: "/admin/posts/create", Perms: []string{"posts.create"}, Phase: "6"},
		{Label: "Kategori", Path: "/admin/categories", Perms: []string{"categories.manage"}, Phase: "6"},
		{Label: "Tag", Path: "/admin/tags", Perms: []string{"tags.manage"}, Phase: "6"},
		{Label: "Semua Halaman", Path: "/admin/pages", Perms: []string{"pages.view", "pages.manage", "pages.create"}, Ready: true},
		{Label: "Tambah Halaman", Path: "/admin/pages/create", Perms: []string{"pages.create", "pages.manage"}, Ready: true},
		{Label: "Komentar", Path: "/admin/comments", Perms: []string{"comments.moderate"}, Ready: true},
		{Label: "Pustaka Media", Path: "/admin/media", Perms: []string{"media.view", "media.upload", "media.manage"}, Ready: true},
	}},
	{Key: "appearance", Label: "Tampilan", Icon: "appearance", Items: []NavItem{
		{Label: "Tema", Path: "/admin/themes", Perms: []string{"themes.manage"}, Phase: "9"},
		{Label: "Editor Tema", Path: "/admin/appearance/theme-editor", Perms: []string{"themes.manage"}, Phase: "9"},
		{Label: "Kustomisasi", Path: "/admin/appearance/customize", Perms: []string{"appearance.customize"}, Phase: "9"},
		{Label: "Menu", Path: "/admin/appearance/menus", Perms: []string{"menus.manage"}, Phase: "9"},
		{Label: "Widget", Path: "/admin/appearance/widgets", Perms: []string{"widgets.manage"}, Phase: "9"},
		{Label: "Identitas Situs", Path: "/admin/appearance/site-identity", Perms: []string{"appearance.customize"}, Phase: "9"},
	}},
	{Key: "plugins", Label: "Plugin", Icon: "plugins", Items: []NavItem{
		{Label: "Plugin Terpasang", Path: "/admin/plugins", Perms: []string{"plugins.manage"}, Phase: "10"},
		{Label: "Tambah Plugin", Path: "/admin/plugins/add", Perms: []string{"plugins.manage"}, Phase: "10"},
		{Label: "Pengaturan Plugin", Path: "/admin/plugins/settings", Perms: []string{"plugins.manage"}, Phase: "10"},
	}},
	{Key: "users", Label: "Pengguna", Icon: "users", Items: []NavItem{
		{Label: "Semua Pengguna", Path: "/admin/users", Perms: []string{"users.view", "users.manage"}},
		{Label: "Tambah Pengguna", Path: "/admin/users/create", Perms: []string{"users.manage"}},
		{Label: "Role", Path: "/admin/roles", Perms: []string{"roles.manage"}, Ready: true},
		{Label: "Permission", Path: "/admin/permissions", Perms: []string{"roles.manage"}},
		{Label: "Profil", Path: "/admin/profile"},
	}},
	{Key: "tools", Label: "Alat", Icon: "tools", Items: []NavItem{
		{Label: "Impor", Path: "/admin/tools/import", Perms: []string{"tools.import"}},
		{Label: "Ekspor", Path: "/admin/tools/export", Perms: []string{"tools.export"}},
		{Label: "Informasi Sistem", Path: "/admin/tools/system-info", Perms: []string{"system.health"}, Phase: "12"},
		{Label: "Backup Database", Path: "/admin/tools/backup", Perms: []string{"tools.backup"}, Phase: "14"},
	}},
	{Key: "settings", Label: "Pengaturan", Icon: "settings", Items: []NavItem{
		{Label: "Umum", Path: "/admin/settings", Perms: []string{"settings.manage"}, Phase: "12"},
		{Label: "Penulisan", Path: "/admin/settings/writing", Perms: []string{"settings.manage"}, Phase: "12"},
		{Label: "Pembacaan", Path: "/admin/settings/reading", Perms: []string{"settings.manage"}, Phase: "12"},
		{Label: "Diskusi", Path: "/admin/settings/discussion", Perms: []string{"settings.manage"}, Ready: true},
		{Label: "Media", Path: "/admin/settings/media", Perms: []string{"settings.manage"}, Phase: "12"},
		{Label: "Permalink", Path: "/admin/settings/permalinks", Perms: []string{"settings.manage"}, Phase: "11"},
		{Label: "Privasi", Path: "/admin/settings/privacy", Perms: []string{"settings.manage"}, Phase: "12"},
		{Label: "SEO", Path: "/admin/settings/seo", Perms: []string{"seo.manage"}, Phase: "11"},
		{Label: "Email", Path: "/admin/settings/email", Perms: []string{"settings.manage"}, Phase: "12"},
	}},
	{Key: "system", Label: "Sistem", Icon: "system", Items: []NavItem{
		{Label: "Log Aktivitas", Path: "/admin/logs/activity", Perms: []string{"logs.view"}, Phase: "12"},
		{Label: "Log Audit", Path: "/admin/audit-logs", Perms: []string{"audit.view"}, Phase: "12"},
		{Label: "Kesehatan Sistem", Path: "/admin/system/health", Perms: []string{"system.health"}, Phase: "12"},
		{Label: "Log Error", Path: "/admin/logs/errors", Perms: []string{"logs.view"}, Phase: "12"},
	}},
}

// quickCreateDefs adalah isi menu "Baru" di header.
var quickCreateDefs = []struct {
	Label string
	Path  string
	Perms []string
}{
	{"Artikel", "/admin/posts/create", []string{"posts.create"}},
	{"Halaman", "/admin/pages/create", []string{"pages.create", "pages.manage"}},
	{"Media", "/admin/media", []string{"media.upload"}},
	{"Pengguna", "/admin/users/create", []string{"users.manage"}},
}

// NavItemView adalah menu yang sudah difilter untuk request ini.
type NavItemView struct {
	Label  string
	Path   string
	Active bool
}

// NavGroupView adalah kelompok menu yang sudah difilter permission.
type NavGroupView struct {
	Key       string
	Label     string
	Icon      string
	Single    bool
	Open      bool
	Active    bool
	FirstPath string
	Items     []NavItemView
}

// QuickLink adalah satu entri menu "Baru".
type QuickLink struct {
	Label string
	Path  string
}

// canAny: true jika perms kosong atau pengguna punya salah satunya.
// Access nil dianggap tidak punya hak (gagal tertutup).
func canAny(ctx context.Context, acc *rbac.Access, perms []string) bool {
	if len(perms) == 0 {
		return true
	}
	for _, p := range perms {
		if acc.Can(ctx, p) {
			return true
		}
	}
	return false
}

// activePath mencari path menu terpanjang yang cocok dengan path request,
// sehingga hanya satu menu yang ditandai aktif.
func activePath(path string) string {
	best := ""
	for _, g := range adminNav {
		for _, it := range g.Items {
			if (path == it.Path || strings.HasPrefix(path, it.Path+"/")) && len(it.Path) > len(best) {
				best = it.Path
			}
		}
	}
	return best
}

// buildNav menyusun sidebar untuk satu request: item tanpa izin disembunyikan,
// grup tanpa item terlihat dibuang.
func buildNav(ctx context.Context, acc *rbac.Access, path string) []NavGroupView {
	active := activePath(path)
	out := make([]NavGroupView, 0, len(adminNav))

	for _, g := range adminNav {
		view := NavGroupView{Key: g.Key, Label: g.Label, Icon: g.Icon, Single: g.Single}
		for _, it := range g.Items {
			if !canAny(ctx, acc, it.Perms) {
				continue
			}
			iv := NavItemView{Label: it.Label, Path: it.Path, Active: it.Path == active}
			if iv.Active {
				view.Active = true
			}
			view.Items = append(view.Items, iv)
		}
		if len(view.Items) == 0 {
			continue
		}
		view.FirstPath = view.Items[0].Path
		view.Open = view.Active
		out = append(out, view)
	}
	return out
}

func buildQuickCreate(ctx context.Context, acc *rbac.Access) []QuickLink {
	var out []QuickLink
	for _, q := range quickCreateDefs {
		if canAny(ctx, acc, q.Perms) {
			out = append(out, QuickLink{Label: q.Label, Path: q.Path})
		}
	}
	return out
}