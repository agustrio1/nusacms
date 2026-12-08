package media

import (
	"context"
	"testing"
)

type fakeLoaderStore struct {
	Store // method lain tidak dipakai; memanggilnya akan panic
	items []Media
}

func (f fakeLoaderStore) MediaByIDs(context.Context, []string) ([]Media, error) {
	return f.items, nil
}

func TestLoaderLoadMedia(t *testing.T) {
	storage, err := NewLocalStorage(t.TempDir(), "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	id := "01234567-89ab-cdef-0123-456789abcdef"
	key := "2026/12/0123456789abcdef0123456789abcdef.png"
	l := NewLoader(fakeLoaderStore{items: []Media{{ID: id, StorageKey: key, Width: 40, Height: 30}}}, storage)

	res, err := l.LoadMedia(context.Background(), []string{id, "tidak-ada"})
	if err != nil {
		t.Fatal(err)
	}
	info, ok := res.ResolveMedia(id)
	if !ok || info.URL != "/uploads/"+key || info.Width != 40 || info.Height != 30 {
		t.Fatalf("hasil tak sesuai: %+v ok=%v", info, ok)
	}
	if _, ok := res.ResolveMedia("tidak-ada"); ok {
		t.Fatal("ID yang tidak dikembalikan store tidak boleh ada di hasil")
	}
}
