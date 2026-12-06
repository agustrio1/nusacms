package rbac

// Konstanta permission yang dipakai kode. Nilainya harus sama dengan
// kolom permissions.key di database. Tambahkan konstanta baru hanya setelah
// key-nya ada di tabel permissions.
const (
	PermDashboardView    = "dashboard.view"
	PermPostsView        = "posts.view"
	PermPostsCreate      = "posts.create"
	PermPostsEdit        = "posts.edit"
	PermPostsEditOwn     = "posts.edit_own"
	PermPostsPublish     = "posts.publish"
	PermPostsDelete      = "posts.delete"
	PermPostsRestore     = "posts.restore"
	PermPagesManage      = "pages.manage"
	PermMediaUpload      = "media.upload"
	PermCommentsModerate = "comments.moderate"
	PermUsersManage      = "users.manage"
	PermRolesManage      = "roles.manage"
	PermPluginsManage    = "plugins.manage"
	PermThemesManage     = "themes.manage"
	PermSettingsManage   = "settings.manage"
	PermAuditView        = "audit.view"
	PermCategoriesManage = "categories.manage"
	PermTagsManage       = "tags.manage"
)

// SuperAdminSlug adalah slug role Super Admin (bypass semua permission).
const SuperAdminSlug = "super-admin"
