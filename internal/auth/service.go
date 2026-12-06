package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"nusacms/internal/security"
)

// Config mengatur kebijakan sesi dan lockout.
type Config struct {
	SessionTTL       time.Duration // masa berlaku sesi biasa
	RememberTTL      time.Duration // masa berlaku sesi "remember me"
	IdleTimeout      time.Duration // sesi biasa mati jika diam selama ini
	MaxLoginAttempts int           // gagal per akun/identifier dalam AttemptWindow
	MaxIPAttempts    int           // gagal per IP dalam AttemptWindow
	AttemptWindow    time.Duration
	LockDuration     time.Duration
}

// DefaultConfig mengembalikan kebijakan awal yang wajar.
func DefaultConfig() Config {
	return Config{
		SessionTTL:       12 * time.Hour,
		RememberTTL:      30 * 24 * time.Hour,
		IdleTimeout:      2 * time.Hour,
		MaxLoginAttempts: 5,
		MaxIPAttempts:    30,
		AttemptWindow:    15 * time.Minute,
		LockDuration:     15 * time.Minute,
	}
}

// Service adalah logika bisnis autentikasi.
type Service struct {
	store  Store
	hasher *security.PasswordHasher
	cfg    Config
	log    *slog.Logger
	now    func() time.Time
}

func NewService(store Store, hasher *security.PasswordHasher, cfg Config, log *slog.Logger) *Service {
	return &Service{store: store, hasher: hasher, cfg: cfg, log: log, now: time.Now}
}

// LoginInput adalah data login dari lapisan HTTP.
type LoginInput struct {
	Identifier string // email atau username
	Password   string
	UserAgent  string
	IP         netip.Addr
	RememberMe bool
}

// LoginResult berisi token mentah yang HANYA boleh dikirim lewat cookie.
type LoginResult struct {
	Token   string
	Session *Session
	User    *User
}

// Login memverifikasi kredensial dan membuat sesi baru. Setiap login selalu
// menerbitkan token baru, sehingga session fixation tidak mungkin terjadi.
func (s *Service) Login(ctx context.Context, in LoginInput) (*LoginResult, error) {
	identifier := strings.ToLower(strings.TrimSpace(in.Identifier))
	if identifier == "" || len(identifier) > 254 || in.Password == "" || len(in.Password) > 1024 {
		return nil, ErrInvalidCredentials
	}
	ip := normalizeIP(in.IP)
	agent := truncate(in.UserAgent, 512)

	// Throttle berbasis IP dan identifier (berlaku juga untuk akun yang tidak ada).
	nIP, err := s.store.CountFailedByIP(ctx, ip, s.cfg.AttemptWindow)
	if err != nil {
		return nil, fmt.Errorf("count failed by ip: %w", err)
	}
	if nIP >= int64(s.cfg.MaxIPAttempts) {
		return nil, ErrTooManyAttempts
	}
	nID, err := s.store.CountFailedByIdentifier(ctx, identifier, s.cfg.AttemptWindow)
	if err != nil {
		return nil, fmt.Errorf("count failed by identifier: %w", err)
	}
	if nID >= int64(s.cfg.MaxLoginAttempts) {
		return nil, ErrTooManyAttempts
	}

	ua, err := s.store.FindUserForLogin(ctx, identifier)
	if errors.Is(err, ErrNotFound) {
		s.hasher.DummyVerify(in.Password) // samakan waktu respons
		s.recordAttempt(ctx, Attempt{Identifier: identifier, IP: ip, UserAgent: agent, FailureReason: "unknown_user"})
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}

	if ua.LockedUntil != nil && ua.LockedUntil.After(s.now()) {
		s.hasher.DummyVerify(in.Password)
		s.recordAttempt(ctx, Attempt{Identifier: identifier, UserID: ua.ID, IP: ip, UserAgent: agent, FailureReason: "locked"})
		return nil, ErrTooManyAttempts
	}

	ok, verr := s.hasher.Verify(in.Password, ua.PasswordHash)
	if verr != nil {
		s.log.ErrorContext(ctx, "stored password hash is invalid", "user_id", ua.ID)
	}
	if verr != nil || !ok {
		if err := s.store.RegisterFailure(ctx, ua.ID, s.cfg.MaxLoginAttempts, s.cfg.LockDuration); err != nil {
			s.log.ErrorContext(ctx, "register login failure", "error", err)
		}
		s.recordAttempt(ctx, Attempt{Identifier: identifier, UserID: ua.ID, IP: ip, UserAgent: agent, FailureReason: "bad_password"})
		return nil, ErrInvalidCredentials
	}

	// Password benar: status akun boleh diberitahukan dengan aman.
	switch ua.Status {
	case StatusActive:
	case StatusPending:
		s.recordAttempt(ctx, Attempt{Identifier: identifier, UserID: ua.ID, IP: ip, UserAgent: agent, FailureReason: "unverified"})
		return nil, ErrEmailNotVerified
	default:
		s.recordAttempt(ctx, Attempt{Identifier: identifier, UserID: ua.ID, IP: ip, UserAgent: agent, FailureReason: "suspended"})
		return nil, ErrInvalidCredentials
	}

	token, err := security.NewToken(32)
	if err != nil {
		return nil, err
	}
	csrfSecret, err := security.NewSecret(32)
	if err != nil {
		return nil, err
	}
	ttl := s.cfg.SessionTTL
	if in.RememberMe {
		ttl = s.cfg.RememberTTL
	}
	sess, err := s.store.CreateSession(ctx, NewSession{
		UserID:     ua.ID,
		TokenHash:  security.HashTokenBytes(token),
		CSRFSecret: csrfSecret,
		IP:         ip,
		UserAgent:  agent,
		RememberMe: in.RememberMe,
		ExpiresAt:  s.now().Add(ttl),
	})
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	if err := s.store.RecordSuccess(ctx, ua.ID, ip); err != nil {
		s.log.WarnContext(ctx, "record login success", "error", err)
	}
	s.recordAttempt(ctx, Attempt{Identifier: identifier, UserID: ua.ID, IP: ip, UserAgent: agent, Success: true})

	user := ua.User
	return &LoginResult{Token: token, Session: sess, User: &user}, nil
}

