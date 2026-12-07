# NusaCMS: Ringkasan Phase 7 (Media)

Dec 7, 2026

## Ringkasan

Phase 7 membangun pustaka media NusaCMS: penyimpanan file dengan validasi isi, metadata dan folder, halaman pustaka dengan unggah, penyajian `/uploads/*`, serta integrasi ke artikel (render gambar, pemilih gambar, gambar unggulan).

| Bagian | Isi | Status |
| --- | --- | --- |
| 7A | `Storage` (Save, Open, Delete, URL), penyimpanan lokal, validasi isi file, kunci acak | Menunggu verifikasi |
| 7B | Store pgx, service, izin, folder (maksimal 3 tingkat) | Menunggu verifikasi |
| 7C | Halaman pustaka, unggah, ubah metadata, hapus, folder, `/uploads/*`, konfigurasi env | Menunggu verifikasi |
| 7D | `media.Loader` untuk render, pemilih gambar di editor, gambar unggulan | Menunggu verifikasi |
| Opsional | Konversi otomatis ke WebP lewat `cwebp` | Dibatalkan (default mati, tidak dipakai) |

## Struktur file

```text
internal/
├── media/
│   ├── media.go            konstanta, galat, IsClientError, interface Storage
│   ├── model.go            Media, Folder, Store, ListParams
│   ├── key.go              NewKey, ValidKey
│   ├── validate.go         Inspect, DisplayName
│   ├── storage_local.go    LocalStorage + Handler
│   ├── access.go           izin media.view, media.upload, media.manage
│   ├── service.go          Upload, Get, List, Update, Delete, folder
│   ├── pgstore.go          query pgx
│   ├── loader.go           Loader (MediaLoader untuk posts)
│   ├── util.go             UUID, cleanLine, cleanText, escapeLike
│   ├── convert.go          Cwebp (tidak dipakai, boleh dihapus)
│   └── *_test.go
├── config/config.go        MediaConfig (MEDIA_DIR, MEDIA_BASE_URL, MEDIA_WEBP*)
└── app/app.go              wiring, rute, bodyLimit
web/
├── web.go                  halaman admin/media dan admin/media-edit
├── handlers/
│   ├── media.go            daftar, picker JSON, unggah, ubah, hapus, folder
│   └── nav.go              menu Pustaka Media Ready
├── templates/admin/{media,media_edit,post_edit}.html
└── static/
    ├── css/media-picker.css
    └── js/{media,media-picker}.js
```

## 7A: Penyimpanan dan validasi

- **Kunci dibuat server:** `2026/12/<32 hex acak>.<ext>`. Nama file klien tidak pernah menjadi path, jadi path traversal dan ekstensi eksekusi tertutup. `LocalStorage` menolak kunci yang tidak cocok bentuk itu.
- **Hanya JPEG, PNG, GIF, WebP.** SVG ditolak karena bisa memuat skrip.
- **`Inspect` memeriksa isi file:** ekstensi dari nama, tipe hasil deteksi isi (`http.DetectContentType`), dan hasil decoder gambar harus sepakat.
- **Batas:** 10 MiB per file, sisi maksimal 12000 px, total 50 juta piksel (mencegah decompression bomb).
- **Penulisan atomik:** ke file sementara lalu rename, izin 0640.
- **Penyajian:** hanya GET dan HEAD untuk kunci valid, dengan `X-Content-Type-Options: nosniff`, CSP `default-src 'none'; sandbox`, dan cache setahun (`immutable`).
- **Dependensi baru:** `golang.org/x/image` (decoder WebP). Versinya perlu diverifikasi lewat `go get` dan `go mod tidy`.

## 7B: Store, service, folder

**Izin:**

| Aksi | Izin |
| --- | --- |
| Lihat pustaka | `media.view`, `media.upload`, `media.manage`, atau izin artikel (`posts.create`, `posts.edit`, `posts.edit_own`) |
| Unggah | `media.upload` |
| Ubah atau hapus milik sendiri | `media.upload` |
| Ubah atau hapus milik siapa pun | `media.manage` |
| Kelola folder | `media.manage` |

