package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"nusacms/internal/rbac"
	"nusacms/internal/slug"
)

// Izin membaca: siapa pun yang bisa bekerja dengan artikel perlu melihat taksonomi.
var readPerms = []string{
	rbac.PermPostsView, rbac.PermPostsCreate, rbac.PermPostsEdit, rbac.PermPostsEditOwn,
}

// Service berisi logika kategori dan tag.
type Service struct {
	store Store
	log   *slog.Logger
}

func NewService(store Store, log *slog.Logger) *Service {
	return &Service{store: store, log: log}
}

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, a...))
}

// --- kategori ---

func (s *Service) ListCategories(ctx context.Context, actor *rbac.Access) ([]Category, error) {
	if err := actor.RequireAny(ctx, append([]string{rbac.PermCategoriesManage}, readPerms...)...); err != nil {
		return nil, err
	}
	return s.store.ListCategories(ctx)
}

func (s *Service) GetCategory(ctx context.Context, actor *rbac.Access, id string) (*Category, error) {
	if err := actor.RequireAny(ctx, append([]string{rbac.PermCategoriesManage}, readPerms...)...); err != nil {
		return nil, err
	}
	return s.store.GetCategory(ctx, id)
}

func (s *Service) CreateCategory(ctx context.Context, actor *rbac.Access, in CategoryInput) (*Category, error) {
	if err := actor.Require(ctx, rbac.PermCategoriesManage); err != nil {
		return nil, err
	}
	rec, err := normalizeCategory(in)
	if err != nil {
		return nil, err
	}
	cats, err := s.store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkParent(rec.ParentID, "", cats); err != nil {
		return nil, err
	}
	rec.Slug, err = resolveSlug(ctx, in.Slug, rec.Name, "kategori", func(ctx context.Context, sl string) (bool, error) {
		return s.store.CategorySlugTaken(ctx, sl, "")
	})
	if err != nil {
		return nil, err
	}
	return s.store.CreateCategory(ctx, rec)
}

func (s *Service) UpdateCategory(ctx context.Context, actor *rbac.Access, id string, in CategoryInput) (*Category, error) {
	if err := actor.Require(ctx, rbac.PermCategoriesManage); err != nil {
		return nil, err
	}
	cur, err := s.store.GetCategory(ctx, id)
	if err != nil {
		return nil, err
	}
	rec, err := normalizeCategory(in)
	if err != nil {
		return nil, err
	}
	cats, err := s.store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkParent(rec.ParentID, id, cats); err != nil {
		return nil, err
	}
	rec.Slug, err = keepOrCheckSlug(ctx, in.Slug, cur.Slug, func(ctx context.Context, sl string) (bool, error) {
		return s.store.CategorySlugTaken(ctx, sl, id)
	})
	if err != nil {
		return nil, err
	}
	return s.store.UpdateCategory(ctx, id, rec)
}

func (s *Service) DeleteCategory(ctx context.Context, actor *rbac.Access, id string) error {
	if err := actor.Require(ctx, rbac.PermCategoriesManage); err != nil {
		return err
	}
	if _, err := s.store.GetCategory(ctx, id); err != nil {
		return err
	}
	return s.store.DeleteCategory(ctx, id)
}

func normalizeCategory(in CategoryInput) (CategoryInput, error) {
	name, err := cleanLine(in.Name, 100, "nama kategori")
	if err != nil {
		return in, err
	}
	if name == "" {
		return in, invalidf("nama kategori wajib diisi")
	}
	desc, err := cleanText(in.Description, 1000, "deskripsi")
	if err != nil {
		return in, err
	}
	seo, err := normalizeSEO(in.SEO)
	if err != nil {
		return in, err
	}
	if in.SortOrder < -100000 || in.SortOrder > 100000 {
		return in, invalidf("urutan di luar batas")
	}
	return CategoryInput{
		Name: name, ParentID: strings.TrimSpace(in.ParentID),
		Description: desc, SEO: seo, SortOrder: in.SortOrder,
	}, nil
}

