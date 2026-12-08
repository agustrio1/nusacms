package pages

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"nusacms/internal/blocks"
	"nusacms/internal/rbac"
	"nusacms/internal/slug"
)

// Service berisi logika halaman.
type Service struct {
	store Store
	reg   *blocks.Registry
	media MediaLoader // opsional
	log   *slog.Logger
	now   func() time.Time
}

func NewService(store Store, reg *blocks.Registry, media MediaLoader, log *slog.Logger) *Service {
	return &Service{store: store, reg: reg, media: media, log: log, now: time.Now}
}

// transitions: aturan perpindahan status (sampah hanya keluar lewat Restore).
var transitions = map[Status][]Status{
	StatusDraft:     {StatusPublished, StatusTrashed},
	StatusPublished: {StatusDraft, StatusTrashed},
	StatusTrashed:   {},
}

// CanTransition: apakah status from boleh berpindah ke to.
func CanTransition(from, to Status) bool {
	for _, t := range transitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

func touchesPublished(from, to Status) bool {
	return from == StatusPublished || to == StatusPublished
}

// publishDate: tanggal terbit lama dipertahankan bila sudah lewat, selain itu sekarang.
func publishDate(cur *time.Time, now time.Time) time.Time {
	if cur != nil && !cur.After(now) {
		return *cur
	}
	return now.UTC()
}

// --- baca ---

func (s *Service) Get(ctx context.Context, actor *rbac.Access, id string) (*Page, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireRead(ctx, actor, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) List(ctx context.Context, actor *rbac.Access, p ListParams) (*Listing, error) {
	if !canSeeAll(ctx, actor) {
		if err := actor.Require(ctx, PermCreate); err != nil {
			return nil, err
		}
		p.AuthorID = actorID(actor) // penulis hanya melihat miliknya
	}
	if p.Status != "" && !p.Status.Valid() {
		return nil, invalidf("status tidak dikenal")
	}
	q, err := cleanLine(p.Search, 100, "kata kunci")
	if err != nil {
		return nil, err
	}
	p.Search = q

	items, err := s.store.List(ctx, p)
	if err != nil {
		return nil, err
	}
	truncated := len(items) > MaxListed
	if truncated {
		items = items[:MaxListed]
	}
	counts, err := s.store.StatusCounts(ctx, p.AuthorID)
	if err != nil {
		return nil, err
	}
	return &Listing{Items: items, Counts: counts, Truncated: truncated}, nil
}

// ParentOptions mengembalikan pilihan induk untuk editor, berurutan sebagai
// pohon. excludeID dan semua turunannya dibuang, begitu juga halaman di
// sampah. Pemilik izin terbatas hanya melihat halaman terbit dan miliknya.
func (s *Service) ParentOptions(ctx context.Context, actor *rbac.Access, excludeID string) ([]Row, error) {
	if err := actor.RequireAny(ctx, ReadPerms()...); err != nil {
		return nil, err
	}
	nodes, err := s.store.Tree(ctx)
	if err != nil {
		return nil, err
	}
	all := canSeeAll(ctx, actor)
	me := actorID(actor)
	banned := descendants(excludeID, nodes)

	keep := make([]Node, 0, len(nodes))
	for _, n := range nodes {
		if n.Status == StatusTrashed {
			continue
		}
		if _, no := banned[n.ID]; no {
			continue
		}
		if !all && n.Status != StatusPublished && n.AuthorID != me {
			continue
		}
		keep = append(keep, n)
	}
	var out []Row
	for _, r := range Flatten(keep) {
		if r.Depth+1 < MaxDepth { // anak baru harus masih muat
			out = append(out, r)
		}
	}
	return out, nil
}

func descendants(id string, nodes []Node) map[string]struct{} {
	out := make(map[string]struct{})
	if id == "" {
		return out
	}
	children := make(map[string][]string)
	for _, n := range nodes {
		if n.ParentID != "" {
			children[n.ParentID] = append(children[n.ParentID], n.ID)
		}
	}
	stack := []string{id}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, dup := out[cur]; dup {
			continue
		}
		out[cur] = struct{}{}
		stack = append(stack, children[cur]...)
	}
	return out
}

// --- tulis ---

type contentParts struct {
	Title    string
	Blocks   json.RawMessage
	HTML     string
	Featured string
	SEO      SEO
	Meta     json.RawMessage
}

// buildContent memvalidasi bagian isi halaman (tanpa induk, template, urutan).
func (s *Service) buildContent(ctx context.Context, actor *rbac.Access, in Input) (*contentParts, error) {
	title, err := cleanLine(in.Title, 200, "judul")
	if err != nil {
		return nil, err
	}
	if title == "" {
		return nil, invalidf("judul wajib diisi")
	}
	pc, err := prepareContent(ctx, s.log, s.reg, s.media, in.Content)
	if err != nil {
		return nil, err
	}
	if pc.HasHTML {
		// Blok HTML bebas hanya untuk pemegang pages.manage.
		if err := actor.Require(ctx, PermManage); err != nil {
			return nil, err
		}
	}
	featured := ""
	if strings.TrimSpace(in.FeaturedMediaID) != "" {
		id, ok := normUUID(in.FeaturedMediaID)
		if !ok {
			return nil, invalidf("gambar unggulan tidak valid")
		}
		featured = id
	}
	seo, err := normalizeSEO(in.SEO)
	if err != nil {
		return nil, err
	}
	meta, err := json.Marshal(revisionMeta{SEO: seo, FeaturedMediaID: featured})
	if err != nil {
		return nil, err
	}
	return &contentParts{Title: title, Blocks: pc.Blocks, HTML: pc.HTML,
		Featured: featured, SEO: seo, Meta: meta}, nil
}

func (s *Service) buildRecord(ctx context.Context, actor *rbac.Access, in Input, selfID string) (*Record, error) {
	parts, err := s.buildContent(ctx, actor, in)
	if err != nil {
		return nil, err
	}

	tmpl := strings.TrimSpace(in.Template)
	if tmpl == "" {
		tmpl = DefaultTemplate
	}
	if !ValidTemplate(tmpl) {
		return nil, invalidf("template halaman tidak dikenal")
	}
	if in.MenuOrder < -100000 || in.MenuOrder > 100000 {
		return nil, invalidf("urutan di luar batas")
	}

	parent := strings.TrimSpace(in.ParentID)
	if parent != "" {
		id, ok := normUUID(parent)
		if !ok {
			return nil, invalidf("halaman induk tidak valid")
		}
		parent = id
		nodes, err := s.store.Tree(ctx)
		if err != nil {
			return nil, err
		}
		if err := checkParent(parent, selfID, nodes); err != nil {
			return nil, err
		}
	}

	return &Record{
		ParentID: parent, Title: parts.Title, Template: tmpl, MenuOrder: in.MenuOrder,
		Blocks: parts.Blocks, ContentHTML: parts.HTML,
		FeaturedMediaID: parts.Featured, SEO: parts.SEO,
		Revision: RevisionRecord{AuthorID: actorID(actor), Title: parts.Title,
			Blocks: parts.Blocks, Meta: parts.Meta},
	}, nil
}

// checkParent memvalidasi induk: ada, bukan di sampah, tidak membentuk siklus,
// dan tidak melewati MaxDepth (termasuk subpohon yang ikut dipindah).
func checkParent(parentID, selfID string, nodes []Node) error {
	if parentID == "" {
		return nil
	}
	if parentID == selfID {
		return invalidf("halaman tidak bisa menjadi induk dirinya sendiri")
	}
	byID := make(map[string]Node, len(nodes))
	children := make(map[string][]string)
	for _, n := range nodes {
		byID[n.ID] = n
		if n.ParentID != "" {
			children[n.ParentID] = append(children[n.ParentID], n.ID)
		}
	}
	p, ok := byID[parentID]
	if !ok {
		return invalidf("halaman induk tidak ditemukan")
	}
	if p.Status == StatusTrashed {
		return invalidf("halaman induk ada di tempat sampah")
	}

	depth := 0 // jumlah tingkat dari akar sampai induk
	for cur := parentID; cur != ""; depth++ {
		if cur == selfID || depth > 50 {
			return invalidf("hierarki halaman membentuk siklus")
		}
		cur = byID[cur].ParentID
	}
	height := 1
	if selfID != "" {
		height = subtreeHeight(selfID, children, 0)
	}
	if depth+height > MaxDepth {
		return invalidf("hierarki halaman maksimal %d tingkat", MaxDepth)
	}
	return nil
}

func subtreeHeight(id string, children map[string][]string, guard int) int {
	if guard > 50 {
		return 50
	}
	h := 0
	for _, ch := range children[id] {
		if x := subtreeHeight(ch, children, guard+1); x > h {
			h = x
		}
	}
	return h + 1
}

// resolveSlug: slug eksplisit harus unik; kosong dibuat dari judul.
func (s *Service) resolveSlug(ctx context.Context, explicit, title, exceptID string) (string, bool, error) {
	taken := func(ctx context.Context, c string) (bool, error) {
		return s.store.SlugTaken(ctx, c, exceptID)
	}
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		sl := slug.Make(explicit)
		if sl == "" {
			return "", false, invalidf("slug tidak valid")
		}
		used, err := taken(ctx, sl)
		if err != nil {
			return "", false, err
		}
		if used {
			return "", false, ErrConflict
		}
		return sl, false, nil
	}
	base := slug.Make(title)
	if base == "" {
		base = "halaman"
	}
	sl, err := slug.Unique(ctx, base, taken)
	return sl, true, err
}

