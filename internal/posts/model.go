// Package posts mengelola artikel: konten blok, status dan alur terbit,
// revisi, dan penjadwalan.
package posts

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPending   Status = "pending"
	StatusScheduled Status = "scheduled"
	StatusPublished Status = "published"
	StatusArchived  Status = "archived"
	StatusTrashed   Status = "trashed"
)

func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusPending, StatusScheduled, StatusPublished, StatusArchived, StatusTrashed:
		return true
	}
	return false
}

const (
	MaxRevisions  = 50 // revisi manual per artikel
	MaxCategories = 10 // kategori per artikel
)

var (
	ErrNotFound     = errors.New("artikel tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrConflict     = errors.New("slug sudah dipakai")
	ErrStale        = errors.New("artikel sudah berubah, muat ulang sebelum menyimpan")
)

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, a...))
}

type SEO struct {
	Title        string `json:"title,omitempty"`
	Description  string `json:"description,omitempty"`
	CanonicalURL string `json:"canonical_url,omitempty"`
}

// TermRef adalah kategori atau tag yang menempel pada artikel.
type TermRef struct {
	ID        string
	Name      string
	Slug      string
	IsPrimary bool // hanya untuk kategori
}

type Terms struct {
	Categories []TermRef
	Tags       []TermRef
}

type Post struct {
	ID                string
	AuthorID          string
	Title             string
	Slug              string
	Excerpt           string
	Blocks            json.RawMessage // array blok kanonik (kosong pada daftar)
	ContentHTML       string          // render server (kosong pada daftar)
	Status            Status
	StatusBeforeTrash Status
	IsFeatured        bool
	IsSticky          bool
	AllowComments     bool
	FeaturedMediaID   string
	SEO               SEO
	Meta              json.RawMessage
	PublishedAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         *time.Time
	Categories        []TermRef
	Tags              []TermRef
}

// PostInput adalah data formulir untuk membuat atau menyimpan artikel.
// Content berisi dokumen blok {"version":1,"blocks":[...]} dari klien.
// Slug kosong: dibuat dari judul (create) atau dipertahankan (update).
// Tanggal terbit tidak diatur di sini, tetapi lewat Transition.
type PostInput struct {
	Title             string
	Slug              string
	Excerpt           string
	Content           json.RawMessage
	FeaturedMediaID   string
	IsFeatured        bool
	IsSticky          bool
	AllowComments     bool
	SEO               SEO
	CategoryIDs       []string
	PrimaryCategoryID string
	Tags              []string
	// BaseUpdatedAt (opsional, update): nilai updated_at yang dimuat editor.
	// Jika berbeda dari database, simpan ditolak dengan ErrStale.
	BaseUpdatedAt *time.Time
}

type ListParams struct {
	Status     Status // kosong = semua kecuali sampah
	AuthorID   string
	CategoryID string
	TagID      string
	Search     string
	Sort       string // updated (default), created, published, title
	Page       int
	PerPage    int
}

type PostPage struct {
	Items   []Post
	Total   int64
	Page    int
	PerPage int
	Counts  map[Status]int64 // untuk tab status
}

type Revision struct {
	ID         string
	PostID     string
	Number     int
	AuthorID   string
	Title      string
	Excerpt    string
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
	AuthorID          string // hanya create
	Title             string
	Slug              string
	Excerpt           string
	Blocks            json.RawMessage
	ContentHTML       string
	FeaturedMediaID   string
	IsFeatured        bool
	IsSticky          bool
	AllowComments     bool
	SEO               SEO
	CategoryIDs       []string
	PrimaryCategoryID string
	TagIDs            []string
	Revision          RevisionRecord
}

type RevisionRecord struct {
	AuthorID string
	Title    string
	Excerpt  string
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
