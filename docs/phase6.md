# NusaCMS: Ringkasan Phase 6 (Konten)

Dec 6, 2026

## Ringkasan

Phase 6 membangun pengelolaan konten NusaCMS: model blok dengan sanitasi di server, kategori dan tag, artikel dengan alur status, revisi, editor blok, penerbitan terjadwal, dan pratinjau.

| Bagian | Isi | Status |
| --- | --- | --- |
| 6A | Paket `blocks`: 14 tipe blok, validasi, sanitasi, render HTML | Selesai |
| 6B | (isi sendiri) | Selesai |
| 6C | (isi sendiri) | Selesai |
| 6D | Kategori hierarkis dan tag (`internal/taxonomy`) | Selesai |
| 6E | Artikel, alur status, revisi, izin per artikel (`internal/posts`) | Selesai |
| 6F | Editor blok (`block-editor.js`, `block-editor.css`, `post_edit.html`) | Selesai |
| 6G | Worker penerbitan terjadwal (`internal/scheduler`) | Menunggu verifikasi |
| 6H | Halaman pratinjau artikel | Menunggu verifikasi |

Belum dikerjakan: **Halaman (Pages)** hierarkis dan `page_revisions`.

## Struktur file

```text
internal/
├── blocks/                 model blok, validasi, sanitasi, render
│   ├── blocks.go           Registry, Env, helper validasi
│   ├── builtin.go          13 tipe bawaan
│   ├── table.go            blok tabel (tipe ke-14)
│   ├── content.go          ParseContent, NormalizeContent, ContentJSON
│   └── text.go             PlainText, MediaIDs, Excerpt
├── taxonomy/               kategori dan tag
│   ├── taxonomy.go         model, Store, Flatten
│   ├── service.go          logika, validasi, ResolveTags
│   └── pgstore.go          implementasi sqlc
├── posts/                  artikel
│   ├── posts.go            model, status, input
│   ├── service.go          CRUD, Transition, Restore, revisi
│   ├── preview.go          pratinjau (6H)
│   ├── transitions.go      aturan perpindahan status, planPublish
│   ├── access.go           izin per artikel
│   ├── content.go          prepareContent, normalizeCategories
│   ├── util.go             UUID, cleanLine, normalizeSEO
│   └── pgstore.go          query pgx, revisi, autosave
├── scheduler/              pekerjaan latar belakang (6G)
└── app/app.go              wiring, rute, runner
web/
├── web.go                  daftar halaman (admin/post-preview ditambah)
├── handlers/
│   ├── posts.go            daftar, editor, status, autosave
│   └── posts_preview.go    pratinjau (6H)
├── templates/admin/{posts,post_edit,post_preview}.html
└── static/
    ├── css/{block-editor,post-preview}.css
    └── js/block-editor.js
```

## 6A: Model blok

- Dokumen berbentuk `{"version":1,"blocks":[{id,type,data}]}`, disimpan sebagai array blok di kolom JSONB.
- **14 tipe:** paragraph, heading, image, gallery, quote, list, table, code, separator, button, video, html, columns, spacer.
- **Klien tidak dipercaya.** Semua data dinormalisasi di server (`Normalize*`), dan HTML disanitasi ulang saat render.
- HTML inline dibatasi lewat bluemonday. Blok `html` memakai kebijakan UGC.
- URL hanya boleh path lokal, `#anchor`, http(s), mailto, dan tel.
- Video hanya YouTube dan Vimeo, disimpan sebagai `provider` + `video_id`, lalu dirender lewat `youtube-nocookie`.
- Batas: 1 MiB per dokumen, 500 blok, kedalaman kolom 1 tingkat (kolom tidak boleh bersarang).
- Tipe blok baru bisa didaftarkan lewat `Registry.Register`, siap untuk plugin di Phase 10. Blok tak dikenal dipertahankan apa adanya oleh editor.

## 6D: Kategori dan tag

- Kategori hierarkis, maksimal 5 tingkat. Pengecekan siklus dilakukan di service dan di trigger database.
- Slug unik. Slug kosong dibuat otomatis dari nama.
- `ResolveTags` dipakai editor: mencari tag tanpa membedakan huruf besar kecil, membuat yang belum ada, dan menangani balapan antar request. Maksimal 20 tag per artikel.
- Pencarian tag memakai `escapeLike`, jadi karakter `%` dan `_` bersifat literal.

## 6E: Artikel

**Status:** `draft`, `pending`, `scheduled`, `published`, `archived`, `trashed`.

