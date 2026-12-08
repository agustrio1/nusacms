package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	_ "image/gif"  // mendaftarkan decoder GIF
	_ "image/jpeg" // mendaftarkan decoder JPEG
	_ "image/png"  // mendaftarkan decoder PNG
	"io"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	_ "golang.org/x/image/webp" // mendaftarkan decoder WebP (perlu go get)
)

// formatInfo memetakan nama format decoder ke MIME dan ekstensi kanonik.
var formatInfo = map[string]struct{ MIME, Ext string }{
	"jpeg": {"image/jpeg", ".jpg"},
	"png":  {"image/png", ".png"},
	"gif":  {"image/gif", ".gif"},
	"webp": {"image/webp", ".webp"},
}

// claimedFormat: ekstensi dari nama file klien menjadi nama format.
var claimedFormat = map[string]string{
	".jpg": "jpeg", ".jpeg": "jpeg", ".png": "png", ".gif": "gif", ".webp": "webp",
}

// sniffedFormat: hasil http.DetectContentType menjadi nama format.
var sniffedFormat = map[string]string{
	"image/jpeg": "jpeg", "image/png": "png", "image/gif": "gif", "image/webp": "webp",
}

// Upload adalah file yang sudah lolos pemeriksaan. Ext dan MIME dibuat
// server dari isi file, bukan dari nama file klien.
type Upload struct {
	Data   []byte
	MIME   string
	Ext    string // kanonik: .jpg, .png, .gif, .webp
	Width  int
	Height int
	SHA256 string // hex
}

// Inspect membaca maksimal maxBytes dari r dan memastikan isinya gambar
// yang aman: ekstensi, tipe hasil deteksi isi, dan decoder harus sepakat,
// dan dimensinya wajar. maxBytes <= 0 atau di atas MaxUploadBytes dianggap
// MaxUploadBytes.
func Inspect(r io.Reader, filename string, maxBytes int64) (*Upload, error) {
	if maxBytes <= 0 || maxBytes > MaxUploadBytes {
		maxBytes = MaxUploadBytes
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrTooLarge
	}
	if len(data) == 0 {
		return nil, ErrInvalidImage
	}

	claimed, ok := claimedFormat[strings.ToLower(path.Ext(baseName(filename)))]
	if !ok {
		return nil, ErrUnsupportedType
	}
	sniffed, ok := sniffedFormat[http.DetectContentType(data)]
	if !ok {
		return nil, ErrUnsupportedType
	}
	if sniffed != claimed {
		return nil, ErrTypeMismatch
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != sniffed {
		return nil, ErrInvalidImage
	}
	if cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > MaxDimension || cfg.Height > MaxDimension ||
		int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, ErrInvalidImage
	}

	sum := sha256.Sum256(data)
	info := formatInfo[format]
	return &Upload{
		Data: data, MIME: info.MIME, Ext: info.Ext,
		Width: cfg.Width, Height: cfg.Height,
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

func baseName(filename string) string {
	return path.Base(strings.ReplaceAll(filename, `\`, "/"))
}

// DisplayName membuat judul awal dari nama file klien: tanpa folder,
// tanpa ekstensi, tanpa karakter kontrol, maksimal 200 karakter.
// Hanya untuk tampilan; tidak pernah dipakai sebagai path.
func DisplayName(filename string) string {
	b := baseName(filename)
	b = strings.TrimSuffix(b, path.Ext(b))
	b = strings.ToValidUTF8(b, "")
	b = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return -1
		}
		return r
	}, b)
	b = strings.Join(strings.Fields(b), " ")
	if b == "" || b == "." {
		return "media"
	}
	if utf8.RuneCountInString(b) > 200 {
		b = string([]rune(b)[:200])
	}
	return b
}
