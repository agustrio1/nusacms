package pages

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"nusacms/internal/blocks"
)

// MediaLoader memuat info media untuk render. Boleh nil. Dipenuhi *media.Loader.
type MediaLoader interface {
	LoadMedia(ctx context.Context, ids []string) (blocks.MapResolver, error)
}

type prepared struct {
	Blocks  json.RawMessage // array blok kanonik
	HTML    string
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
	arr, err := doc.ContentJSON()
	if err != nil {
		var ve *blocks.ValidationError
		if errors.As(err, &ve) {
			return nil, invalidf("konten: %s", ve.Msg)
		}
		return nil, err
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

// wrapBlocks membungkus array blok dari database menjadi dokumen editor.
func wrapBlocks(arr json.RawMessage) []byte {
	if len(strings.TrimSpace(string(arr))) == 0 {
		arr = json.RawMessage("[]")
	}
	return []byte(`{"version":1,"blocks":` + string(arr) + `}`)
}

func blocksEmpty(b json.RawMessage) bool {
	s := strings.TrimSpace(string(b))
	return s == "" || s == "[]"
}