| Dari | Boleh ke |
| --- | --- |
| draft | pending, scheduled, published, trashed |
| pending | draft, scheduled, published, trashed |
| scheduled | draft, scheduled, published, trashed |
| published | draft, archived, trashed |
| archived | draft, published, trashed |
| trashed | hanya lewat Restore |

**Izin:**

| Aksi | Izin |
| --- | --- |
| Lihat semua artikel | `posts.view` atau `posts.edit` |
| Buat | `posts.create` |
| Ubah artikel orang lain | `posts.edit` |
| Ubah milik sendiri | `posts.edit_own`, hanya saat draft atau pending |
| Terbit, jadwal, arsip, featured, sticky, blok HTML | `posts.publish` |
| Hapus permanen | `posts.delete` |

Aturan penting:

- Pindah status memakai `StatusChange.Expect` (UPDATE bersyarat), jadi dua request bersamaan tidak saling menimpa. Yang kalah mendapat `ErrStale`.
- Simpan memakai `base_updated_at` untuk mendeteksi artikel yang sudah berubah di tempat lain.
- Slug unik. Slug otomatis dicoba ulang sampai 3 kali bila terjadi balapan.
- Artikel kosong tidak bisa diterbitkan atau dijadwalkan.
- Tanggal terbit: kosong = sekarang, masa depan = scheduled, masa lalu = backdate. Jadwal maksimal 5 tahun ke depan.
- `Restore` mengembalikan artikel terjadwal yang waktunya sudah lewat ke draf, supaya tidak terbit diam-diam.
- **Revisi:** simpan manual membuat revisi baru (dilewati bila isi sama dengan revisi terakhir), maksimal 50 revisi manual. Autosave hanya satu per artikel dan tidak mengubah artikel. `RestoreRevision` lewat jalur simpan biasa, jadi divalidasi ulang.

## 6F: Editor blok

- Vanilla JS tanpa inline handler dan tanpa eval, sesuai CSP.
- Tambah, hapus, gandakan, pindah, undo dan redo, menu `/`, dan menu sisip.
- Format teks (tebal, miring, garis bawah, coret, tautan Ctrl+K). Hasil paste dibersihkan.
- Editor tabel (tambah dan hapus baris dan kolom, navigasi Tab dan panah).
- Kolom dengan 2 sampai 4 kolom.
- Validasi di klien (UUID media, URL, bahasa kode) sebagai bantuan saja, validasi sebenarnya tetap di server.
- Autosave 5 detik setelah ada perubahan, hanya untuk artikel yang sudah tersimpan.
- Tombol status menyimpan isi editor dulu lewat `fetch`, baru memindahkan status.
- Peringatan `beforeunload` saat ada perubahan yang belum disimpan.

## 6G: Penerbitan terjadwal

- `scheduler.Runner` menjalankan job berkala, langsung sekali saat start (mengejar jadwal saat server mati), tidak pernah tumpang tindih, tahan panic, dan punya timeout 30 detik per eksekusi.
- Job `publish-scheduled-posts` memanggil `posts.Service.PublishDue` tiap 30 detik. Isinya satu UPDATE atomik, jadi aman untuk banyak instance.
- `App.Run` menghentikan runner dan menunggu job selesai sebelum database ditutup.

## 6H: Pratinjau

| Metode | URL | Izin | Fungsi |
| --- | --- | --- | --- |
| GET | `/admin/posts/{id}/preview` | `postAny` + baca artikel | Versi tersimpan |
| GET | `/admin/posts/{id}/preview?rev=N` | sama | Revisi tertentu (termasuk autosave) |
| POST | `/admin/posts/{id}/preview` | sama | Isi editor yang belum disimpan |
| POST | `/admin/posts/preview` | `posts.create` | Pratinjau artikel baru |

- Pratinjau isi editor melewati jalur validasi yang sama dengan simpan dan tidak menulis ke database.
- Respons memakai `Cache-Control: no-store` dan `X-Robots-Tag: noindex, nofollow`.
- Perbaikan di `block-editor.js`: submit dari tombol `formtarget="_blank"` tidak lagi mengisi `submitting`, supaya autosave dan peringatan keluar halaman tetap aktif.

## Rute artikel

| Metode | URL | Handler |
| --- | --- | --- |
| GET | `/admin/posts` | List |
| GET | `/admin/posts/create` | New |
| POST | `/admin/posts` | Create |
| GET | `/admin/posts/{id}/edit` | Edit |
| POST | `/admin/posts/{id}` | Update |
| POST | `/admin/posts/{id}/status` | Status |
| POST | `/admin/posts/{id}/restore` | Restore |
| POST | `/admin/posts/{id}/delete` | Delete (permanen, hanya dari sampah) |
| POST | `/admin/posts/{id}/autosave` | Autosave (JSON) |
| POST | `/admin/posts/{id}/revisions/{n}/restore` | RestoreRevision |

