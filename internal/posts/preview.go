package posts

import (
	"context"
	"html/template"
	"time"

	"nusacms/internal/rbac"
)

// Preview adalah hasil render untuk halaman pratinjau. HTML berasal dari
// render server atas blok yang sudah dinormalisasi, jadi aman dipercaya.
type Preview struct {
	Post       *Post // nil untuk artikel baru yang belum disimpan
	Title      string
	Excerpt    string
	HTML       template.HTML
	Revision   int // 0 = versi tersimpan atau isi editor
	Autosave   bool
	RevisionAt time.Time
}

// Preview menampilkan versi tersimpan (revision <= 0) atau revisi tertentu.
func (s *Service) Preview(ctx context.Context, actor *rbac.Access, id string, revision int) (*Preview, error) {
	p, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireRead(ctx, actor, p); err != nil {
		return nil, err
	}
	if revision <= 0 {
		return &Preview{
			Post: p, Title: p.Title, Excerpt: p.Excerpt,
			HTML: template.HTML(p.ContentHTML),
		}, nil
	}

	rev, err := s.store.GetRevision(ctx, p.ID, revision)
	if err != nil {
		return nil, err
	}
	pc, err := prepareContent(ctx, s.log, s.reg, s.media, wrapBlocks(rev.Blocks))
	if err != nil {
		return nil, err
	}
	return &Preview{
		Post: p, Title: rev.Title, Excerpt: rev.Excerpt,
		HTML:     template.HTML(pc.HTML),
		Revision: rev.Number, Autosave: rev.IsAutosave, RevisionAt: rev.CreatedAt,
	}, nil
}

// PreviewDraft merender isi editor yang belum disimpan. id kosong = artikel
// baru (butuh izin membuat); selain itu butuh izin baca artikel tersebut.
// Tidak ada yang ditulis ke database.
func (s *Service) PreviewDraft(ctx context.Context, actor *rbac.Access, id string, in PostInput) (*Preview, error) {
	var cur *Post
	if id != "" {
		p, err := s.load(ctx, id)
		if err != nil {
			return nil, err
		}
		if err := requireRead(ctx, actor, p); err != nil {
			return nil, err
		}
		cur = p
	} else if err := actor.Require(ctx, rbac.PermPostsCreate); err != nil {
		return nil, err
	}

	parts, err := s.buildContent(ctx, actor, in)
	if err != nil {
		return nil, err
	}
	return &Preview{
		Post: cur, Title: parts.Title, Excerpt: parts.Excerpt,
		HTML: template.HTML(parts.HTML),
	}, nil
}