// Create membuat draf baru. Menerbitkan dilakukan lewat Transition.
func (s *Service) Create(ctx context.Context, actor *rbac.Access, in Input) (*Page, error) {
	if err := actor.RequireAny(ctx, PermCreate, PermManage); err != nil {
		return nil, err
	}
	rec, err := s.buildRecord(ctx, actor, in, "")
	if err != nil {
		return nil, err
	}
	rec.AuthorID = actorID(actor)

	for attempt := 0; attempt < 3; attempt++ {
		sl, auto, err := s.resolveSlug(ctx, in.Slug, rec.Title, "")
		if err != nil {
			return nil, err
		}
		rec.Slug = sl
		id, err := s.store.Create(ctx, *rec)
		if errors.Is(err, ErrConflict) && auto {
			continue // balapan dua request: cari slug lagi
		}
		if err != nil {
			return nil, err
		}
		return s.store.Get(ctx, id)
	}
	return nil, ErrConflict
}

func (s *Service) Update(ctx context.Context, actor *rbac.Access, id string, in Input) (*Page, error) {
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.update(ctx, actor, cur, in)
}

func (s *Service) update(ctx context.Context, actor *rbac.Access, cur *Page, in Input) (*Page, error) {
	if cur.Status == StatusTrashed {
		return nil, invalidf("halaman ada di tempat sampah; pulihkan dulu")
	}
	if err := requireModify(ctx, actor, cur); err != nil {
		return nil, err
	}
	if in.BaseUpdatedAt != nil && !in.BaseUpdatedAt.Equal(cur.UpdatedAt) {
		return nil, ErrStale
	}
	rec, err := s.buildRecord(ctx, actor, in, cur.ID)
	if err != nil {
		return nil, err
	}
	rec.Slug = cur.Slug
	if want := strings.TrimSpace(in.Slug); want != "" {
		sl := slug.Make(want)
		if sl == "" {
			return nil, invalidf("slug tidak valid")
		}
		if sl != cur.Slug {
			used, err := s.store.SlugTaken(ctx, sl, cur.ID)
			if err != nil {
				return nil, err
			}
			if used {
				return nil, ErrConflict
			}
			rec.Slug = sl
		}
	}
	if err := s.store.Update(ctx, cur.ID, *rec); err != nil {
		return nil, err
	}
	return s.store.Get(ctx, cur.ID)
}

