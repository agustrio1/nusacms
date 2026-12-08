package media

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"time"

	"nusacms/internal/rbac"
)

// Service berisi logika pustaka media.
type Service struct {
	store   Store
	storage Storage
	log     *slog.Logger
	now     func() time.Time
}

func NewService(store Store, storage Storage, log *slog.Logger) *Service {
	return &Service{store: store, storage: storage, log: log, now: time.Now}
}

func (s *Service) decorate(m *Media) *Media {
	if m != nil {
		m.URL = s.storage.URL(m.StorageKey)
	}
	return m
}

func normFolderID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", nil
	}
	n, ok := normUUID(id)
	if !ok {
		return "", invalidf("folder tidak valid")
	}
	return n, nil
}

// --- media ---

// Upload memeriksa isi file, menyimpannya, lalu mencatat metadatanya.
// Nama file dari klien hanya dipakai sebagai judul awal.
func (s *Service) Upload(ctx context.Context, actor *rbac.Access, filename string, r io.Reader, folderID string) (*Media, error) {
	if err := actor.Require(ctx, permUpload); err != nil {
		return nil, err
	}
	folder, err := normFolderID(folderID)
	if err != nil {
		return nil, err
	}
	up, err := Inspect(r, filename, MaxUploadBytes)
	if err != nil {
		return nil, err
	}
	key, err := NewKey(s.now(), up.Ext)
	if err != nil {
		return nil, err
	}
	if _, err := s.storage.Save(ctx, key, bytes.NewReader(up.Data)); err != nil {
		return nil, err
	}

	name := DisplayName(filename)
	m, err := s.store.CreateMedia(ctx, Record{
		FolderID:         folder,
		UploadedBy:       actor.UserID(),
		StorageKey:       key,
		OriginalFilename: name + up.Ext,
		MIME:             up.MIME,
		Extension:        strings.TrimPrefix(up.Ext, "."),
		Size:             int64(len(up.Data)),
		SHA256:           up.SHA256,
		Width:            up.Width,
		Height:           up.Height,
		Title:            name,
	})
	if err != nil {
		// Jangan tinggalkan file yatim; context bisa sudah dibatalkan.
		if derr := s.storage.Delete(context.WithoutCancel(ctx), key); derr != nil {
			s.log.Error("media: gagal membersihkan file setelah galat database",
				"key", key, slog.Any("error", derr))
		}
		return nil, err
	}
	return s.decorate(m), nil
}

