// Package auth berisi logika autentikasi: login, sesi, dan lockout.
package auth

import (
	"context"
	"errors"
	"net/netip"
	"time"
)

var (
	ErrNotFound           = errors.New("auth: not found")
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrTooManyAttempts    = errors.New("auth: too many attempts")
	ErrEmailNotVerified   = errors.New("auth: email not verified")
	ErrSessionInvalid     = errors.New("auth: session invalid")
)

const (
	StatusActive    = "active"
	StatusPending   = "pending"
	StatusSuspended = "suspended"
)

// User adalah data akun yang aman dibagikan ke lapisan HTTP (tanpa hash password).
type User struct {
	ID            string
	Email         string
	Username      string
	DisplayName   string
	Status        string
	Locale        string
	Timezone      string
	EmailVerified bool
}

// UserAuth hanya dipakai di dalam paket auth untuk proses login.
type UserAuth struct {
	User
	PasswordHash string
	LockedUntil  *time.Time
}

// Session adalah sesi aktif di database.
type Session struct {
	ID         string
	UserID     string
	CSRFSecret []byte
	RememberMe bool
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// NewSession adalah input pembuatan sesi. TokenHash = SHA-256 token mentah.
type NewSession struct {
	UserID     string
	TokenHash  []byte
	CSRFSecret []byte
	IP         netip.Addr
	UserAgent  string
	RememberMe bool
	ExpiresAt  time.Time
}

// Attempt adalah satu catatan percobaan login.
type Attempt struct {
	Identifier    string
	UserID        string // kosong jika akun tidak ditemukan
	IP            netip.Addr
	UserAgent     string
	Success       bool
	FailureReason string
}

// Principal adalah hasil autentikasi sebuah request.
type Principal struct {
	User    *User
	Session *Session
}

// Store adalah akses data yang dibutuhkan Service.
type Store interface {
	FindUserForLogin(ctx context.Context, identifier string) (*UserAuth, error)
	FindUserByID(ctx context.Context, id string) (*User, error)

	CountFailedByIdentifier(ctx context.Context, identifier string, window time.Duration) (int64, error)
	CountFailedByIP(ctx context.Context, ip netip.Addr, window time.Duration) (int64, error)
	RecordAttempt(ctx context.Context, a Attempt) error
	RegisterFailure(ctx context.Context, userID string, maxAttempts int, lock time.Duration) error
	RecordSuccess(ctx context.Context, userID string, ip netip.Addr) error

	CreateSession(ctx context.Context, ns NewSession) (*Session, error)
	FindActiveSession(ctx context.Context, tokenHash []byte) (*Session, error)
	TouchSession(ctx context.Context, id string) error
	RotateSession(ctx context.Context, id string, newTokenHash []byte) error
	RevokeSession(ctx context.Context, id string) error
}
