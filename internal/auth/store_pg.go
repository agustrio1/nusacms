package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"nusacms/internal/database/sqlc"
)

// PGStore mengimplementasikan Store dengan sqlc.
type PGStore struct {
	q *sqlc.Queries
}

func NewPGStore(db sqlc.DBTX) *PGStore {
	return &PGStore{q: sqlc.New(db)}
}

var _ Store = (*PGStore)(nil)

func (s *PGStore) FindUserForLogin(ctx context.Context, identifier string) (*UserAuth, error) {
	row, err := s.q.GetUserByLogin(ctx, identifier)
	if err != nil {
		return nil, mapErr(err)
	}
	ua := &UserAuth{User: userFromRow(row), PasswordHash: row.PasswordHash}
	if row.LockedUntil.Valid {
		t := row.LockedUntil.Time
		ua.LockedUntil = &t
	}
	return ua, nil
}

func (s *PGStore) FindUserByID(ctx context.Context, id string) (*User, error) {
	uid, err := toUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := s.q.GetUserByID(ctx, uid)
	if err != nil {
		return nil, mapErr(err)
	}
	u := userFromRow(row)
	return &u, nil
}

func (s *PGStore) CountFailedByIdentifier(ctx context.Context, identifier string, window time.Duration) (int64, error) {
	return s.q.CountRecentFailedLoginsByIdentifier(ctx, sqlc.CountRecentFailedLoginsByIdentifierParams{
		Identifier:    identifier,
		WindowSeconds: int32(window.Seconds()),
	})
}

func (s *PGStore) CountFailedByIP(ctx context.Context, ip netip.Addr, window time.Duration) (int64, error) {
	return s.q.CountRecentFailedLoginsByIP(ctx, sqlc.CountRecentFailedLoginsByIPParams{
		IpAddress:     ip,
		WindowSeconds: int32(window.Seconds()),
	})
}

func (s *PGStore) RecordAttempt(ctx context.Context, a Attempt) error {
	var uid pgtype.UUID
	if a.UserID != "" {
		var err error
		if uid, err = toUUID(a.UserID); err != nil {
			return err
		}
	}
	return s.q.RecordLoginAttempt(ctx, sqlc.RecordLoginAttemptParams{
		Identifier:    a.Identifier,
		UserID:        uid,
		IpAddress:     a.IP,
		UserAgent:     a.UserAgent,
		Success:       a.Success,
		FailureReason: pgtype.Text{String: a.FailureReason, Valid: a.FailureReason != ""},
	})
}

func (s *PGStore) RegisterFailure(ctx context.Context, userID string, maxAttempts int, lock time.Duration) error {
	uid, err := toUUID(userID)
	if err != nil {
		return err
	}
	_, err = s.q.RegisterLoginFailure(ctx, sqlc.RegisterLoginFailureParams{
		MaxAttempts: int32(maxAttempts),
		LockSeconds: int32(lock.Seconds()),
		ID:          uid,
	})
	return err
}

func (s *PGStore) RecordSuccess(ctx context.Context, userID string, ip netip.Addr) error {
	uid, err := toUUID(userID)
	if err != nil {
		return err
	}
	return s.q.RecordLoginSuccess(ctx, sqlc.RecordLoginSuccessParams{
		IpAddress: addrPtr(ip),
		ID:        uid,
	})
}

func (s *PGStore) CreateSession(ctx context.Context, ns NewSession) (*Session, error) {
	uid, err := toUUID(ns.UserID)
	if err != nil {
		return nil, err
	}
	row, err := s.q.CreateSession(ctx, sqlc.CreateSessionParams{
		UserID:     uid,
		TokenHash:  ns.TokenHash,
		CsrfSecret: ns.CSRFSecret,
		IpAddress:  addrPtr(ns.IP),
		UserAgent:  ns.UserAgent,
		RememberMe: ns.RememberMe,
		ExpiresAt:  pgtype.Timestamptz{Time: ns.ExpiresAt, Valid: true},
	})
	if err != nil {
		return nil, err
	}
	return sessionFromRow(row), nil
}

func (s *PGStore) FindActiveSession(ctx context.Context, tokenHash []byte) (*Session, error) {
	row, err := s.q.GetActiveSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		return nil, mapErr(err)
	}
	return sessionFromRow(row), nil
}

func (s *PGStore) TouchSession(ctx context.Context, id string) error {
	uid, err := toUUID(id)
	if err != nil {
		return err
	}
	return s.q.TouchSession(ctx, uid)
}

func (s *PGStore) RotateSession(ctx context.Context, id string, newTokenHash []byte) error {
	uid, err := toUUID(id)
	if err != nil {
		return err
	}
	return s.q.RotateSessionToken(ctx, sqlc.RotateSessionTokenParams{
		TokenHash: newTokenHash,
		ID:        uid,
	})
}

func (s *PGStore) RevokeSession(ctx context.Context, id string) error {
	uid, err := toUUID(id)
	if err != nil {
		return err
	}
	return s.q.RevokeSession(ctx, uid)
}

// --- konversi ---

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func toUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return u, fmt.Errorf("invalid uuid: %w", err)
	}
	return u, nil
}

func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func addrPtr(a netip.Addr) *netip.Addr {
	if !a.IsValid() {
		return nil
	}
	return &a
}

func userFromRow(r sqlc.User) User {
	return User{
		ID:            uuidString(r.ID),
		Email:         r.Email,
		Username:      r.Username,
		DisplayName:   r.DisplayName,
		Status:        r.Status,
		Locale:        r.Locale,
		Timezone:      r.Timezone,
		EmailVerified: r.EmailVerifiedAt.Valid,
	}
}

func sessionFromRow(r sqlc.Session) *Session {
	return &Session{
		ID:         uuidString(r.ID),
		UserID:     uuidString(r.UserID),
		CSRFSecret: r.CsrfSecret,
		RememberMe: r.RememberMe,
		CreatedAt:  r.CreatedAt.Time,
		LastSeenAt: r.LastSeenAt.Time,
		ExpiresAt:  r.ExpiresAt.Time,
	}
}
