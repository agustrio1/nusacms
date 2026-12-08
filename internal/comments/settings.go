package comments

import (
	"context"
	"sync"
	"time"
)

const (
	ApprovalManual   = "manual"   // semua komentar menunggu moderasi
	ApprovalPrevious = "previous" // otomatis disetujui bila email pernah disetujui
)

const settingsTTL = 30 * time.Second

// Settings adalah pengaturan Diskusi.
type Settings struct {
	AllowGuests  bool
	Approval     string
	MaxDepth     int
	NotifyAuthor bool
}

func DefaultSettings() Settings {
	return Settings{
		AllowGuests:  true,
		Approval:     ApprovalManual,
		MaxDepth:     DefaultMaxDepth,
		NotifyAuthor: true,
	}
}

// Validate memeriksa nilai pengaturan.
func (s Settings) Validate() error {
	if s.Approval != ApprovalManual && s.Approval != ApprovalPrevious {
		return invalidf("mode persetujuan tidak dikenal")
	}
	if s.MaxDepth < 0 || s.MaxDepth > AbsoluteMaxDepth {
		return invalidf("kedalaman balasan harus 0 sampai %d", AbsoluteMaxDepth)
	}
	return nil
}

// SettingsStore menyimpan pengaturan. Nilai yang belum ada di database
// memakai DefaultSettings.
type SettingsStore interface {
	LoadSettings(ctx context.Context) (Settings, error)
	SaveSettings(ctx context.Context, s Settings) error
}

// SettingsProvider membaca pengaturan dengan cache singkat.
type SettingsProvider struct {
	store SettingsStore
	ttl   time.Duration
	now   func() time.Time

	mu  sync.Mutex
	cur Settings
	at  time.Time
	ok  bool
}

func NewSettingsProvider(store SettingsStore) *SettingsProvider {
	return &SettingsProvider{store: store, ttl: settingsTTL, now: time.Now, cur: DefaultSettings()}
}

// Get mengembalikan pengaturan terbaru. Bila database gagal, dipakai nilai
// terakhir yang diketahui (atau default); tidak pernah gagal.
func (p *SettingsProvider) Get(ctx context.Context) Settings {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ok && p.now().Sub(p.at) < p.ttl {
		return p.cur
	}
	s, err := p.store.LoadSettings(ctx)
	if err != nil {
		p.at = p.now() // jangan menghujani database saat gangguan
		return p.cur
	}
	p.cur, p.at, p.ok = s, p.now(), true
	return s
}

// Current mengembalikan nilai cache tanpa ke database.
func (p *SettingsProvider) Current() Settings {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cur
}

// Save memvalidasi lalu menyimpan, dan langsung memperbarui cache.
func (p *SettingsProvider) Save(ctx context.Context, s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if err := p.store.SaveSettings(ctx, s); err != nil {
		return err
	}
	p.mu.Lock()
	p.cur, p.at, p.ok = s, p.now(), true
	p.mu.Unlock()
	return nil
}
