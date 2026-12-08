package comments

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeSpam struct {
	count    int64
	dup      bool
	approved bool
}

func (f fakeSpam) CountRecentByIP(context.Context, string, time.Time) (int64, error) {
	return f.count, nil
}

func (f fakeSpam) HasDuplicate(context.Context, string, string, string, time.Time) (bool, error) {
	return f.dup, nil
}

func (f fakeSpam) HasApproved(context.Context, string) (bool, error) { return f.approved, nil }

const testPost = "01234567-89ab-cdef-0123-456789abcdef"

var base = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

// newTestGuard mengembalikan Guard dengan jam yang bisa digeser.
func newTestGuard(store SpamStore) (*Guard, *time.Time) {
	cur := base
	g := NewGuard("rahasia-rahasia-rahasia-rahasia-32", store)
	g.now = func() time.Time { return cur }
	return g, &cur
}

func input(tok string) GuardInput {
	return GuardInput{
		PostID: testPost, Token: tok, Email: "budi@contoh.id",
		Content: "tulisan bagus", IP: "203.0.113.9",
	}
}

func TestTokenLifecycle(t *testing.T) {
	g, cur := newTestGuard(fakeSpam{})
	tok := g.Token(testPost)
	if tok == "" {
		t.Fatal("token kosong")
	}

	*cur = base.Add(time.Second)
	if err := g.verifyToken(testPost, tok); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("terlalu cepat harus ditolak: %v", err)
	}
	*cur = base.Add(10 * time.Second)
	if err := g.verifyToken(testPost, tok); err != nil {
		t.Fatalf("token sah harus lolos: %v", err)
	}
	*cur = base.Add(7 * time.Hour)
	if err := g.verifyToken(testPost, tok); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("kedaluwarsa harus ditolak: %v", err)
	}
}

func TestTokenTamper(t *testing.T) {
	g, cur := newTestGuard(fakeSpam{})
	tok := g.Token(testPost)
	*cur = base.Add(10 * time.Second)

	other := "11111111-89ab-cdef-0123-456789abcdef"
	if err := g.verifyToken(other, tok); err == nil {
		t.Error("token untuk artikel lain harus ditolak")
	}
	ts, mac, _ := strings.Cut(tok, ".")
	flipped := "0"
	if mac[0] == '0' {
		flipped = "1"
	}
	for _, bad := range []string{"", "abc", ts + ".zz", ts + "." + flipped + mac[1:], "x." + mac, tok + "0"} {
		if err := g.verifyToken(testPost, bad); err == nil {
			t.Errorf("token %q harus ditolak", bad)
		}
	}
	if g.Token("bukan-uuid") != "" {
		t.Error("postID tidak valid harus menghasilkan token kosong")
	}

	g2 := NewGuard("kunci-lain-kunci-lain-kunci-lain-32", fakeSpam{})
	g2.now = g.now
	if err := g2.verifyToken(testPost, tok); err == nil {
		t.Error("token dari kunci lain harus ditolak")
	}
}

func TestCheckVerdicts(t *testing.T) {
	ctx := context.Background()

	g, cur := newTestGuard(fakeSpam{})
	tok := g.Token(testPost)
	*cur = base.Add(10 * time.Second)

	v, err := g.Check(ctx, input(tok))
	if err != nil || v.Drop || v.Status != StatusPending {
		t.Fatalf("default harus pending: %+v %v", v, err)
	}

	in := input(tok)
	in.Honeypot = "http://bot.example"
	if v, err := g.Check(ctx, in); err != nil || !v.Drop {
		t.Fatalf("honeypot harus dibuang: %+v %v", v, err)
	}

	in = input(tok)
	in.Content = "a http://x.id b https://y.id c www.z.id d http://w.id"
	if v, _ := g.Check(ctx, in); v.Status != StatusSpam {
		t.Fatalf("banyak tautan harus spam: %+v", v)
	}

	in = input(tok)
	in.Trusted = true
	if v, _ := g.Check(ctx, in); v.Status != StatusApproved {
		t.Fatalf("moderator harus approved: %+v", v)
	}

	if _, err := g.Check(ctx, input("")); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("tanpa token harus ditolak: %v", err)
	}

	g.AllowGuests = false
	if _, err := g.Check(ctx, input(tok)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("tamu harus ditolak bila wajib login: %v", err)
	}
	in = input(tok)
	in.LoggedIn = true
	if _, err := g.Check(ctx, in); err != nil {
		t.Fatalf("pengguna login harus lolos: %v", err)
	}
}

