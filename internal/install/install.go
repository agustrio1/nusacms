// Package install memasang NusaCMS pertama kali: membuat Super Admin
// pertama dan pengaturan dasar situs, seperti installer WordPress.
package install

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAlreadyInstalled dikembalikan bila sudah ada pengguna di database.
var ErrAlreadyInstalled = errors.New("install: already installed")

// Batas panjang password, sama dengan kebijakan login.
const (
	MinPasswordLen = 10
	MaxPasswordLen = 128
)

// advisoryLockKey adalah kunci acak yang menyerialkan pemasangan bersamaan.
const advisoryLockKey int64 = 7424001001

var usernameRe = regexp.MustCompile(`^[a-z0-9_.-]{3,40}$`)

// PasswordHasher di-hash dengan Argon2id oleh paket security.
type PasswordHasher interface {
	Hash(password string) (string, error)
}

// Input adalah isian formulir installer.
type Input struct {
	SiteTitle        string
	Username         string
	Email            string
	DisplayName      string
	Password         string
	DiscourageSearch bool
}

// Normalized merapikan isian: spasi dipangkas, username dan email huruf kecil,
// nama tampilan default ke username.
func (in Input) Normalized() Input {
	in.SiteTitle = strings.TrimSpace(in.SiteTitle)
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	return in
}

// Validate memeriksa isian yang sudah dinormalkan dan mengembalikan pesan
// per field (kunci = nama field formulir). Map kosong berarti valid.
func (in Input) Validate(confirm string) map[string]string {
	errs := map[string]string{}

	if n := utf8.RuneCountInString(in.SiteTitle); n < 1 || n > 100 {
		errs["site_title"] = "Judul situs wajib diisi (maksimal 100 karakter)."
	}
	if !usernameRe.MatchString(in.Username) {
		errs["username"] = "Username 3 sampai 40 karakter: huruf kecil, angka, titik, garis bawah, atau tanda hubung."
	}
	if !validEmail(in.Email) {
		errs["email"] = "Alamat email tidak valid."
	}
	if n := utf8.RuneCountInString(in.DisplayName); n < 1 || n > 100 {
		errs["display_name"] = "Nama tampilan maksimal 100 karakter."
	}

	n := utf8.RuneCountInString(in.Password)
	switch {
	case n < MinPasswordLen:
		errs["password"] = fmt.Sprintf("Password minimal %d karakter.", MinPasswordLen)
	case n > MaxPasswordLen:
		errs["password"] = fmt.Sprintf("Password maksimal %d karakter.", MaxPasswordLen)
	case strings.EqualFold(in.Password, in.Username) || strings.EqualFold(in.Password, in.Email):
		errs["password"] = "Password tidak boleh sama dengan username atau email."
	}
	if _, bad := errs["password"]; !bad && in.Password != confirm {
		errs["password_confirm"] = "Konfirmasi password tidak cocok."
	}
	return errs
}

func validEmail(s string) bool {
	if s == "" || len(s) > 254 {
		return false
	}
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s
}

// Service menjalankan pemasangan pertama.
type Service struct {
	pool      *pgxpool.Pool
	hasher    PasswordHasher
	installed atomic.Bool
}

// NewService membuat Service.
func NewService(pool *pgxpool.Pool, hasher PasswordHasher) *Service {
	return &Service{pool: pool, hasher: hasher}
}

// IsInstalled: true bila sudah ada pengguna (termasuk yang di-soft-delete).
// Hasil "true" disimpan di memori; sebelum itu dicek ke database.
func (s *Service) IsInstalled(ctx context.Context) (bool, error) {
	if s.installed.Load() {
		return true, nil
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&exists); err != nil {
		return false, fmt.Errorf("check installed: %w", err)
	}
	if exists {
		s.installed.Store(true)
	}
	return exists, nil
}

// Install membuat Super Admin pertama dan pengaturan dasar dalam satu
// transaksi. Input harus sudah dinormalkan dan lolos Validate.
func (s *Service) Install(ctx context.Context, in Input) error {
	// Hash di luar transaksi agar kunci tidak ditahan selama Argon2id berjalan.
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Menyerialkan pemasangan bersamaan; kunci dilepas saat transaksi selesai.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, advisoryLockKey); err != nil {
		return fmt.Errorf("advisory lock: %w", err)
	}

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&exists); err != nil {
		return fmt.Errorf("check users: %w", err)
	}
	if exists {
		s.installed.Store(true)
		return ErrAlreadyInstalled
	}

	var userID string
	err = tx.QueryRow(ctx,
		`INSERT INTO users (email, username, display_name, password_hash, status, email_verified_at)
		 VALUES ($1::text, $2::text, $3, $4, 'active', now())
		 RETURNING id::text`,
		in.Email, in.Username, in.DisplayName, hash,
	).Scan(&userID)
	if err != nil {
		return fmt.Errorf("insert admin: %w", err)
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id)
		 SELECT $1::text::uuid, id FROM roles WHERE slug = 'super-admin'`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("assign super-admin: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("install: role super-admin tidak ditemukan; jalankan migrasi dulu")
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO settings (key, value, group_name, is_public, updated_by)
		 VALUES ('site.title', to_jsonb($1::text), 'general', true, $2::text::uuid)
		 ON CONFLICT (key) DO UPDATE
		 SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by`,
		in.SiteTitle, userID,
	); err != nil {
		return fmt.Errorf("save site title: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO settings (key, value, group_name, is_public, updated_by)
		 VALUES ('seo.noindex_site', to_jsonb($1::boolean), 'seo', true, $2::text::uuid)
		 ON CONFLICT (key) DO UPDATE
		 SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by`,
		in.DiscourageSearch, userID,
	); err != nil {
		return fmt.Errorf("save seo setting: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	s.installed.Store(true)
	return nil
}
