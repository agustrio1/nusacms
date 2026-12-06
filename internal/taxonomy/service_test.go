package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"nusacms/internal/rbac"
)

type fakeStore struct {
	cats       []Category
	tags       []Tag
	seq        int
	created    int
	lastSearch string
}

func (f *fakeStore) id() string {
	f.seq++
	return fmt.Sprintf("id-%d", f.seq)
}

func (f *fakeStore) ListCategories(context.Context) ([]Category, error) {
	return append([]Category(nil), f.cats...), nil
}

func (f *fakeStore) GetCategory(_ context.Context, id string) (*Category, error) {
	for _, c := range f.cats {
		if c.ID == id {
			cc := c
			return &cc, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) CategorySlugTaken(_ context.Context, slug, except string) (bool, error) {
	for _, c := range f.cats {
		if c.Slug == slug && c.ID != except {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) CreateCategory(_ context.Context, in CategoryInput) (*Category, error) {
	c := Category{ID: f.id(), ParentID: in.ParentID, Name: in.Name, Slug: in.Slug, Description: in.Description, SEO: in.SEO, SortOrder: in.SortOrder}
	f.cats = append(f.cats, c)
	return &c, nil
}

func (f *fakeStore) UpdateCategory(_ context.Context, id string, in CategoryInput) (*Category, error) {
	for i := range f.cats {
		if f.cats[i].ID == id {
			f.cats[i].ParentID, f.cats[i].Name, f.cats[i].Slug = in.ParentID, in.Name, in.Slug
			c := f.cats[i]
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) DeleteCategory(_ context.Context, id string) error {
	for i := range f.cats {
		if f.cats[i].ID == id {
			f.cats = append(f.cats[:i], f.cats[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (f *fakeStore) ListTags(_ context.Context, search string, limit, offset int) ([]Tag, error) {
	f.lastSearch = search
	return f.tags, nil
}

func (f *fakeStore) CountTags(_ context.Context, _ string) (int64, error) {
	return int64(len(f.tags)), nil
}

func (f *fakeStore) GetTag(_ context.Context, id string) (*Tag, error) {
	for _, t := range f.tags {
		if t.ID == id {
			tt := t
			return &tt, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) TagsByNames(_ context.Context, lower []string) ([]Tag, error) {
	var out []Tag
	for _, t := range f.tags {
		for _, l := range lower {
			if strings.ToLower(t.Name) == l {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

func (f *fakeStore) TagSlugTaken(_ context.Context, slug, except string) (bool, error) {
	for _, t := range f.tags {
		if t.Slug == slug && t.ID != except {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) CreateTag(_ context.Context, in TagInput) (*Tag, error) {
	for _, t := range f.tags {
		if strings.EqualFold(t.Name, in.Name) || t.Slug == in.Slug {
			return nil, ErrConflict
		}
	}
	t := Tag{ID: f.id(), Name: in.Name, Slug: in.Slug}
	f.tags = append(f.tags, t)
	f.created++
	return &t, nil
}

func (f *fakeStore) UpdateTag(_ context.Context, id string, in TagInput) (*Tag, error) {
	for i := range f.tags {
		if f.tags[i].ID == id {
			f.tags[i].Name, f.tags[i].Slug = in.Name, in.Slug
			t := f.tags[i]
			return &t, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) DeleteTag(_ context.Context, id string) error {
	for i := range f.tags {
		if f.tags[i].ID == id {
			f.tags = append(f.tags[:i], f.tags[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func newSvc() (*Service, *fakeStore) {
	f := &fakeStore{}
	return NewService(f, slog.New(slog.NewTextHandler(io.Discard, nil))), f
}

var (
	manager = rbac.NewStaticAccess("u1", false, rbac.PermCategoriesManage, rbac.PermTagsManage)
	viewer  = rbac.NewStaticAccess("u2", false, rbac.PermPostsView)
	author  = rbac.NewStaticAccess("u3", false, rbac.PermPostsCreate)
)

func TestCategorySlugs(t *testing.T) {
	svc, _ := newSvc()
	ctx := context.Background()

	a, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: "Berita"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: "Berita"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Slug != "berita" || b.Slug != "berita-2" {
		t.Fatalf("slug otomatis salah: %q, %q", a.Slug, b.Slug)
	}
	if _, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: "Lain", Slug: "berita"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("slug eksplisit yang dobel harus ErrConflict, dapat %v", err)
	}
}

func TestCategoryPermissions(t *testing.T) {
	svc, _ := newSvc()
	ctx := context.Background()

	if _, err := svc.CreateCategory(ctx, viewer, CategoryInput{Name: "X"}); !errors.Is(err, rbac.ErrForbidden) {
		t.Fatalf("tanpa categories.manage harus ErrForbidden, dapat %v", err)
	}
	if _, err := svc.ListCategories(ctx, viewer); err != nil {
		t.Fatalf("pemegang posts.view boleh membaca: %v", err)
	}
	var nobody *rbac.Access
	if _, err := svc.ListCategories(ctx, nobody); !errors.Is(err, rbac.ErrForbidden) {
		t.Fatalf("anonim harus ErrForbidden, dapat %v", err)
	}
}

func TestCategoryHierarchy(t *testing.T) {
	svc, _ := newSvc()
	ctx := context.Background()

	root, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: "A"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: "B", ParentID: root.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateCategory(ctx, manager, root.ID, CategoryInput{Name: "A", ParentID: child.ID}); !errors.Is(err, ErrCycle) {
		t.Fatalf("siklus harus ErrCycle, dapat %v", err)
	}
	if _, err := svc.UpdateCategory(ctx, manager, root.ID, CategoryInput{Name: "A", ParentID: root.ID}); !errors.Is(err, ErrCycle) {
		t.Fatalf("induk = diri sendiri harus ErrCycle, dapat %v", err)
	}

	parent := child.ID // kedalaman 2
	for d := 3; d <= MaxCategoryDepth; d++ {
		c, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: fmt.Sprintf("L%d", d), ParentID: parent})
		if err != nil {
			t.Fatalf("kedalaman %d harus boleh: %v", d, err)
		}
		parent = c.ID
	}
	if _, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: "Terlalu dalam", ParentID: parent}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("melewati kedalaman maksimum harus ErrInvalidInput, dapat %v", err)
	}
	if _, err := svc.CreateCategory(ctx, manager, CategoryInput{Name: "Yatim", ParentID: "tidak-ada"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("induk tak ada harus ErrInvalidInput, dapat %v", err)
	}
}

func TestFlatten(t *testing.T) {
	cats := []Category{
		{ID: "1", Name: "A"},
		{ID: "2", Name: "B", ParentID: "1"},
		{ID: "3", Name: "C"},
		{ID: "4", Name: "D", ParentID: "2"},
	}
	rows := Flatten(cats)
	want := []string{"A:0", "B:1", "D:2", "C:0"}
	for i, r := range rows {
		if got := fmt.Sprintf("%s:%d", r.Name, r.Depth); got != want[i] {
			t.Fatalf("urutan Flatten salah di %d: %s, harusnya %s", i, got, want[i])
		}
	}
}

func TestResolveTags(t *testing.T) {
	svc, f := newSvc()
	ctx := context.Background()
	f.tags = []Tag{{ID: "t-go", Name: "Go", Slug: "go"}}

	tags, err := svc.ResolveTags(ctx, author, []string{"go", "Golang", " golang ", "Rust", ""})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tg := range tags {
		names = append(names, tg.Name)
	}
	if got := strings.Join(names, ","); got != "Go,Golang,Rust" {
		t.Fatalf("hasil ResolveTags salah: %s", got)
	}
	if f.created != 2 {
		t.Fatalf("harus membuat 2 tag baru, dapat %d", f.created)
	}

	many := make([]string, MaxTagsPerResolve+1)
	for i := range many {
		many[i] = fmt.Sprintf("tag%d", i)
	}
	if _, err := svc.ResolveTags(ctx, author, many); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("terlalu banyak tag harus ErrInvalidInput, dapat %v", err)
	}
	if _, err := svc.ResolveTags(ctx, viewer, []string{"x"}); !errors.Is(err, rbac.ErrForbidden) {
		t.Fatalf("tanpa izin menulis harus ErrForbidden, dapat %v", err)
	}
}

func TestListTagsEscapesSearch(t *testing.T) {
	svc, f := newSvc()
	if _, err := svc.ListTags(context.Background(), manager, "50%_x", 1, 20); err != nil {
		t.Fatal(err)
	}
	if f.lastSearch != `50\%\_x` {
		t.Fatalf("pencarian harus di-escape, dapat %q", f.lastSearch)
	}
}
