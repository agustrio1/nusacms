package posts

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
	"nusacms/internal/taxonomy"
)

// TagResolver dipenuhi *taxonomy.Service.
type TagResolver interface {
	ResolveTags(ctx context.Context, actor *rbac.Access, names []string) ([]taxonomy.Tag, error)
}

type Service struct {
	store Store
	reg   *blocks.Registry
	tags  TagResolver
	media MediaLoader // opsional (Phase 7)
	log   *slog.Logger
	now   func() time.Time
}

func NewService(store Store, reg *blocks.Registry, tags TagResolver, media MediaLoader, log *slog.Logger) *Service {
	return &Service{store: store, reg: reg, tags: tags, media: media, log: log, now: time.Now}
}

// --- baca ---

func (s *Service) load(ctx context.Context, id string) (*Post, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	terms, err := s.store.Terms(ctx, []string{p.ID})
	if err != nil {
		return nil, err
	}
	t := terms[p.ID]
	p.Categories, p.Tags = t.Categories, t.Tags
	return p, nil
}

func (s *Service) Get(ctx context.Context, actor *rbac.Access, id string) (*Post, error) {
	p, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireRead(ctx, actor, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) List(ctx context.Context, actor *rbac.Access, p ListParams) (*PostPage, error) {
	if !canSeeAll(ctx, actor) {
		if err := actor.RequireAny(ctx, rbac.PermPostsCreate, rbac.PermPostsEditOwn); err != nil {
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
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 || p.PerPage > 100 {
		p.PerPage = 20
	}

	items, total, err := s.store.List(ctx, p)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	terms, err := s.store.Terms(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range items {
		t := terms[items[i].ID]
		items[i].Categories, items[i].Tags = t.Categories, t.Tags
	}
	counts, err := s.store.StatusCounts(ctx, p.AuthorID)
	if err != nil {
		return nil, err
	}
	return &PostPage{Items: items, Total: total, Page: p.Page, PerPage: p.PerPage, Counts: counts}, nil
}

// --- tulis ---

type contentParts struct {
	Title    string
	Excerpt  string
	Blocks   json.RawMessage
	HTML     string
	Featured string
	SEO      SEO
	Meta     json.RawMessage
}

// buildContent memvalidasi bagian isi artikel (tanpa kategori dan tag).
func (s *Service) buildContent(ctx context.Context, actor *rbac.Access, in PostInput) (*contentParts, error) {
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
		// Blok HTML bebas hanya untuk pemegang izin terbit (catatan 6A).
		if err := actor.Require(ctx, permPublish); err != nil {
			return nil, err
		}
	}
	excerpt, err := makeExcerpt(in.Excerpt, pc.Text)
	if err != nil {
		return nil, err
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
	return &contentParts{Title: title, Excerpt: excerpt, Blocks: pc.Blocks, HTML: pc.HTML,
		Featured: featured, SEO: seo, Meta: meta}, nil
}

func (s *Service) buildRecord(ctx context.Context, actor *rbac.Access, in PostInput) (*Record, error) {
	parts, err := s.buildContent(ctx, actor, in)
	if err != nil {
		return nil, err
	}
	cats, primary, err := normalizeCategories(in.CategoryIDs, in.PrimaryCategoryID)
	if err != nil {
		return nil, err
	}
	resolved, err := s.tags.ResolveTags(ctx, actor, in.Tags)
	if err != nil {
		return nil, err
	}
	tagIDs := make([]string, 0, len(resolved))
	for _, t := range resolved {
		tagIDs = append(tagIDs, t.ID)
	}
	return &Record{
		Title: parts.Title, Excerpt: parts.Excerpt,
		Blocks: parts.Blocks, ContentHTML: parts.HTML,
		FeaturedMediaID: parts.Featured,
		IsFeatured:      in.IsFeatured, IsSticky: in.IsSticky, AllowComments: in.AllowComments,
		SEO:         parts.SEO,
		CategoryIDs: cats, PrimaryCategoryID: primary, TagIDs: tagIDs,
		Revision: RevisionRecord{AuthorID: actorID(actor), Title: parts.Title,
			Excerpt: parts.Excerpt, Blocks: parts.Blocks, Meta: parts.Meta},
	}, nil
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
		base = "artikel"
	}
	sl, err := slug.Unique(ctx, base, taken)
	return sl, true, err
}

// Create membuat draf baru. Menerbitkan dilakukan lewat Transition.
func (s *Service) Create(ctx context.Context, actor *rbac.Access, in PostInput) (*Post, error) {
	if err := actor.Require(ctx, rbac.PermPostsCreate); err != nil {
		return nil, err
	}
	if in.IsFeatured || in.IsSticky {
		if err := actor.Require(ctx, permPublish); err != nil {
			return nil, err
		}
	}
	rec, err := s.buildRecord(ctx, actor, in)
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
		return s.load(ctx, id)
	}
	return nil, ErrConflict
}

func (s *Service) Update(ctx context.Context, actor *rbac.Access, id string, in PostInput) (*Post, error) {
	cur, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.update(ctx, actor, cur, in)
}

func (s *Service) update(ctx context.Context, actor *rbac.Access, cur *Post, in PostInput) (*Post, error) {
	if cur.Status == StatusTrashed {
		return nil, invalidf("artikel ada di tempat sampah; pulihkan dulu")
	}
	if err := requireModify(ctx, actor, cur); err != nil {
		return nil, err
	}
	if in.BaseUpdatedAt != nil && !in.BaseUpdatedAt.Equal(cur.UpdatedAt) {
		return nil, ErrStale
	}
	if in.IsFeatured != cur.IsFeatured || in.IsSticky != cur.IsSticky {
		if err := actor.Require(ctx, permPublish); err != nil {
			return nil, err
		}
	}
	rec, err := s.buildRecord(ctx, actor, in)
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
	return s.load(ctx, cur.ID)
}

// --- status ---

// Transition mengubah status artikel. publishAt dipakai untuk target
// published (tanggal mundur) atau scheduled (wajib, masa depan). Target
// published dengan publishAt di masa depan otomatis menjadi scheduled.
func (s *Service) Transition(ctx context.Context, actor *rbac.Access, id string, target Status, publishAt *time.Time) (*Post, error) {
	if !target.Valid() {
		return nil, invalidf("status tidak dikenal")
	}
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == StatusTrashed {
		return nil, invalidf("pulihkan artikel dari tempat sampah dulu")
	}
	if !CanTransition(cur.Status, target) {
		return nil, invalidf("status tidak bisa diubah dari %s ke %s", cur.Status, target)
	}
	if transitionNeedsPublish(cur.Status, target) {
		if err := actor.Require(ctx, permPublish); err != nil {
			return nil, err
		}
	} else if err := requireModify(ctx, actor, cur); err != nil {
		return nil, err
	}

	now := s.now()
	newStatus, pub := target, cur.PublishedAt
	if target == StatusPublished || target == StatusScheduled {
		if b := strings.TrimSpace(string(cur.Blocks)); b == "" || b == "[]" {
			return nil, invalidf("artikel kosong tidak bisa diterbitkan")
		}
		if newStatus, pub, err = planPublish(target, cur.PublishedAt, publishAt, now); err != nil {
			return nil, err
		}
	}
	ch := StatusChange{Expect: cur.Status, New: newStatus, PublishedAt: pub}
	if target == StatusTrashed {
		t := now
		ch.BeforeTrash, ch.DeletedAt = cur.Status, &t
	}
	if err := s.store.SetStatus(ctx, cur.ID, ch); err != nil {
		return nil, err
	}
	return s.load(ctx, cur.ID)
}

// Restore memulihkan artikel dari sampah ke status sebelumnya. Artikel
// terjadwal yang waktunya sudah lewat kembali menjadi draf (tidak terbit
// otomatis tanpa sepengetahuan editor).
func (s *Service) Restore(ctx context.Context, actor *rbac.Access, id string) (*Post, error) {
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Status != StatusTrashed {
		return nil, invalidf("artikel tidak ada di tempat sampah")
	}
	before := logicalStatus(cur)
	if needsPublishPerm(before) {
		if err := actor.Require(ctx, permPublish); err != nil {
			return nil, err
		}
	} else if err := requireModify(ctx, actor, cur); err != nil {
		return nil, err
	}
	target := before
	if before == StatusScheduled && (cur.PublishedAt == nil || !cur.PublishedAt.After(s.now())) {
		target = StatusDraft
	}
	ch := StatusChange{Expect: StatusTrashed, New: target, PublishedAt: cur.PublishedAt}
	if err := s.store.SetStatus(ctx, cur.ID, ch); err != nil {
		return nil, err
	}
	return s.load(ctx, cur.ID)
}

// DeletePermanently menghapus artikel yang sudah ada di sampah.
func (s *Service) DeletePermanently(ctx context.Context, actor *rbac.Access, id string) error {
	if err := actor.Require(ctx, permDelete); err != nil {
		return err
	}
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if cur.Status != StatusTrashed {
		return invalidf("pindahkan artikel ke tempat sampah dulu")
	}
	return s.store.Delete(ctx, cur.ID)
}

// PublishDue menerbitkan artikel terjadwal yang waktunya tiba (dipanggil worker 6G).
func (s *Service) PublishDue(ctx context.Context) (int64, error) {
	n, err := s.store.PublishDue(ctx, s.now())
	if err == nil && n > 0 {
		s.log.Info("artikel terjadwal diterbitkan", "jumlah", n)
	}
	return n, err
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

func (s *Service) GetRevision(ctx context.Context, actor *rbac.Access, id string, number int) (*Revision, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireRead(ctx, actor, p); err != nil {
		return nil, err
	}
	return s.store.GetRevision(ctx, p.ID, number)
}

// Autosave menyimpan draf otomatis sebagai revisi tanpa mengubah artikel.
func (s *Service) Autosave(ctx context.Context, actor *rbac.Access, id string, in PostInput) error {
	cur, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if cur.Status == StatusTrashed {
		return invalidf("artikel ada di tempat sampah")
	}
	if err := requireModify(ctx, actor, cur); err != nil {
		return err
	}
	parts, err := s.buildContent(ctx, actor, in)
	if err != nil {
		return err
	}
	return s.store.SaveAutosave(ctx, cur.ID, RevisionRecord{
		AuthorID: actorID(actor), Title: parts.Title, Excerpt: parts.Excerpt,
		Blocks: parts.Blocks, Meta: parts.Meta,
	})
}

// RestoreRevision menyalin isi revisi ke artikel (lewat jalur simpan biasa,
// jadi divalidasi ulang dan tercatat sebagai revisi baru). Kategori, tag,
// slug, dan status tidak berubah.
func (s *Service) RestoreRevision(ctx context.Context, actor *rbac.Access, id string, number int) (*Post, error) {
	cur, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	rev, err := s.store.GetRevision(ctx, cur.ID, number)
	if err != nil {
		return nil, err
	}
	var meta revisionMeta
	_ = json.Unmarshal(rev.Meta, &meta)

	in := PostInput{
		Title: rev.Title, Slug: cur.Slug, Excerpt: rev.Excerpt,
		Content:         wrapBlocks(rev.Blocks),
		FeaturedMediaID: meta.FeaturedMediaID,
		IsFeatured:      cur.IsFeatured, IsSticky: cur.IsSticky, AllowComments: cur.AllowComments,
		SEO: meta.SEO,
	}
	for _, c := range cur.Categories {
		in.CategoryIDs = append(in.CategoryIDs, c.ID)
		if c.IsPrimary {
			in.PrimaryCategoryID = c.ID
		}
	}
	for _, t := range cur.Tags {
		in.Tags = append(in.Tags, t.Name)
	}
	return s.update(ctx, actor, cur, in)
}
