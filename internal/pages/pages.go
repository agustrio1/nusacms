// Package pages mengelola halaman statis hierarkis: konten blok, status,
// revisi, dan pratinjau.
package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
	StatusTrashed   Status = "trashed"
)

func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusPublished, StatusTrashed:
		return true
	}
	return false
}

const (
	MaxRevisions    = 50   // revisi manual per halaman
	MaxDepth        = 5    // halaman tingkat atas = kedalaman 1
	MaxListed       = 1000 // batas baris pada daftar
	DefaultTemplate = "default"
)

// Template adalah template halaman yang boleh dipilih. Phase 9 menggantinya
// dengan daftar dari tema aktif.
type Template struct{ Value, Label string }

var Templates = []Template{
	{"default", "Bawaan"},
	{"full-width", "Lebar penuh"},
}

func ValidTemplate(v string) bool {
	for _, t := range Templates {
		if t.Value == v {
			return true
		}
	}
	return false
}

var (
	ErrNotFound     = errors.New("halaman tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrConflict     = errors.New("slug sudah dipakai")
	ErrStale        = errors.New("halaman sudah berubah, muat ulang sebelum menyimpan")
)

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, a...))
}

type SEO struct {
	Title        string `json:"title,omitempty"`
	Description  string `json:"description,omitempty"`
	CanonicalURL string `json:"canonical_url,omitempty"`
}

// Page adalah satu halaman lengkap dengan isinya.
type Page struct {
	ID                string
	ParentID          string
	AuthorID          string
	Title             string
	Slug              string
	Template          string
	MenuOrder         int
	Blocks            json.RawMessage
	ContentHTML       string
	Status            Status
	StatusBeforeTrash Status
	FeaturedMediaID   string
	SEO               SEO
	Meta              json.RawMessage
	PublishedAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         *time.Time
}

// Node adalah halaman versi ringan (tanpa isi) untuk daftar dan pohon.
type Node struct {
	ID        string
	ParentID  string
	AuthorID  string
	Title     string
	Slug      string
	Template  string
	MenuOrder int
	Status    Status
	UpdatedAt time.Time
}

// Row adalah Node beserta kedalamannya untuk tampilan berindentasi.
type Row struct {
	Node
	Depth int // 0 = tingkat atas
}

// Flatten mengurutkan node sebagai pohon (induk lalu anak-anaknya),
// mempertahankan urutan input di tiap tingkat. Node yang induknya tidak
// ada di input dianggap tingkat atas.
func Flatten(nodes []Node) []Row {
	known := make(map[string]struct{}, len(nodes))
	for _, n := range nodes {
		known[n.ID] = struct{}{}
	}
	children := make(map[string][]Node)
	var roots []Node
	for _, n := range nodes {
		if _, ok := known[n.ParentID]; n.ParentID == "" || !ok {
			roots = append(roots, n)
		} else {
			children[n.ParentID] = append(children[n.ParentID], n)
		}
	}
	out := make([]Row, 0, len(nodes))
	seen := make(map[string]struct{}, len(nodes))
	var walk func(n Node, depth int)
	walk = func(n Node, depth int) {
		if _, dup := seen[n.ID]; dup || depth >= 50 {
			return
		}
		seen[n.ID] = struct{}{}
		out = append(out, Row{Node: n, Depth: depth})
		for _, c := range children[n.ID] {
			walk(c, depth+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	return out
}

// Input adalah data formulir untuk membuat atau menyimpan halaman.
// Content berisi dokumen blok {"version":1,"blocks":[...]} dari klien.
// Slug kosong: dibuat dari judul (create) atau dipertahankan (update).
type Input struct {
	Title           string
	Slug            string
	ParentID        string
	Template        string
	MenuOrder       int
	Content         json.RawMessage
	FeaturedMediaID string
	SEO             SEO
	// BaseUpdatedAt (opsional, update): nilai updated_at yang dimuat editor.
	BaseUpdatedAt *time.Time
}

type ListParams struct {
	Status   Status // kosong = semua kecuali sampah
	AuthorID string
	Search   string
}

// Listing adalah hasil daftar halaman.
type Listing struct {
	Items     []Node
	Counts    map[Status]int64
	Truncated bool
}

type Revision struct {
	ID         string
	PageID     string
	Number     int
	AuthorID   string
	Title      string
	Blocks     json.RawMessage // kosong pada daftar
	Meta       json.RawMessage // kosong pada daftar
	IsAutosave bool
	CreatedAt  time.Time
}

// revisionMeta adalah isi kolom meta pada revisi.
type revisionMeta struct {
	SEO             SEO    `json:"seo"`
	FeaturedMediaID string `json:"featured_media_id,omitempty"`
}

// Record adalah data tervalidasi yang siap ditulis store.
type Record struct {
	AuthorID        string // hanya create
	ParentID        string
	Title           string
	Slug            string
	Template        string
	MenuOrder       int
	Blocks          json.RawMessage
	ContentHTML     string
	FeaturedMediaID string
	SEO             SEO
	Revision        RevisionRecord
}

type RevisionRecord struct {
	AuthorID string
	Title    string
	Blocks   json.RawMessage
	Meta     json.RawMessage
}

// StatusChange: perubahan status atomik; Expect mencegah balapan.
type StatusChange struct {
	Expect      Status
	New         Status
	PublishedAt *time.Time
	BeforeTrash Status // kosong = NULL
	DeletedAt   *time.Time
}

// Store adalah akses data yang dibutuhkan Service.
type Store interface {
	Get(ctx context.Context, id string) (*Page, error)
	List(ctx context.Context, p ListParams) ([]Node, error)
	Tree(ctx context.Context) ([]Node, error)
	StatusCounts(ctx context.Context, authorID string) (map[Status]int64, error)
	SlugTaken(ctx context.Context, slug, exceptID string) (bool, error)
	Create(ctx context.Context, rec Record) (string, error)
	Update(ctx context.Context, id string, rec Record) error
	SetStatus(ctx context.Context, id string, ch StatusChange) error
	Delete(ctx context.Context, id string) error

	ListRevisions(ctx context.Context, pageID string, limit int) ([]Revision, error)
	GetRevision(ctx context.Context, pageID string, number int) (*Revision, error)
	SaveAutosave(ctx context.Context, pageID string, rev RevisionRecord) error
}
