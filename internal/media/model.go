package media

import (
	"context"
	"time"
)

// Media adalah satu file di pustaka. URL diisi oleh Service, bukan database.
type Media struct {
	ID               string
	FolderID         string // kosong = tanpa folder
	UploadedBy       string // kosong bila pengguna sudah dihapus
	StorageKey       string
	OriginalFilename string
	MIME             string
	Extension        string
	Size             int64
	SHA256           string
	Width            int
	Height           int
	Title            string
	Alt              string
	Caption          string
	Description      string
	URL              string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Folder adalah folder pustaka. MediaCount hanya menghitung media yang belum dihapus.
type Folder struct {
	ID         string
	ParentID   string // kosong = tingkat atas
	Name       string
	MediaCount int64
	CreatedAt  time.Time
}

// ListParams: FolderID kosong = semua, "none" = tanpa folder, selain itu UUID folder.
type ListParams struct {
	Search   string
	FolderID string
	Page     int
	PerPage  int
}

// Page adalah satu halaman daftar media.
type Page struct {
	Items   []Media
	Total   int64
	Page    int
	PerPage int
}

// MetaInput adalah metadata yang boleh diubah pengguna.
type MetaInput struct {
	Title       string
	Alt         string
	Caption     string
	Description string
	FolderID    string // kosong = tanpa folder
}

// Record adalah data tervalidasi yang siap ditulis store saat upload.
type Record struct {
	FolderID         string
	UploadedBy       string
	StorageKey       string
	OriginalFilename string
	MIME             string
	Extension        string
	Size             int64
	SHA256           string
	Width            int
	Height           int
	Title            string
}

// Store adalah akses data yang dibutuhkan Service.
type Store interface {
	CreateMedia(ctx context.Context, rec Record) (*Media, error)
	GetMedia(ctx context.Context, id string) (*Media, error)
	ListMedia(ctx context.Context, p ListParams) ([]Media, int64, error)
	MediaByIDs(ctx context.Context, ids []string) ([]Media, error)
	UpdateMedia(ctx context.Context, id string, in MetaInput) (*Media, error)
	SoftDeleteMedia(ctx context.Context, id string) error

	ListFolders(ctx context.Context) ([]Folder, error)
	GetFolder(ctx context.Context, id string) (*Folder, error)
	CreateFolder(ctx context.Context, parentID, name, createdBy string) (*Folder, error)
	RenameFolder(ctx context.Context, id, name string) (*Folder, error)
	DeleteFolder(ctx context.Context, id string) error
}
