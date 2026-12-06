// Package taxonomy mengelola kategori (hierarkis) dan tag.
package taxonomy

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound     = errors.New("taxonomy: not found")
	ErrConflict     = errors.New("taxonomy: conflict")
	ErrCycle        = errors.New("taxonomy: hierarchy cycle")
	ErrInvalidInput = errors.New("taxonomy: invalid input")
)

const (
	// MaxCategoryDepth: kategori tingkat atas = kedalaman 1.
	MaxCategoryDepth = 5
	// MaxTagsPerResolve membatasi jumlah tag per penyimpanan artikel.
	MaxTagsPerResolve = 20
)

// SEO adalah metadata SEO opsional.
type SEO struct {
	Title        string
	Description  string
	CanonicalURL string
}

// Category adalah sebuah kategori. PostCount hanya terisi oleh ListCategories.
type Category struct {
	ID          string
	ParentID    string // kosong = tingkat atas
	Name        string
	Slug        string
	Description string
	SEO         SEO
	SortOrder   int
	PostCount   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Tag adalah sebuah tag. PostCount hanya terisi oleh ListTags.
type Tag struct {
	ID          string
	Name        string
	Slug        string
	Description string
	SEO         SEO
	PostCount   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CategoryInput: dari formulir; Store menerimanya setelah dinormalisasi Service.
type CategoryInput struct {
	Name        string
	Slug        string // kosong = otomatis (create) atau tetap (update)
	ParentID    string
	Description string
	SEO         SEO
	SortOrder   int
}

// TagInput: dari formulir; Store menerimanya setelah dinormalisasi Service.
type TagInput struct {
	Name        string
	Slug        string
	Description string
	SEO         SEO
}

// TagPage adalah satu halaman daftar tag.
type TagPage struct {
	Items   []Tag
	Total   int64
	Page    int
	PerPage int
}

// Store adalah akses data yang dibutuhkan Service.
type Store interface {
	ListCategories(ctx context.Context) ([]Category, error)
	GetCategory(ctx context.Context, id string) (*Category, error)
	CategorySlugTaken(ctx context.Context, slug, exceptID string) (bool, error)
	CreateCategory(ctx context.Context, in CategoryInput) (*Category, error)
	UpdateCategory(ctx context.Context, id string, in CategoryInput) (*Category, error)
	DeleteCategory(ctx context.Context, id string) error

	ListTags(ctx context.Context, search string, limit, offset int) ([]Tag, error)
	CountTags(ctx context.Context, search string) (int64, error)
	GetTag(ctx context.Context, id string) (*Tag, error)
	TagsByNames(ctx context.Context, lowerNames []string) ([]Tag, error)
	TagSlugTaken(ctx context.Context, slug, exceptID string) (bool, error)
	CreateTag(ctx context.Context, in TagInput) (*Tag, error)
	UpdateTag(ctx context.Context, id string, in TagInput) (*Tag, error)
	DeleteTag(ctx context.Context, id string) error
}

// CategoryRow adalah kategori beserta kedalamannya untuk tampilan berindentasi.
type CategoryRow struct {
	Category
	Depth int // 0 = tingkat atas
}

// Flatten mengurutkan kategori sebagai pohon (induk lalu anak-anaknya),
// mempertahankan urutan input di tiap tingkat.
func Flatten(cats []Category) []CategoryRow {
	byID := make(map[string]struct{}, len(cats))
	for _, c := range cats {
		byID[c.ID] = struct{}{}
	}
	children := make(map[string][]Category)
	var roots []Category
	for _, c := range cats {
		if _, ok := byID[c.ParentID]; c.ParentID == "" || !ok {
			roots = append(roots, c)
		} else {
			children[c.ParentID] = append(children[c.ParentID], c)
		}
	}
	out := make([]CategoryRow, 0, len(cats))
	seen := make(map[string]struct{}, len(cats))
	var walk func(c Category, depth int)
	walk = func(c Category, depth int) {
		if _, dup := seen[c.ID]; dup || depth >= 50 {
			return
		}
		seen[c.ID] = struct{}{}
		out = append(out, CategoryRow{Category: c, Depth: depth})
		for _, ch := range children[c.ID] {
			walk(ch, depth+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	return out
}