func (s *Service) Get(ctx context.Context, actor *rbac.Access, id string) (*Media, error) {
	if err := requireRead(ctx, actor); err != nil {
		return nil, err
	}
	m, err := s.store.GetMedia(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.decorate(m), nil
}

func (s *Service) List(ctx context.Context, actor *rbac.Access, p ListParams) (*Page, error) {
	if err := requireRead(ctx, actor); err != nil {
		return nil, err
	}
	q, err := cleanLine(p.Search, 100, "kata kunci")
	if err != nil {
		return nil, err
	}
	p.Search = q

	p.FolderID = strings.TrimSpace(p.FolderID)
	if p.FolderID != "" && p.FolderID != "none" {
		if p.FolderID, err = normFolderID(p.FolderID); err != nil {
			return nil, err
		}
	}
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 || p.PerPage > 100 {
		p.PerPage = 24
	}

	items, total, err := s.store.ListMedia(ctx, p)
	if err != nil {
		return nil, err
	}
	for i := range items {
		s.decorate(&items[i])
	}
	return &Page{Items: items, Total: total, Page: p.Page, PerPage: p.PerPage}, nil
}

func (s *Service) Update(ctx context.Context, actor *rbac.Access, id string, in MetaInput) (*Media, error) {
	cur, err := s.store.GetMedia(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireModify(ctx, actor, cur); err != nil {
		return nil, err
	}

	title, err := cleanLine(in.Title, 200, "judul")
	if err != nil {
		return nil, err
	}
	if title == "" {
		title = cur.Title
	}
	alt, err := cleanLine(in.Alt, 300, "teks alternatif")
	if err != nil {
		return nil, err
	}
	caption, err := cleanLine(in.Caption, 500, "keterangan")
	if err != nil {
		return nil, err
	}
	desc, err := cleanText(in.Description, 1000, "deskripsi")
	if err != nil {
		return nil, err
	}
	folder, err := normFolderID(in.FolderID)
	if err != nil {
		return nil, err
	}

	m, err := s.store.UpdateMedia(ctx, cur.ID, MetaInput{
		Title: title, Alt: alt, Caption: caption, Description: desc, FolderID: folder,
	})
	if err != nil {
		return nil, err
	}
	return s.decorate(m), nil
}

// Delete menyembunyikan media dari pustaka dan render (soft delete), lalu
// menghapus file fisiknya. Baris database dipertahankan sebagai jejak.
func (s *Service) Delete(ctx context.Context, actor *rbac.Access, id string) error {
	cur, err := s.store.GetMedia(ctx, id)
	if err != nil {
		return err
	}
	if err := requireModify(ctx, actor, cur); err != nil {
		return err
	}
	if err := s.store.SoftDeleteMedia(ctx, cur.ID); err != nil {
		return err
	}
	if err := s.storage.Delete(ctx, cur.StorageKey); err != nil {
		// Baris sudah tersembunyi; file yatim hanya memakai ruang disk.
		s.log.Error("media: gagal menghapus file", "key", cur.StorageKey, slog.Any("error", err))
	}
	return nil
}

// --- folder ---

func (s *Service) ListFolders(ctx context.Context, actor *rbac.Access) ([]Folder, error) {
	if err := requireRead(ctx, actor); err != nil {
		return nil, err
	}
	return s.store.ListFolders(ctx)
}

func (s *Service) CreateFolder(ctx context.Context, actor *rbac.Access, parentID, name string) (*Folder, error) {
	if err := actor.Require(ctx, permManage); err != nil {
		return nil, err
	}
	clean, err := normFolderName(name)
	if err != nil {
		return nil, err
	}
	parent, err := normFolderID(parentID)
	if err != nil {
		return nil, err
	}
	folders, err := s.store.ListFolders(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkFolderParent(parent, folders); err != nil {
		return nil, err
	}
	return s.store.CreateFolder(ctx, parent, clean, actor.UserID())
}

func (s *Service) RenameFolder(ctx context.Context, actor *rbac.Access, id, name string) (*Folder, error) {
	if err := actor.Require(ctx, permManage); err != nil {
		return nil, err
	}
	clean, err := normFolderName(name)
	if err != nil {
		return nil, err
	}
	return s.store.RenameFolder(ctx, id, clean)
}

// DeleteFolder menghapus folder. Media dan sub-folder di dalamnya pindah ke
// tingkat atas (ON DELETE SET NULL); tidak ada file yang terhapus.
func (s *Service) DeleteFolder(ctx context.Context, actor *rbac.Access, id string) error {
	if err := actor.Require(ctx, permManage); err != nil {
		return err
	}
	return s.store.DeleteFolder(ctx, id)
}

func normFolderName(name string) (string, error) {
	clean, err := cleanLine(name, 100, "nama folder")
	if err != nil {
		return "", err
	}
	if clean == "" {
		return "", invalidf("nama folder wajib diisi")
	}
	return clean, nil
}

// checkFolderParent memastikan induk ada dan folder baru tidak melewati
// MaxFolderDepth. Folder tidak bisa dipindah, jadi siklus tidak mungkin.
func checkFolderParent(parentID string, folders []Folder) error {
	if parentID == "" {
		return nil
	}
	byID := make(map[string]Folder, len(folders))
	for _, f := range folders {
		byID[f.ID] = f
	}
	if _, ok := byID[parentID]; !ok {
		return invalidf("folder induk tidak ditemukan")
	}
	depth := 1 // tingkat folder baru
	for cur := parentID; cur != ""; cur = byID[cur].ParentID {
		depth++
		if depth > MaxFolderDepth {
			return invalidf("folder maksimal %d tingkat", MaxFolderDepth)
		}
	}
	return nil
}