// Authenticate memvalidasi token sesi dari cookie.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	if token == "" || len(token) > 128 {
		return nil, ErrSessionInvalid
	}
	sess, err := s.store.FindActiveSession(ctx, security.HashTokenBytes(token))
	if errors.Is(err, ErrNotFound) {
		return nil, ErrSessionInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}

	now := s.now()
	if !sess.RememberMe && now.Sub(sess.LastSeenAt) > s.cfg.IdleTimeout {
		s.revoke(ctx, sess.ID)
		return nil, ErrSessionInvalid
	}

	user, err := s.store.FindUserByID(ctx, sess.UserID)
	if errors.Is(err, ErrNotFound) {
		s.revoke(ctx, sess.ID)
		return nil, ErrSessionInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("find session user: %w", err)
	}
	if user.Status != StatusActive {
		s.revoke(ctx, sess.ID)
		return nil, ErrSessionInvalid
	}

	// Batasi penulisan: sentuh sesi paling sering sekali per menit.
	if now.Sub(sess.LastSeenAt) > time.Minute {
		if err := s.store.TouchSession(ctx, sess.ID); err != nil {
			s.log.WarnContext(ctx, "touch session", "error", err)
		}
	}
	return &Principal{User: user, Session: sess}, nil
}

// Logout mencabut sesi.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if err := s.store.RevokeSession(ctx, sessionID); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

// RotateSession menerbitkan token baru untuk sesi yang sama dan membatalkan
// token lama. Panggil setelah perubahan hak/kredensial (mis. ganti password).
// Jangan dipanggil periodik di setiap request: request HTMX paralel yang masih
// membawa token lama akan gagal dan pengguna terlempar keluar.
func (s *Service) RotateSession(ctx context.Context, sessionID string) (string, error) {
	token, err := security.NewToken(32)
	if err != nil {
		return "", err
	}
	if err := s.store.RotateSession(ctx, sessionID, security.HashTokenBytes(token)); err != nil {
		return "", fmt.Errorf("rotate session: %w", err)
	}
	return token, nil
}

func (s *Service) revoke(ctx context.Context, id string) {
	if err := s.store.RevokeSession(ctx, id); err != nil {
		s.log.WarnContext(ctx, "revoke session", "error", err)
	}
}

func (s *Service) recordAttempt(ctx context.Context, a Attempt) {
	if err := s.store.RecordAttempt(ctx, a); err != nil {
		s.log.WarnContext(ctx, "record login attempt", "error", err)
	}
}

// normalizeIP memastikan IP valid; kolom login_attempts.ip_address NOT NULL.
func normalizeIP(ip netip.Addr) netip.Addr {
	if !ip.IsValid() {
		return netip.IPv4Unspecified()
	}
	return ip.Unmap()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
