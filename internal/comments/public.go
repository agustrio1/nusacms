package comments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrFlood: terlalu banyak komentar dari satu alamat dalam waktu singkat.
var ErrFlood = errors.New("terlalu banyak komentar dalam waktu singkat, coba lagi nanti")

const msgForm = "formulir tidak valid atau kedaluwarsa, muat ulang halaman lalu coba lagi"

// SpamStore adalah akses data yang dibutuhkan Guard.
type SpamStore interface {
	CountRecentByIP(ctx context.Context, ip string, since time.Time) (int64, error)
	HasDuplicate(ctx context.Context, postID, email, content string, since time.Time) (bool, error)
	HasApproved(ctx context.Context, email string) (bool, error)
}

// ParseID menormalkan UUID (untuk handler publik).
func ParseID(s string) (string, bool) { return normUUID(s) }

// Guard menilai komentar dari jalur publik. Bila SetSettings dipanggil,
// kebijakan tamu dan persetujuan mengikuti pengaturan Diskusi; selain itu
// dipakai field AllowGuests dan mode manual.
type Guard struct {
	AllowGuests bool          // dipakai bila tanpa SettingsProvider
	MinAge      time.Duration // formulir minimal setua ini (anti-bot)
	MaxAge      time.Duration // formulir maksimal setua ini
	MaxLinks    int           // lebih dari ini = spam
	MaxPerIP    int           // komentar per IP dalam IPWindow
	IPWindow    time.Duration
	DupWindow   time.Duration

	key   []byte
	store SpamStore
	prov  *SettingsProvider
	now   func() time.Time
}

// NewGuard membuat Guard. secret dipakai menandatangani token formulir.
func NewGuard(secret string, store SpamStore) *Guard {
	sum := sha256.Sum256([]byte("nusacms-comment-form|" + secret))
	return &Guard{
		AllowGuests: true,
		MinAge:      3 * time.Second,
		MaxAge:      6 * time.Hour,
		MaxLinks:    3,
		MaxPerIP:    10,
		IPWindow:    10 * time.Minute,
		DupWindow:   24 * time.Hour,
		key:         sum[:],
		store:       store,
		now:         time.Now,
	}
}

// SetSettings menyambungkan pengaturan Diskusi.
func (g *Guard) SetSettings(p *SettingsProvider) { g.prov = p }

func (g *Guard) cfg(ctx context.Context) Settings {
	if g.prov != nil {
		return g.prov.Get(ctx)
	}
	return Settings{AllowGuests: g.AllowGuests, Approval: ApprovalManual, MaxDepth: DefaultMaxDepth}
}

func (g *Guard) sign(postID string, unix int64) []byte {
	m := hmac.New(sha256.New, g.key)
	m.Write([]byte(postID + "|" + strconv.FormatInt(unix, 10)))
	return m.Sum(nil)
}

// Token menerbitkan token formulir untuk satu artikel. Kosong bila postID
// bukan UUID.
func (g *Guard) Token(postID string) string {
	pid, ok := normUUID(postID)
	if !ok {
		return ""
	}
	unix := g.now().Unix()
	return strconv.FormatInt(unix, 10) + "." + hex.EncodeToString(g.sign(pid, unix))
}

func (g *Guard) verifyToken(postID, tok string) error {
	pid, ok := normUUID(postID)
	if !ok {
		return invalidf("%s", msgForm)
	}
	ts, macHex, found := strings.Cut(strings.TrimSpace(tok), ".")
	if !found {
		return invalidf("%s", msgForm)
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return invalidf("%s", msgForm)
	}
	got, err := hex.DecodeString(macHex)
	if err != nil || !hmac.Equal(got, g.sign(pid, unix)) {
		return invalidf("%s", msgForm)
	}
	age := g.now().Sub(time.Unix(unix, 0))
	if age > g.MaxAge || age < -time.Minute {
		return invalidf("%s", msgForm)
	}
	if age < g.MinAge {
		return invalidf("terlalu cepat, tunggu sebentar lalu kirim lagi")
	}
	return nil
}

// GuardInput adalah data yang dinilai Guard.
type GuardInput struct {
	PostID   string
	Token    string
	Honeypot string
	Email    string
	Content  string
	IP       string
	LoggedIn bool
	Trusted  bool // moderator
}

// Verdict: Drop berarti buang diam-diam (bot); selain itu Status adalah
// status awal komentar.
type Verdict struct {
	Drop   bool
	Status Status
}

// Check menilai komentar. Galat bertipe input (IsClientError) aman
// ditampilkan; ErrFlood sebaiknya dibalas 429.
func (g *Guard) Check(ctx context.Context, in GuardInput) (Verdict, error) {
	if strings.TrimSpace(in.Honeypot) != "" {
		return Verdict{Drop: true}, nil
	}
	cfg := g.cfg(ctx)
	if !in.LoggedIn && !cfg.AllowGuests {
		return Verdict{}, invalidf("anda harus masuk untuk berkomentar")
	}
	if err := g.verifyToken(in.PostID, in.Token); err != nil {
		return Verdict{}, err
	}
	if in.Trusted {
		return Verdict{Status: StatusApproved}, nil
	}

	now := g.now()
	if ip := cleanIP(in.IP); ip != "" && g.store != nil {
		n, err := g.store.CountRecentByIP(ctx, ip, now.Add(-g.IPWindow))
		if err != nil {
			return Verdict{}, err
		}
		if n >= int64(g.MaxPerIP) {
			return Verdict{}, ErrFlood
		}
	}

	// Duplikat dan persetujuan otomatis hanya bila isian valid; selain itu
	// Submit yang menolak.
	email, emailErr := normalizeEmail(in.Email)
	if g.store != nil && emailErr == nil {
		if content, err := cleanContent(in.Content); err == nil {
			pid, _ := normUUID(in.PostID)
			dup, err := g.store.HasDuplicate(ctx, pid, email, content, now.Add(-g.DupWindow))
			if err != nil {
				return Verdict{}, err
			}
			if dup {
				return Verdict{}, invalidf("komentar yang sama sudah pernah dikirim")
			}
		}
	}

	if countLinks(in.Content) > g.MaxLinks {
		return Verdict{Status: StatusSpam}, nil
	}

	if cfg.Approval == ApprovalPrevious && g.store != nil && emailErr == nil {
		known, err := g.store.HasApproved(ctx, email)
		if err != nil {
			return Verdict{}, err
		}
		if known {
			return Verdict{Status: StatusApproved}, nil
		}
	}
	return Verdict{Status: StatusPending}, nil
}

// countLinks menghitung kemunculan tautan di teks.
func countLinks(s string) int {
	s = strings.ToLower(s)
	return strings.Count(s, "http://") + strings.Count(s, "https://") + strings.Count(s, "www.")
}
