package comments

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"nusacms/internal/rbac"
)

// Notifier mengirim notifikasi ke satu pengguna. Dipenuhi *notifications.Service.
type Notifier interface {
	Create(ctx context.Context, userID, title, body, url string) error
}

// AuthorLookup mencari penulis artikel. Dipenuhi *PGStore.
type AuthorLookup interface {
	PostAuthor(ctx context.Context, postID string) (string, error)
}

// Service berisi logika komentar.
type Service struct {
	store    Store
	log      *slog.Logger
	maxDepth int
	prov     *SettingsProvider // opsional; nil = pakai maxDepth tetap
	notifier Notifier          // opsional
	authors  AuthorLookup      // opsional
	now      func() time.Time
}

// NewService membuat Service. maxDepth adalah tingkat balasan terdalam yang
// diizinkan (0 = tanpa balasan); di luar 0..AbsoluteMaxDepth dipaksa ke
// DefaultMaxDepth. Bila SetSettings dipanggil, pengaturan Diskusi yang dipakai.
func NewService(store Store, log *slog.Logger, maxDepth int) *Service {
	if maxDepth < 0 || maxDepth > AbsoluteMaxDepth {
		maxDepth = DefaultMaxDepth
	}
	return &Service{store: store, log: log, maxDepth: maxDepth, now: time.Now}
}

// SetSettings menyambungkan pengaturan Diskusi. Panggil sebelum Service dipakai.
func (s *Service) SetSettings(p *SettingsProvider) { s.prov = p }

// SetNotifier mengaktifkan notifikasi ke penulis artikel.
func (s *Service) SetNotifier(n Notifier, a AuthorLookup) { s.notifier, s.authors = n, a }

func (s *Service) settings(ctx context.Context) Settings {
	if s.prov != nil {
		return s.prov.Get(ctx)
	}
	d := DefaultSettings()
	d.MaxDepth = s.maxDepth
	return d
}

// MaxDepth mengembalikan tingkat balasan terdalam yang diizinkan saat ini.
func (s *Service) MaxDepth() int {
	if s.prov != nil {
		return s.prov.Current().MaxDepth
	}
	return s.maxDepth
}

// canMove: aturan perpindahan status. Sampah hanya keluar lewat Restore.
func canMove(from, to Status) bool {
	if !from.Valid() || !to.Valid() || from == StatusTrashed || from == to {
		return false
	}
	return true
}

// --- kirim ---

// Submit memvalidasi dan menyimpan komentar baru. Tidak memeriksa izin:
// pemanggil publik bertanggung jawab atas perlindungan spam dan kebijakan
// status awal (lihat Guard).
func (s *Service) Submit(ctx context.Context, in SubmitInput) (*Comment, error) {
	postID, ok := normUUID(in.PostID)
	if !ok {
		return nil, ErrNotFound
	}
	status := in.Status
	if status == "" {
		status = StatusPending
	}
	switch status {
	case StatusPending, StatusApproved, StatusSpam:
	default:
		return nil, invalidf("status awal tidak valid")
	}

	name, err := cleanLine(in.Name, MaxNameLen, "nama")
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, invalidf("nama wajib diisi")
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return nil, err
	}
	site, err := cleanURL(in.URL)
	if err != nil {
		return nil, err
	}
	content, err := cleanContent(in.Content)
	if err != nil {
		return nil, err
	}

	userID := ""
	if strings.TrimSpace(in.UserID) != "" {
		if userID, ok = normUUID(in.UserID); !ok {
			return nil, invalidf("pengguna tidak valid")
		}
	}

	open, err := s.store.PostAcceptsComments(ctx, postID)
	if err != nil {
		return nil, err
	}
	if !open {
		return nil, ErrClosed
	}

	parentID := ""
	if strings.TrimSpace(in.ParentID) != "" {
		if parentID, ok = normUUID(in.ParentID); !ok {
			return nil, invalidf("komentar yang dibalas tidak valid")
		}
		parent, err := s.store.Get(ctx, parentID)
		if err != nil {
			if err == ErrNotFound {
				return nil, invalidf("komentar yang dibalas tidak ditemukan")
			}
			return nil, err
		}
		if parent.PostID != postID {
			return nil, invalidf("komentar yang dibalas ada di artikel lain")
		}
		if parent.Status != StatusApproved {
			return nil, invalidf("hanya komentar yang sudah disetujui yang bisa dibalas")
		}
		if limit := s.settings(ctx).MaxDepth; parent.Depth+1 > limit {
			return nil, invalidf("balasan bersarang maksimal %d tingkat", limit)
		}
	}

	id, err := s.store.Create(ctx, Record{
		PostID: postID, ParentID: parentID, UserID: userID,
		Name: name, Email: email, URL: site,
		IP: cleanIP(in.IP), UserAgent: cleanUserAgent(in.UserAgent),
		Content: content, Status: status,
	})
	if err != nil {
		return nil, err
	}
	c, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	s.notify(ctx, c)
	return c, nil
}