// --- status ---

// Transition mengubah status halaman (draft, published, trashed).
func (s *Service) Transition(ctx context.Context, actor *rbac.Access, id string, target Status) (*Page, error) {
	if !target.Valid() {
		return nil, invalidf("status tidak dikenal")
	}
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == StatusTrashed {
		return nil, invalidf("pulihkan halaman dari tempat sampah dulu")
	}
	if !CanTransition(cur.Status, target) {
		return nil, invalidf("status tidak bisa diubah dari %s ke %s", cur.Status, target)
	}
	if touchesPublished(cur.Status, target) {
		if err := actor.Require(ctx, PermManage); err != nil {
			return nil, err
		}
	} else if err := requireModify(ctx, actor, cur); err != nil {
		return nil, err
	}

	now := s.now()
	pub := cur.PublishedAt
	if target == StatusPublished {
		if blocksEmpty(cur.Blocks) {
			return nil, invalidf("halaman kosong tidak bisa diterbitkan")
		}
		t := publishDate(cur.PublishedAt, now)
		pub = &t
	}
	ch := StatusChange{Expect: cur.Status, New: target, PublishedAt: pub}
	if target == StatusTrashed {
		t := now
		ch.BeforeTrash, ch.DeletedAt = cur.Status, &t
	}
	if err := s.store.SetStatus(ctx, cur.ID, ch); err != nil {
		return nil, err
	}
	return s.store.Get(ctx, cur.ID)
}

