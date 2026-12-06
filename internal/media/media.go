// Package media mengelola pustaka media: penyimpanan file, validasi upload,
// dan metadata. Klien tidak pernah dipercaya: isi file diperiksa di server.
package media

import (
	"context"
	"errors"
	"io"
)

const (
	// MaxUploadBytes adalah batas keras ukuran satu file.
	MaxUploadBytes = 10 << 20 // 10 MiB
	// MaxDimension adalah sisi terpanjang gambar yang diterima (piksel).
	MaxDimension = 12000
	// MaxPixels membatasi lebar x tinggi (mencegah decompression bomb).
	MaxPixels = 50_000_000
)

var (
	ErrNotFound        = errors.New("media tidak ditemukan")
	ErrInvalidKey      = errors.New("kunci penyimpanan tidak valid")
	ErrTooLarge        = errors.New("ukuran file melebihi batas")
	ErrUnsupportedType = errors.New("jenis file tidak didukung (hanya JPEG, PNG, GIF, dan WebP)")
	ErrTypeMismatch    = errors.New("isi file tidak sesuai dengan ekstensinya")
	ErrInvalidImage    = errors.New("file bukan gambar yang valid")
)

// Storage adalah abstraksi penyimpanan file. Implementasi lokal ada di
// storage_local.go; adapter object storage bisa ditambahkan nanti tanpa
// mengubah pemanggil.
//
// Semua method menerima kunci buatan server (lihat NewKey), bukan nama dari klien.
type Storage interface {
	// Save menulis isi r ke kunci dan mengembalikan jumlah byte yang ditulis.
	Save(ctx context.Context, key string, r io.Reader) (int64, error)
	// Open membuka file; mengembalikan ErrNotFound bila tidak ada.
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	// Delete menghapus file; tidak error bila file sudah tidak ada.
	Delete(ctx context.Context, key string) error
	// URL mengembalikan alamat publik file.
	URL(key string) string
}