Aturan penting:

- **Unggah:** validasi isi, simpan file, lalu catat di database. Bila database gagal, file langsung dihapus lagi, jadi tidak ada file yatim.
- **Hapus media:** soft delete (`deleted_at`) lalu file fisik dihapus. Baris tetap ada sebagai jejak.
- **Folder:** maksimal 3 tingkat. Hanya bisa dibuat dan diganti nama (tidak dipindah induknya), sehingga siklus mustahil. Menghapus folder memindahkan isi dan sub-folder ke tingkat atas.
- **Judul awal** diambil dari nama file (dibersihkan dari karakter kontrol dan bidi). Metadata lain dibatasi: alt 300, keterangan 500, deskripsi 1000 karakter.
- Unggahan dengan isi sama (checksum sama) diterima sebagai file baru. Deteksi duplikat belum ada.
- Store memakai pgx langsung (bukan sqlc), jadi tidak perlu `sqlc generate`.

## 7C: Halaman dan rute

| Metode | URL | Izin | Fungsi |
| --- | --- | --- | --- |
| GET | `/admin/media` | baca | Pustaka (grid, cari, filter folder), fragmen HTMX `media-grid` |
| GET | `/admin/media/picker` | baca | JSON untuk pemilih gambar (7D) |
| POST | `/admin/media/upload` | `media.upload` | Unggah (multipart, maksimal 10 file per request) |
| POST | `/admin/media/folders` | `media.manage` | Buat folder |
| POST | `/admin/media/folders/{id}/delete` | `media.manage` | Hapus folder |
| GET | `/admin/media/{id}/edit` | baca | Halaman ubah metadata |
| POST | `/admin/media/{id}` | baca + izin per file | Simpan metadata |
| POST | `/admin/media/{id}/delete` | baca + izin per file | Hapus media |
| GET | `/uploads/*` | publik | Penyajian file (di luar CSRF dan sesi) |

- **JS mengunggah satu file per request** agar pesan galat per file dan batas body terjaga. Server tetap menerima banyak file untuk penggunaan tanpa JS.
- **Batas body terpisah:** `bodyLimit` memberi `/admin/media/upload` 11 MiB, rute lain tetap 1 MiB. Batas baca dan tulis server diperpanjang 2 menit khusus handler upload (HP yang lambat).
- **Konfigurasi env:**

| Variabel | Default | Fungsi |
| --- | --- | --- |
| `MEDIA_DIR` | `data/uploads` | Folder penyimpanan |
| `MEDIA_BASE_URL` | `/uploads` | Awalan URL publik (tidak boleh `/admin`, `/static`, `/api`, dll.) |
| `MEDIA_WEBP`, `MEDIA_WEBP_QUALITY` | `false`, `82` | Dari percobaan WebP; tidak dipakai |

## 7D: Integrasi ke artikel

- **`media.Loader`** menyelesaikan `media_id` menjadi URL dan ukuran gambar lewat satu query (`MediaByIDs`), lalu dipasang ke `posts.NewService`. Blok gambar kini tampil di render dan pratinjau. Media yang tidak ada atau sudah dihapus dilewati.
- **Pemilih gambar** (`media-picker.js`): dialog dengan pencarian dan "Muat lebih banyak", muncul di blok gambar, baris galeri, dan kolom gambar unggulan. Tidak mengubah `block-editor.js`: tombol disisipkan lewat `MutationObserver`, nilai diisi lewat event `input`. Teks alternatif terisi otomatis dari pustaka bila masih kosong.

## Keamanan

Diterapkan:

- Isi file diperiksa, bukan hanya ekstensi. Nama dan path dari klien tidak pernah dipakai.
- File upload disajikan dengan `nosniff` dan CSP `sandbox`, dari kunci acak yang tidak bisa ditebak.
- Semua parameter SQL terikat, pencarian di-escape (`escapeLike`).
- Izin diperiksa di service untuk setiap aksi, dan semua POST dilindungi CSRF.
- Metadata dibersihkan dari karakter kontrol dan bidi.

Belum ada, dan dijadwalkan:

| Kontrol | Phase |
| --- | --- |
| Audit log untuk unggah dan hapus media | 12 |
| Pengaturan media (batas ukuran dari UI) | 12 |
| Penyimpanan object storage (S3 dan sejenisnya) | belum dijadwalkan |

## Verifikasi manual

Isi centang setelah dicoba:

- [ ] `go get golang.org/x/image`, `go mod tidy`, `gofmt -l .`, `go build ./...`, `go vet ./...`
- [ ] `go test ./internal/media/...` lulus
- [ ] `SELECT name FROM permissions WHERE name LIKE 'media.%';` berisi `media.view`, `media.upload`, `media.manage` (yang tidak ada hanya bisa dipakai Super Admin)
- [ ] Unggah PNG: tampil di pustaka, judul dan metadata bisa diubah
- [ ] Ditolak dengan pesan jelas: `.svg`, `.txt` yang diganti nama jadi `.png`, PNG yang diganti nama jadi `.jpg`, dan file di atas 10 MB
- [ ] Unggah WebP asli dan GIF berhasil
- [ ] `/uploads/<key>` bisa dibuka tanpa login dengan header `nosniff`. `/uploads/` dan `/uploads/2026` menghasilkan 404
- [ ] Folder bersarang sampai 3 tingkat. Tingkat ke-4 ditolak. Hapus folder memindahkan isinya ke "Tanpa folder"
- [ ] Hapus media: hilang dari pustaka dan file fisik di `data/uploads` terhapus
- [ ] Author: bisa melihat pustaka, tidak bisa mengubah atau menghapus media orang lain (403), tidak melihat form folder
- [ ] Pemilih gambar: muncul di blok gambar, galeri, kolom, dan gambar unggulan. Pencarian, Esc, klik di luar, dan "Muat lebih banyak" bekerja
- [ ] Gambar tampil di pratinjau dan setelah artikel disimpan. Hapus media lalu simpan ulang artikel: blok dilewati tanpa galat
- [ ] Gambar pustaka tampil di admin (cek `img-src` di CSP `SecurityHeaders`)

## Catatan dan isu yang diketahui

- Seluruh Phase 7 belum dijalankan atau di-compile di Termux.
- **`content_html` disimpan saat artikel disimpan.** Artikel lama menampilkan gambar setelah disimpan ulang, dan media yang dihapus tetap tampil sebagai gambar rusak di artikel yang HTML-nya sudah tersimpan sampai disimpan ulang.
- `featured_media_id` hanya dijaga foreign key. Media yang sudah di-soft-delete masih lolos.
- Teks di blok gambar editor ("Pustaka media hadir di Phase 7...") masih lama karena `block-editor.js` tidak diubah.
- Tombol pemilih bergantung pada `aria-label="ID media"` dan `placeholder` di `block-editor.js`. Jika label itu diubah, tombol hilang.
- Pemilih belum bisa mengunggah langsung. Hanya ada tautan ke pustaka.
- `RenameFolder` sudah ada di service tetapi belum dipasang di UI.
- Resize atau thumbnail belum ada: gambar asli dipakai di semua tempat.
- Folder `data/` perlu masuk `.gitignore` dan dipasang sebagai volume bila memakai Docker.
- Kode WebP (`convert.go`, `convert_test.go`, `MEDIA_WEBP*`) boleh dihapus atau dibiarkan tidak aktif.

## Langkah berikutnya

- **Pages:** halaman hierarkis, template halaman, urutan, revisi, dan pratinjau, untuk menutup Phase 6.
- **Phase 8:** komentar.