// Restore memulihkan halaman dari sampah ke status sebelumnya.
func (s *Service) Restore(ctx context.Context, actor *rbac.Access, id string) (*Page, error) {
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Status != StatusTrashed {
		return nil, invalidf("halaman tidak ada di tempat sampah")
	}
	before := logicalStatus(cur)
	if before == StatusPublished {
		if err := actor.Require(ctx, PermManage); err != nil {
			return nil, err
		}
	} else if err := requireModify(ctx, actor, cur); err != nil {
		return nil, err
	}
	ch := StatusChange{Expect: StatusTrashed, New: before, PublishedAt: cur.PublishedAt}
	if err := s.store.SetStatus(ctx, cur.ID, ch); err != nil {
		return nil, err
	}
	return s.store.Get(ctx, cur.ID)
}

// DeletePermanently menghapus halaman yang sudah ada di sampah. Anak-anaknya
// pindah ke tingkat atas (ON DELETE SET NULL).
func (s *Service) DeletePermanently(ctx context.Context, actor *rbac.Access, id string) error {
	if err := actor.Require(ctx, PermManage); err != nil {
		return err
	}
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if cur.Status != StatusTrashed {
		return invalidf("pindahkan halaman ke tempat sampah dulu")
	}
	return s.store.Delete(ctx, cur.ID)
}

// --- revisi ---

func (s *Service) ListRevisions(ctx context.Context, actor *rbac.Access, id string) ([]Revision, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireRead(ctx, actor, p); err != nil {
		return nil, err
	}
	return s.store.ListRevisions(ctx, p.ID, 100)
}

// Autosave menyimpan draf otomatis sebagai revisi tanpa mengubah halaman.
func (s *Service) Autosave(ctx context.Context, actor *rbac.Access, id string, in Input) error {
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if cur.Status == StatusTrashed {
		return invalidf("halaman ada di tempat sampah")
	}
	if err := requireModify(ctx, actor, cur); err != nil {
		return err
	}
	parts, err := s.buildContent(ctx, actor, in)
	if err != nil {
		return err
	}
	return s.store.SaveAutosave(ctx, cur.ID, RevisionRecord{
		AuthorID: actorID(actor), Title: parts.Title, Blocks: parts.Blocks, Meta: parts.Meta,
	})
}

// RestoreRevision menyalin isi revisi ke halaman lewat jalur simpan biasa
// (divalidasi ulang dan tercatat sebagai revisi baru). Induk, urutan,
// template, slug, dan status tidak berubah.
func (s *Service) RestoreRevision(ctx context.Context, actor *rbac.Access, id string, number int) (*Page, error) {
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	rev, err := s.store.GetRevision(ctx, cur.ID, number)
	if err != nil {
		return nil, err
	}
	var meta revisionMeta
	_ = json.Unmarshal(rev.Meta, &meta)

	in := Input{
		Title: rev.Title, Slug: cur.Slug, ParentID: cur.ParentID,
		Template: cur.Template, MenuOrder: cur.MenuOrder,
		Content:         wrapBlocks(rev.Blocks),
		FeaturedMediaID: meta.FeaturedMediaID,
		SEO:             meta.SEO,
	}
	return s.update(ctx, actor, cur, in)
}