func excerpt(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// notify memberi tahu penulis artikel. Kegagalan hanya dicatat di log.
func (s *Service) notify(ctx context.Context, c *Comment) {
	if s.notifier == nil || s.authors == nil || c.Status == StatusSpam {
		return
	}
	if !s.settings(ctx).NotifyAuthor {
		return
	}
	authorID, err := s.authors.PostAuthor(ctx, c.PostID)
	if err != nil || authorID == "" {
		s.log.WarnContext(ctx, "comments: penulis artikel tidak ditemukan untuk notifikasi", "error", err)
		return
	}
	if authorID == c.UserID {
		return // penulis menanggapi artikelnya sendiri
	}
	body := c.AuthorName + ": " + excerpt(c.Content, 120)
	if c.Status == StatusPending {
		body += " (menunggu moderasi)"
	}
	title := "Komentar baru di " + excerpt(c.PostTitle, 80)
	if err := s.notifier.Create(ctx, authorID, title, body, "/admin/posts/"+c.PostID+"/edit"); err != nil {
		s.log.WarnContext(ctx, "comments: gagal membuat notifikasi", "error", err)
	}
}

// --- baca (admin) ---

func (s *Service) Get(ctx context.Context, actor *rbac.Access, id string) (*Comment, error) {
	if err := requireModerate(ctx, actor); err != nil {
		return nil, err
	}
	return s.store.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, actor *rbac.Access, p ListParams) (*Page, error) {
	if err := requireModerate(ctx, actor); err != nil {
		return nil, err
	}
	if p.Status != "" && !p.Status.Valid() {
		return nil, invalidf("status tidak dikenal")
	}
	q, err := cleanLine(p.Search, 100, "kata kunci")
	if err != nil {
		return nil, err
	}
	p.Search = q
	if p.PostID != "" {
		id, ok := normUUID(p.PostID)
		if !ok {
			return nil, invalidf("artikel tidak valid")
		}
		p.PostID = id
	}
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 || p.PerPage > MaxListPerPage {
		p.PerPage = 20
	}

	items, total, err := s.store.List(ctx, p)
	if err != nil {
		return nil, err
	}
	counts, err := s.store.StatusCounts(ctx)
	if err != nil {
		return nil, err
	}
	return &Page{Items: items, Total: total, Page: p.Page, PerPage: p.PerPage, Counts: counts}, nil
}

// History mengembalikan riwayat moderasi satu komentar (terbaru dulu).
func (s *Service) History(ctx context.Context, actor *rbac.Access, id string) ([]LogEntry, error) {
	if err := requireModerate(ctx, actor); err != nil {
		return nil, err
	}
	c, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.store.Log(ctx, c.ID)
}

// Approved mengembalikan komentar yang disetujui untuk ditampilkan publik
// (dipakai tema). Sengaja tanpa pemeriksaan izin. Balasan yang induknya
// tidak ikut disetujui harus disembunyikan oleh pemanggil.
func (s *Service) Approved(ctx context.Context, postID string) ([]Comment, error) {
	id, ok := normUUID(postID)
	if !ok {
		return nil, nil
	}
	return s.store.ListApproved(ctx, id)
}

// --- moderasi ---

// Moderate memindahkan komentar ke pending, approved, spam, atau trashed.
func (s *Service) Moderate(ctx context.Context, actor *rbac.Access, id string, target Status, reason string) (*Comment, error) {
	if err := requireModerate(ctx, actor); err != nil {
		return nil, err
	}
	if !target.Valid() {
		return nil, invalidf("status tidak dikenal")
	}
	why, err := cleanLine(reason, MaxReasonLen, "alasan")
	if err != nil {
		return nil, err
	}
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == StatusTrashed {
		return nil, invalidf("pulihkan komentar dari tempat sampah dulu")
	}
	if !canMove(cur.Status, target) {
		return nil, invalidf("status tidak bisa diubah dari %s ke %s", cur.Status, target)
	}

	ch := StatusChange{Expect: cur.Status, New: target, ModeratorID: actor.UserID(), Reason: why}
	if target == StatusTrashed {
		t := s.now()
		ch.BeforeTrash, ch.DeletedAt = cur.Status, &t
	}
	if err := s.store.SetStatus(ctx, cur.ID, ch); err != nil {
		return nil, err
	}
	return s.store.Get(ctx, cur.ID)
}

// Restore memulihkan komentar dari sampah ke status sebelumnya (atau pending).
func (s *Service) Restore(ctx context.Context, actor *rbac.Access, id string) (*Comment, error) {
	if err := requireModerate(ctx, actor); err != nil {
		return nil, err
	}
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Status != StatusTrashed {
		return nil, invalidf("komentar tidak ada di tempat sampah")
	}
	target := cur.StatusBeforeTrash
	if target != StatusApproved && target != StatusSpam {
		target = StatusPending
	}
	ch := StatusChange{
		Expect: StatusTrashed, New: target,
		ModeratorID: actor.UserID(), Reason: "dipulihkan dari sampah",
	}
	if err := s.store.SetStatus(ctx, cur.ID, ch); err != nil {
		return nil, err
	}
	return s.store.Get(ctx, cur.ID)
}

// DeletePermanently menghapus komentar yang sudah ada di sampah. Balasan dan
// riwayat moderasinya ikut terhapus (ON DELETE CASCADE).
func (s *Service) DeletePermanently(ctx context.Context, actor *rbac.Access, id string) error {
	if err := requireModerate(ctx, actor); err != nil {
		return err
	}
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if cur.Status != StatusTrashed {
		return invalidf("pindahkan komentar ke tempat sampah dulu")
	}
	return s.store.Delete(ctx, cur.ID)
}

// Reply membuat balasan dari moderator. Balasan langsung disetujui, atas
// nama pengguna login, dan hanya untuk komentar yang sudah disetujui.
func (s *Service) Reply(ctx context.Context, actor *rbac.Access, parentID, name, email, content string) (*Comment, error) {
	if err := requireModerate(ctx, actor); err != nil {
		return nil, err
	}
	parent, err := s.store.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	return s.Submit(ctx, SubmitInput{
		PostID:   parent.PostID,
		ParentID: parent.ID,
		UserID:   actor.UserID(),
		Name:     name,
		Email:    email,
		Content:  content,
		Status:   StatusApproved,
	})
}
