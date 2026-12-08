package media

import (
	"context"

	"nusacms/internal/blocks"
)

// Loader menyelesaikan media_id menjadi URL saat render konten. Dipakai
// posts.Service lewat antarmuka posts.MediaLoader.
type Loader struct {
	store   Store
	storage Storage
}

func NewLoader(store Store, storage Storage) *Loader {
	return &Loader{store: store, storage: storage}
}

// LoadMedia memuat semua media sekaligus (satu query). ID yang tidak ada
// atau sudah dihapus tidak masuk hasil, sehingga blok gambarnya dilewati.
func (l *Loader) LoadMedia(ctx context.Context, ids []string) (blocks.MapResolver, error) {
	items, err := l.store.MediaByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(blocks.MapResolver, len(items))
	for _, m := range items {
		out[m.ID] = blocks.MediaInfo{
			URL:    l.storage.URL(m.StorageKey),
			Width:  m.Width,
			Height: m.Height,
		}
	}
	return out, nil
}
