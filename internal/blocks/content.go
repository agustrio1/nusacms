package blocks

import (
	"bytes"
	"encoding/json"
)

// ContentJSON menghasilkan array blok untuk kolom posts.content / pages.content
// (constraint database: jsonb_typeof = 'array').
func (d *Document) ContentJSON() ([]byte, error) {
	blocks := d.Blocks
	if blocks == nil {
		blocks = []Block{}
	}
	b, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	if len(b) > MaxDocBytes {
		return nil, invalidf("konten terlalu besar (maksimal %d KB)", MaxDocBytes/1024)
	}
	return b, nil
}

// ParseContent membaca konten dari klien atau database tanpa membersihkannya.
// Menerima array blok (format database) atau objek {"version":1,"blocks":[...]}
// (format editor).
func ParseContent(raw []byte) (*Document, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return &Document{Version: CurrentVersion}, nil
	}
	if len(trimmed) > MaxDocBytes {
		return nil, invalidf("konten terlalu besar (maksimal %d KB)", MaxDocBytes/1024)
	}
	if trimmed[0] == '{' {
		return Parse(trimmed)
	}
	var blocks []Block
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&blocks); err != nil {
		return nil, invalidf("format konten tidak valid")
	}
	return &Document{Version: CurrentVersion, Blocks: blocks}, nil
}

// NormalizeContent memvalidasi dan membersihkan konten dari klien.
// Gunakan ini (bukan Normalize) untuk artikel dan halaman.
func (r *Registry) NormalizeContent(raw []byte) (*Document, error) {
	doc, err := ParseContent(raw)
	if err != nil {
		return nil, err
	}
	env := &Env{Reg: r, seen: make(map[string]struct{})}
	blocks, err := r.normalizeBlocks(env, doc.Blocks, "blocks")
	if err != nil {
		return nil, err
	}
	return &Document{Version: CurrentVersion, Blocks: blocks}, nil
}