Kategori dan tag: `/admin/categories` dan `/admin/tags` (daftar, buat, ubah, hapus), dilindungi `categories.manage` dan `tags.manage`.

## Keamanan

Diterapkan:

- Semua parameter SQL terikat. Urutan daftar memakai whitelist, dan pencarian di-escape.
- HTML hanya berasal dari render server atas blok yang sudah dinormalisasi dan disanitasi.
- Izin diperiksa di service untuk setiap aksi, bukan hanya di rute.
- Penulis tanpa `posts.view` hanya melihat artikelnya sendiri.
- Semua POST dilindungi CSRF.
- Pratinjau tidak di-cache dan tidak diindeks mesin pencari.
- Blok HTML bebas, featured, dan sticky membutuhkan `posts.publish`.

Belum ada, dan dijadwalkan:

| Kontrol | Phase |
| --- | --- |
| Audit log untuk perubahan artikel dan penerbitan otomatis (`PublishDue` perlu `RETURNING id`) | 12 |
| Pemilih gambar dan render gambar | 7 |
| Pratinjau mengikuti tema aktif | 9 |

## Verifikasi manual

Isi centang setelah dicoba:

- [ ] `gofmt -l .`, `go build ./...`, `go vet ./...` lulus
- [ ] `go test ./internal/scheduler/... ./internal/posts/... ./internal/blocks/... ./internal/taxonomy/...` lulus
- [ ] Kategori: buat, ubah induk, hapus. Siklus dan kedalaman lebih dari 5 ditolak
- [ ] Tag: tag baru dari editor dibuat otomatis, nama yang sama beda huruf besar kecil tidak membuat duplikat
- [ ] Buat artikel dengan paragraf, judul, daftar, tabel, dan kolom, lalu simpan dan muat ulang. Isinya sama
- [ ] Slug ganda ditolak, slug kosong dibuat otomatis
- [ ] Alur status: draf, review, terbit, arsip, sampah, pulihkan, hapus permanen
- [ ] Jadwalkan artikel 2 menit ke depan. Dalam sekitar 30 detik setelah waktunya status menjadi Terbit
- [ ] Jadwalkan artikel, matikan server sampai waktunya lewat, nyalakan lagi. Artikel terbit saat start
- [ ] Revisi: simpan beberapa kali, pulihkan revisi lama, tercatat sebagai revisi baru
- [ ] Autosave: setelah 5 detik status berubah ke "Autosave tersimpan"
- [ ] Pratinjau isi editor (tanpa simpan), pratinjau tersimpan, dan `?rev=N`. `?rev=9999` menghasilkan 404
- [ ] Setelah klik Pratinjau, autosave dan peringatan keluar halaman tetap aktif
- [ ] Author tidak bisa membuka pratinjau atau editor artikel orang lain (403)
- [ ] Author tanpa `posts.publish` tidak bisa menyimpan blok HTML atau mengubah featured dan sticky
- [ ] Dua tab mengedit artikel yang sama: simpan kedua menampilkan pesan "artikel sudah berubah"

## Catatan dan isu yang diketahui

- **Halaman (Pages)** dan `page_revisions` belum dibuat. Ini perlu selesai sebelum Phase 6 ditutup.
- Gambar, galeri, dan gambar unggulan masih memakai ID media (UUID) manual. Gambar belum tampil sampai Phase 7 (`MediaLoader` masih `nil`).
- Interval worker (30 detik) ditulis langsung di `app.go`, belum masuk konfigurasi env.
- `publish_at` memakai zona waktu server.
- Tombol Pratinjau di editor bergantung pada `block-editor.js` yang menyalin blok ke `#content-input` saat event submit. Sudah dicek dari kode, belum dicoba di browser.
- Iframe video di pratinjau bisa terblokir bila CSP `SecurityHeaders` membatasi `frame-src`.
- Pratinjau memakai gaya `.nusa-*` sementara di `post-preview.css`. Digantikan stylesheet tema di Phase 9.
- 6G dan 6H belum dijalankan atau di-compile di Termux.

## Langkah berikutnya

Pilih salah satu:

- **Pages:** halaman hierarkis, template halaman, urutan, revisi, dan pratinjau (memakai ulang pola 6H), untuk menutup Phase 6.
- **Phase 7 (Media):** migrasi, `MediaStorage`, upload aman, perpustakaan media, dan pemilih gambar.