// checkParent memvalidasi induk: ada, tidak membentuk siklus, dan tidak
// melewati kedalaman maksimum (termasuk subpohon yang ikut dipindah).
func checkParent(parentID, selfID string, cats []Category) error {
	if parentID == "" {
		return nil
	}
	if parentID == selfID {
		return ErrCycle
	}
	byID := make(map[string]Category, len(cats))
	children := make(map[string][]string)
	for _, c := range cats {
		byID[c.ID] = c
		if c.ParentID != "" {
			children[c.ParentID] = append(children[c.ParentID], c.ID)
		}
	}
	if _, ok := byID[parentID]; !ok {
		return invalidf("kategori induk tidak ditemukan")
	}

	// Naik dari induk: hitung kedalaman dan deteksi siklus.
	depth := 0
	for cur := parentID; cur != ""; depth++ {
		if cur == selfID {
			return ErrCycle
		}
		if depth > 50 {
			return ErrCycle
		}
		cur = byID[cur].ParentID
	}
	// depth = jumlah tingkat dari akar sampai induk (akar = 1).
	height := 1
	if selfID != "" {
		height = subtreeHeight(selfID, children, 0)
	}
	if depth+height > MaxCategoryDepth {
		return invalidf("hierarki kategori maksimal %d tingkat", MaxCategoryDepth)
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

// --- tag ---

func (s *Service) ListTags(ctx context.Context, actor *rbac.Access, search string, page, perPage int) (*TagPage, error) {
	if err := actor.RequireAny(ctx, append([]string{rbac.PermTagsManage}, readPerms...)...); err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	q := escapeLike(truncate(strings.TrimSpace(search), 60))

	items, err := s.store.ListTags(ctx, q, perPage, (page-1)*perPage)
	if err != nil {
		return nil, err
	}
	total, err := s.store.CountTags(ctx, q)
	if err != nil {
		return nil, err
	}
	return &TagPage{Items: items, Total: total, Page: page, PerPage: perPage}, nil
}

func (s *Service) GetTag(ctx context.Context, actor *rbac.Access, id string) (*Tag, error) {
	if err := actor.RequireAny(ctx, append([]string{rbac.PermTagsManage}, readPerms...)...); err != nil {
		return nil, err
	}
	return s.store.GetTag(ctx, id)
}

func (s *Service) CreateTag(ctx context.Context, actor *rbac.Access, in TagInput) (*Tag, error) {
	if err := actor.Require(ctx, rbac.PermTagsManage); err != nil {
		return nil, err
	}
	rec, err := normalizeTag(in)
	if err != nil {
		return nil, err
	}
	rec.Slug, err = resolveSlug(ctx, in.Slug, rec.Name, "tag", func(ctx context.Context, sl string) (bool, error) {
		return s.store.TagSlugTaken(ctx, sl, "")
	})
	if err != nil {
		return nil, err
	}
	return s.store.CreateTag(ctx, rec)
}

func (s *Service) UpdateTag(ctx context.Context, actor *rbac.Access, id string, in TagInput) (*Tag, error) {
	if err := actor.Require(ctx, rbac.PermTagsManage); err != nil {
		return nil, err
	}
	cur, err := s.store.GetTag(ctx, id)
	if err != nil {
		return nil, err
	}
	rec, err := normalizeTag(in)
	if err != nil {
		return nil, err
	}
	rec.Slug, err = keepOrCheckSlug(ctx, in.Slug, cur.Slug, func(ctx context.Context, sl string) (bool, error) {
		return s.store.TagSlugTaken(ctx, sl, id)
	})
	if err != nil {
		return nil, err
	}
	return s.store.UpdateTag(ctx, id, rec)
}

func (s *Service) DeleteTag(ctx context.Context, actor *rbac.Access, id string) error {
	if err := actor.Require(ctx, rbac.PermTagsManage); err != nil {
		return err
	}
	if _, err := s.store.GetTag(ctx, id); err != nil {
		return err
	}
	return s.store.DeleteTag(ctx, id)
}

// ResolveTags dipakai editor artikel: mencari tag yang ada (tanpa membedakan
// huruf besar kecil) dan membuat yang belum ada. Urutan input dipertahankan.
// Boleh dipakai siapa pun yang dapat menulis artikel.
func (s *Service) ResolveTags(ctx context.Context, actor *rbac.Access, names []string) ([]Tag, error) {
	if err := actor.RequireAny(ctx, rbac.PermTagsManage, rbac.PermPostsCreate, rbac.PermPostsEdit, rbac.PermPostsEditOwn); err != nil {
		return nil, err
	}

	var clean, lower []string
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		c, err := cleanLine(n, 60, "nama tag")
		if err != nil {
			return nil, err
		}
		if c == "" {
			continue
		}
		l := strings.ToLower(c)
		if _, dup := seen[l]; dup {
			continue
		}
		seen[l] = struct{}{}
		clean = append(clean, c)
		lower = append(lower, l)
	}
	if len(clean) > MaxTagsPerResolve {
		return nil, invalidf("maksimal %d tag per artikel", MaxTagsPerResolve)
	}
	if len(clean) == 0 {
		return nil, nil
	}

	existing, err := s.store.TagsByNames(ctx, lower)
	if err != nil {
		return nil, err
	}
	byLower := make(map[string]Tag, len(existing))
	for _, t := range existing {
		byLower[strings.ToLower(t.Name)] = t
	}

	out := make([]Tag, 0, len(clean))
	for i, name := range clean {
		if t, ok := byLower[lower[i]]; ok {
			out = append(out, t)
			continue
		}
		base := slug.Make(name)
		if base == "" {
			base = "tag"
		}
		sl, err := slug.Unique(ctx, base, func(ctx context.Context, c string) (bool, error) {
			return s.store.TagSlugTaken(ctx, c, "")
		})
		if err != nil {
			return nil, err
		}
		t, err := s.store.CreateTag(ctx, TagInput{Name: name, Slug: sl})
		if errors.Is(err, ErrConflict) {
			// Request lain membuat tag yang sama bersamaan: pakai yang sudah ada.
			again, gerr := s.store.TagsByNames(ctx, []string{lower[i]})
			if gerr != nil {
				return nil, gerr
			}
			if len(again) == 0 {
				return nil, ErrConflict
			}
			out = append(out, again[0])
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, nil
}

func normalizeTag(in TagInput) (TagInput, error) {
	name, err := cleanLine(in.Name, 60, "nama tag")
	if err != nil {
		return in, err
	}
	if name == "" {
		return in, invalidf("nama tag wajib diisi")
	}
	desc, err := cleanText(in.Description, 1000, "deskripsi")
	if err != nil {
		return in, err
	}
	seo, err := normalizeSEO(in.SEO)
	if err != nil {
		return in, err
	}
	return TagInput{Name: name, Description: desc, SEO: seo}, nil
}

// --- pembantu bersama ---

// resolveSlug: slug eksplisit harus unik; kalau kosong dibuat dari nama.
func resolveSlug(ctx context.Context, explicit, name, fallback string, taken func(context.Context, string) (bool, error)) (string, error) {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		sl := slug.Make(explicit)
		if sl == "" {
			return "", invalidf("slug tidak valid")
		}
		used, err := taken(ctx, sl)
		if err != nil {
			return "", err
		}
		if used {
			return "", ErrConflict
		}
		return sl, nil
	}
	base := slug.Make(name)
	if base == "" {
		base = fallback
	}
	return slug.Unique(ctx, base, taken)
}

// keepOrCheckSlug (update): kosong = pertahankan; berbeda = harus unik.
func keepOrCheckSlug(ctx context.Context, explicit, current string, taken func(context.Context, string) (bool, error)) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit == "" {
		return current, nil
	}
	sl := slug.Make(explicit)
	if sl == "" {
		return "", invalidf("slug tidak valid")
	}
	if sl == current {
		return current, nil
	}
	used, err := taken(ctx, sl)
	if err != nil {
		return "", err
	}
	if used {
		return "", ErrConflict
	}
	return sl, nil
}

func cleanLine(s string, max int, field string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", invalidf("%s mengandung karakter tidak valid", field)
		}
	}
	if utf8.RuneCountInString(s) > max {
		return "", invalidf("%s maksimal %d karakter", field, max)
	}
	return s, nil
}

// cleanText: teks beberapa baris; hanya baris baru yang boleh dari karakter kontrol.
func cleanText(s string, max int, field string) (string, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
	for _, r := range s {
		if r != '\n' && unicode.IsControl(r) {
			return "", invalidf("%s mengandung karakter tidak valid", field)
		}
	}
	if utf8.RuneCountInString(s) > max {
		return "", invalidf("%s maksimal %d karakter", field, max)
	}
	return s, nil
}

func normalizeSEO(in SEO) (SEO, error) {
	title, err := cleanLine(in.Title, 200, "judul SEO")
	if err != nil {
		return in, err
	}
	desc, err := cleanLine(in.Description, 320, "deskripsi SEO")
	if err != nil {
		return in, err
	}
	canon := strings.TrimSpace(in.CanonicalURL)
	if canon != "" {
		u, err := url.Parse(canon)
		if err != nil || len(canon) > 2000 || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return in, invalidf("URL kanonis harus berupa alamat http atau https yang valid")
		}
	}
	return SEO{Title: title, Description: desc, CanonicalURL: canon}, nil
}

// escapeLike meng-escape karakter khusus pola LIKE agar pencarian bersifat literal.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
