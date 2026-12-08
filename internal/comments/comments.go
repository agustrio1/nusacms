// Package comments mengelola komentar artikel: pengiriman, moderasi,
// riwayat moderasi, dan balasan bersarang.
package comments

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusSpam     Status = "spam"
	StatusTrashed  Status = "trashed"
)

func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusApproved, StatusSpam, StatusTrashed:
		return true
	}
	return false
}

const (
	MaxContent       = 5000 // karakter; database mengizinkan 10000
	MaxNameLen       = 100
	MaxEmailLen      = 254
	MaxURLLen        = 200
	MaxUserAgentLen  = 300
	MaxReasonLen     = 200
	DefaultMaxDepth  = 3  // balasan bersarang bawaan
	AbsoluteMaxDepth = 10 // batas constraint database
	MaxListPerPage   = 100
	MaxApproved      = 1000 // komentar disetujui yang dimuat per artikel
)

var (
	ErrNotFound     = errors.New("komentar tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrStale        = errors.New("komentar sudah berubah, muat ulang sebelum melanjutkan")
	ErrClosed       = errors.New("komentar untuk artikel ini ditutup")
)

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, a...))
}

// IsClientError: galat yang disebabkan input pengguna dan aman
// ditampilkan apa adanya.
func IsClientError(err error) bool {
	return errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrClosed) || errors.Is(err, ErrStale)
}

// Comment adalah satu komentar beserta artikelnya (judul dan slug untuk daftar).
type Comment struct {
	ID                string
	PostID            string
	ParentID          string
	UserID            string
	AuthorName        string
	AuthorEmail       string
	AuthorURL         string
	AuthorIP          string
	AuthorUserAgent   string
	Content           string // teks polos: wajib di-escape saat ditampilkan
	Status            Status
	StatusBeforeTrash Status
	Depth             int
	ModeratedBy       string
	ModeratedAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	PostTitle         string
	PostSlug          string
}

// LogEntry adalah satu baris riwayat moderasi.
type LogEntry struct {
	ID          int64
	CommentID   string
	ModeratorID string // kosong = sistem atau pengguna sudah dihapus
	From        Status // kosong = komentar baru
	To          Status
	Reason      string
	CreatedAt   time.Time
}

// ListParams: Status kosong = semua kecuali sampah.
type ListParams struct {
	Status  Status
	PostID  string
	Search  string
	Page    int
	PerPage int
}

// Page adalah satu halaman daftar komentar.
type Page struct {
	Items   []Comment
	Total   int64
	Page    int
	PerPage int
	Counts  map[Status]int64 // untuk tab status
}

// SubmitInput adalah komentar baru dari pengunjung atau pengguna login.
// Status awal hanya boleh pending, approved, atau spam; kebijakan mana yang
// dipakai ditentukan pemanggil (8C dan 8D). Kosong berarti pending.
type SubmitInput struct {
	PostID    string
	ParentID  string
	UserID    string // kosong untuk tamu
	Name      string
	Email     string
	URL       string
	IP        string
	UserAgent string
	Content   string
	Status    Status
}

// Record adalah data tervalidasi yang siap ditulis store.
type Record struct {
	PostID, ParentID, UserID string
	Name, Email, URL         string
	IP, UserAgent, Content   string
	Status                   Status
}

// StatusChange: perubahan status atomik; Expect mencegah balapan.
type StatusChange struct {
	Expect      Status
	New         Status
	BeforeTrash Status // kosong = NULL
	DeletedAt   *time.Time
	ModeratorID string
	Reason      string
}

// Store adalah akses data yang dibutuhkan Service.
type Store interface {
	Get(ctx context.Context, id string) (*Comment, error)
	List(ctx context.Context, p ListParams) ([]Comment, int64, error)
	ListApproved(ctx context.Context, postID string) ([]Comment, error)
	StatusCounts(ctx context.Context) (map[Status]int64, error)
	PostAcceptsComments(ctx context.Context, postID string) (bool, error)
	Create(ctx context.Context, rec Record) (string, error)
	SetStatus(ctx context.Context, id string, ch StatusChange) error
	Delete(ctx context.Context, id string) error
	Log(ctx context.Context, commentID string) ([]LogEntry, error)
}
