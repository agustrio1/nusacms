package posts

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"nusacms/internal/blocks"
)

// MediaLoader memuat info media untuk render (Phase 7). Boleh nil.
type MediaLoader interface {
	LoadMedia(ctx context.Context, ids []string) (blocks.MapResolver, error)
}

type prepared struct {
	Blocks  json.RawMessage // array blok kanonik
	HTML    string
	Text    string
	Count   int
	HasHTML bool // memuat blok "html" bebas (termasuk di dalam kolom)
}

// prepareContent menormalisasi dokumen dari klien dan me-render HTML-nya.
func prepareContent(ctx context.Context, log *slog.Logger, reg *blocks.Registry, media MediaLoader, raw []byte) (*prepared, error) {
	doc, err := reg.Normalize(raw)
	if err != nil {
		var ve *blocks.ValidationError
		if errors.As(err, &ve) {
			return nil, invalidf("konten: %s", ve.Msg)
		}
		return nil, err
	}
	arr, err := json.Marshal(doc.Blocks)
	if err != nil {
		return nil, err
	}
	if len(arr) > blocks.MaxDocBytes {
		return nil, invalidf("konten terlalu besar (maksimal %d KB)", blocks.MaxDocBytes/1024)
	}

	resolver := blocks.MapResolver{}
	if media != nil {
		if ids := reg.MediaIDs(doc); len(ids) > 0 {
			if resolver, err = media.LoadMedia(ctx, ids); err != nil {
				return nil, err
			}
		}
	}
	html, rerr := reg.Render(doc, resolver)
	if rerr != nil && log != nil {
		log.Warn("sebagian blok gagal dirender", "error", rerr)
	}
	return &prepared{
		Blocks:  arr,
		HTML:    string(html),
		Text:    reg.PlainText(doc),
		Count:   len(doc.Blocks),
		HasHTML: hasBlockType(doc.Blocks, "html"),
	}, nil
}

type columnsShape struct {
	Columns []struct {
		Blocks []blocks.Block `json:"blocks"`
	} `json:"columns"`
}

func hasBlockType(bs []blocks.Block, typ string) bool {
	for _, b := range bs {
		if b.Type == typ {
			return true
		}
		if b.Type == "columns" {
			var c columnsShape
			if json.Unmarshal(b.Data, &c) == nil {
				for _, col := range c.Columns {
					if hasBlockType(col.Blocks, typ) {
						return true
					}
				}
			}
		}
	}
	return false
}

// wrapBlocks membungkus array blok dari database menjadi dokumen 6A.
func wrapBlocks(arr json.RawMessage) []byte {
	if len(strings.TrimSpace(string(arr))) == 0 {
		arr = json.RawMessage("[]")
	}
	return []byte(`{"version":1,"blocks":` + string(arr) + `}`)
}

// makeExcerpt: ringkasan manual jika diisi, selain itu otomatis dari teks.
func makeExcerpt(manual, plain string) (string, error) {
	m, err := cleanLine(manual, 500, "ringkasan")
	if err != nil {
		return "", err
	}
	if m != "" {
		return m, nil
	}
	return blocks.Excerpt(plain, 200), nil
}

// normalizeCategories memvalidasi pilihan kategori: id unik dan valid,
// kategori utama termasuk pilihan (default: yang pertama).
func normalizeCategories(ids []string, primary string) ([]string, string, error) {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		id, ok := normUUID(raw)
		if !ok {
			return nil, "", invalidf("id kategori tidak valid")
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) > MaxCategories {
		return nil, "", invalidf("maksimal %d kategori per artikel", MaxCategories)
	}
	if len(out) == 0 {
		return out, "", nil
	}
	if strings.TrimSpace(primary) == "" {
		return out, out[0], nil
	}
	p, ok := normUUID(primary)
	if !ok {
		return nil, "", invalidf("kategori utama tidak valid")
	}
	if _, in := seen[p]; !in {
		return nil, "", invalidf("kategori utama harus termasuk kategori yang dipilih")
	}
	return out, p, nil
}
