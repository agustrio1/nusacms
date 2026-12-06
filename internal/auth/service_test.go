package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"nusacms/internal/security"
)

type fakeStore struct {
	users       map[string]*UserAuth
	sessions    map[string]*Session
	revoked     map[string]bool
	failedIdent map[string]int64
	failedIP    int64
	n           int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:       map[string]*UserAuth{},
		sessions:    map[string]*Session{},
		revoked:     map[string]bool{},
		failedIdent: map[string]int64{},
	}
}

func (f *fakeStore) FindUserForLogin(_ context.Context, id string) (*UserAuth, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) FindUserByID(_ context.Context, id string) (*User, error) {
	for _, u := range f.users {
		if u.ID == id {
			c := u.User
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) CountFailedByIdentifier(_ context.Context, id string, _ time.Duration) (int64, error) {
	return f.failedIdent[id], nil
}

func (f *fakeStore) CountFailedByIP(_ context.Context, _ netip.Addr, _ time.Duration) (int64, error) {
	return f.failedIP, nil
}

func (f *fakeStore) RecordAttempt(_ context.Context, a Attempt) error {
	if !a.Success {
		f.failedIdent[a.Identifier]++
		f.failedIP++
	}
	return nil
}

func (f *fakeStore) RegisterFailure(context.Context, string, int, time.Duration) error { return nil }
func (f *fakeStore) RecordSuccess(context.Context, string, netip.Addr) error           { return nil }
func (f *fakeStore) TouchSession(context.Context, string) error                        { return nil }

func (f *fakeStore) CreateSession(_ context.Context, ns NewSession) (*Session, error) {
	f.n++
	s := &Session{
		ID: fmt.Sprintf("s%d", f.n), UserID: ns.UserID, CSRFSecret: ns.CSRFSecret,
		RememberMe: ns.RememberMe, CreatedAt: time.Now(), LastSeenAt: time.Now(), ExpiresAt: ns.ExpiresAt,
	}
	f.sessions[string(ns.TokenHash)] = s
	return s, nil
}

func (f *fakeStore) FindActiveSession(_ context.Context, h []byte) (*Session, error) {
	s, ok := f.sessions[string(h)]
	if !ok || f.revoked[s.ID] {
		return nil, ErrNotFound
	}
	return s, nil
}

func (f *fakeStore) RotateSession(_ context.Context, id string, newHash []byte) error {
	for k, s := range f.sessions {
		if s.ID == id {
			delete(f.sessions, k)
			f.sessions[string(newHash)] = s
			return nil
		}
	}
	return ErrNotFound
}

func (f *fakeStore) RevokeSession(_ context.Context, id string) error {
	f.revoked[id] = true
	return nil
}

const testPassword = "kata-sandi-panjang-123"

func newTestService(t *testing.T) *Service {
	t.Helper()
	h, err := security.NewPasswordHasher(security.PasswordParams{Memory: 8 * 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := h.Hash(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	fs := newFakeStore()
	fs.users["budi@example.com"] = &UserAuth{
		User:         User{ID: "u1", Email: "budi@example.com", Username: "budi", Status: StatusActive},
		PasswordHash: hash,
	}
	return NewService(fs, h, DefaultConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func input(identifier, password string) LoginInput {
	return LoginInput{Identifier: identifier, Password: password, IP: netip.MustParseAddr("203.0.113.5")}
}

func TestLoginAuthenticateLogout(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	res, err := svc.Login(ctx, input(" Budi@Example.com ", testPassword))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	p, err := svc.Authenticate(ctx, res.Token)
	if err != nil || p.User.ID != "u1" {
		t.Fatalf("authenticate: %v", err)
	}

	if err := svc.Logout(ctx, p.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, res.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("setelah logout harus ErrSessionInvalid, dapat %v", err)
	}
}

func TestGenericErrors(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	if _, err := svc.Login(ctx, input("budi@example.com", "salah-salah")); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("password salah: %v", err)
	}
	if _, err := svc.Login(ctx, input("tidak-ada@example.com", testPassword)); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("akun tidak ada: %v", err)
	}
}

func TestThrottleAfterTooManyFailures(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	for i := 0; i < DefaultConfig().MaxLoginAttempts; i++ {
		_, _ = svc.Login(ctx, input("budi@example.com", "salah-salah"))
	}
	if _, err := svc.Login(ctx, input("budi@example.com", testPassword)); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("harus ErrTooManyAttempts, dapat %v", err)
	}
}

func TestRotateSession(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	res, err := svc.Login(ctx, input("budi@example.com", testPassword))
	if err != nil {
		t.Fatal(err)
	}
	newToken, err := svc.RotateSession(ctx, res.Session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, res.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatal("token lama harus ditolak")
	}
	if _, err := svc.Authenticate(ctx, newToken); err != nil {
		t.Fatalf("token baru harus diterima: %v", err)
	}
}