func TestCheckFloodAndDuplicate(t *testing.T) {
	ctx := context.Background()

	g, cur := newTestGuard(fakeSpam{count: 10})
	tok := g.Token(testPost)
	*cur = base.Add(10 * time.Second)
	if _, err := g.Check(ctx, input(tok)); !errors.Is(err, ErrFlood) {
		t.Fatalf("banjir harus ErrFlood: %v", err)
	}
	// Moderator tidak kena batas IP.
	in := input(tok)
	in.Trusted = true
	if _, err := g.Check(ctx, in); err != nil {
		t.Fatalf("moderator tidak boleh kena banjir: %v", err)
	}

	g2, cur2 := newTestGuard(fakeSpam{dup: true})
	tok2 := g2.Token(testPost)
	*cur2 = base.Add(10 * time.Second)
	if _, err := g2.Check(ctx, input(tok2)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("duplikat harus ditolak: %v", err)
	}
}

type memSettings struct{ s Settings }

func (m *memSettings) LoadSettings(context.Context) (Settings, error) { return m.s, nil }
func (m *memSettings) SaveSettings(_ context.Context, s Settings) error {
	m.s = s
	return nil
}

func TestCheckApprovalPrevious(t *testing.T) {
	ctx := context.Background()
	mem := &memSettings{s: Settings{AllowGuests: true, Approval: ApprovalPrevious, MaxDepth: 3}}

	g, cur := newTestGuard(fakeSpam{approved: true})
	g.SetSettings(NewSettingsProvider(mem))
	tok := g.Token(testPost)
	*cur = base.Add(10 * time.Second)

	if v, _ := g.Check(ctx, input(tok)); v.Status != StatusApproved {
		t.Fatalf("email yang pernah disetujui harus approved: %+v", v)
	}
	// Banyak tautan tetap spam walau emailnya dikenal.
	in := input(tok)
	in.Content = "http://a.id http://b.id http://c.id http://d.id"
	if v, _ := g.Check(ctx, in); v.Status != StatusSpam {
		t.Fatalf("tautan berlebih harus spam: %+v", v)
	}

	g2, cur2 := newTestGuard(fakeSpam{approved: false})
	g2.SetSettings(NewSettingsProvider(mem))
	tok2 := g2.Token(testPost)
	*cur2 = base.Add(10 * time.Second)
	if v, _ := g2.Check(ctx, input(tok2)); v.Status != StatusPending {
		t.Fatalf("email baru harus pending: %+v", v)
	}
}

func TestCheckGuestsFromSettings(t *testing.T) {
	ctx := context.Background()
	mem := &memSettings{s: Settings{AllowGuests: false, Approval: ApprovalManual, MaxDepth: 3}}
	g, cur := newTestGuard(fakeSpam{})
	g.SetSettings(NewSettingsProvider(mem))
	tok := g.Token(testPost)
	*cur = base.Add(10 * time.Second)
	if _, err := g.Check(ctx, input(tok)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("pengaturan melarang tamu: %v", err)
	}
}

func TestCountLinks(t *testing.T) {
	cases := map[string]int{
		"tanpa tautan":                       0,
		"lihat https://a.id dan HTTP://b.id": 2,
		"www.contoh.id":                      1,
		"":                                   0,
	}
	for in, want := range cases {
		if got := countLinks(in); got != want {
			t.Errorf("countLinks(%q) = %d, ingin %d", in, got, want)
		}
	}
}
