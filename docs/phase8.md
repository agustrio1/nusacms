# NusaCMS: Ringkasan Phase 8 (Komentar)

Dec 8, 2026

## Ringkasan

Phase 8 membangun sistem komentar NusaCMS: model dan alur moderasi, halaman moderasi di admin, endpoint kirim komentar publik dengan perlindungan spam, pengaturan Diskusi, dan notifikasi ke penulis artikel.

| Bagian | Isi | Status |
| --- | --- | --- |
| 8A | Model, store pgx, service, izin, aturan status, riwayat moderasi | Menunggu verifikasi |
| 8B | Halaman moderasi admin (HTMX), aksi massal, balas dari admin, halaman detail | Menunggu verifikasi |
| 8C | `POST /comments`, token formulir HMAC, honeypot, rate limit, deteksi duplikat dan spam tautan | Menunggu verifikasi |
| 8D | Pengaturan Diskusi (tabel `settings`), persetujuan otomatis, notifikasi ke penulis | Menunggu verifikasi |

Belum dikerjakan: formulir dan daftar komentar di halaman publik (Phase 9), notifikasi ke moderator, audit log moderasi (Phase 12).

## Struktur file

```text
internal/
├── comments/
│   ├── comments.go          model, status, galat, interface Store
│   ├── util.go              pembersih input (nama, email, URL, IP, isi)
│   ├── access.go            izin comments.moderate
│   ├── service.go           Submit, Moderate, Restore, Delete, Reply, notifikasi
│   ├── pgstore.go           query pgx, riwayat moderasi
│   ├── pgstore_spam.go      hitung per IP, duplikat, email pernah disetujui, penulis artikel
│   ├── pgstore_settings.go  baca dan tulis settings discussion.*
│   ├── public.go            Guard: token, honeypot, flood, duplikat, tautan
│   ├── settings.go          Settings, SettingsProvider (cache 30 detik)
│   └── *_test.go
├── notifications/notifications.go   tambah Create
└── app/app.go               wiring, rute publik dan admin
web/
├── web.go                   halaman comments, comment-view, discussion
├── handlers/
│   ├── comments.go          moderasi admin
│   ├── comments_public.go   POST /comments, GET /comments/token
│   ├── discussion.go        pengaturan Diskusi
│   └── nav.go               menu Komentar dan Diskusi Ready
├── templates/admin/{comments,comment_view,discussion}.html
└── static/js/comments.js    pilih semua, konfirmasi aksi massal
```

## 8A: Model dan service

Status mengikuti database: `pending`, `approved`, `spam`, `trashed`.

| Dari | Boleh ke |
| --- | --- |
| pending, approved, spam | status lain di antara keempatnya (selain dirinya) |
| trashed | hanya lewat Restore |

- Komentar disimpan sebagai **teks polos**; template meng-escape saat tampil.
- Perpindahan status memakai `UPDATE ... WHERE status = <lama>` dan baris `comment_moderation_log` dalam satu transaksi. Dua moderator bersamaan tidak saling menimpa (yang kalah mendapat `ErrStale`).
- Restore mengembalikan ke status sebelum sampah, atau `pending` bila tidak ada.
- Komentar baru hanya untuk artikel `published` dengan `allow_comments`. Membalas hanya komentar `approved`, dengan batas kedalaman dari pengaturan (trigger database menghitung `depth` dan memastikan balasan satu artikel dengan induknya).
- Batas: isi 5000 karakter, nama 100, URL 200. Email dinormalkan huruf kecil dan hanya alamat polos.
- Hapus permanen hanya dari sampah; balasan dan riwayat ikut terhapus (CASCADE).

## 8B: Moderasi di admin

| Metode | URL | Fungsi |
| --- | --- | --- |
| GET | `/admin/comments` | Daftar: tab status, cari, filter `?post=`, paginasi (fragmen HTMX `comment-list`) |
| POST | `/admin/comments/bulk` | Aksi massal (`ids`, `action`) |
| GET | `/admin/comments/{id}` | Detail, data pengirim, riwayat moderasi |
| POST | `/admin/comments/{id}/reply` | Balas sebagai pengguna login (langsung `approved`) |
| POST | `/admin/comments/{id}/{action}` | `approve`, `unapprove`, `spam`, `trash`, `restore`, `delete` |

- Semua rute butuh `comments.moderate`, dan service memeriksanya lagi.
- Aksi massal diproses satu per satu; yang gagal dilewati dan dilaporkan ("5 berhasil, 1 dilewati"). Maksimal 100 komentar per permintaan.
- Parameter `next` hanya diterima bila berupa `/admin/comments...` (mencegah open redirect).
- IP dan user agent hanya terlihat oleh moderator.

## 8C: Pengiriman publik dan perlindungan spam

| Metode | URL | Fungsi |
| --- | --- | --- |
| POST | `/comments` | Kirim komentar (di dalam grup CSRF) |
| GET | `/comments/token?post_id=` | Terbitkan token formulir untuk halaman yang di-cache |

Lapisan pertahanan, berurutan:

1. **Honeypot** `nusa_hp` terisi: dibuang diam-diam, bot tetap menerima respons sukses.
2. **Token waktu HMAC**, terikat ke artikel, kunci diturunkan dari `CSRF_SECRET`. Ditolak bila lebih cepat dari 3 detik, lebih tua dari 6 jam, atau dipalsukan.
3. **Rate limit** 5 kiriman per menit per IP (memori), ditambah batas database 10 komentar per IP dalam 10 menit (tetap berlaku setelah restart, dibalas 429).
4. **Duplikat:** isi, email, dan artikel sama dalam 24 jam ditolak.
5. **Tautan:** lebih dari 3 tautan langsung `spam` (pengirim tetap melihat "menunggu moderasi").

Aturan lain:

- Pengguna login memakai nama dan email akunnya. Pemegang `comments.moderate` langsung `approved` (tetap wajib token).
- Tanpa `Accept: application/json` respons berupa redirect ke `redirect` (hanya path lokal) dengan `?comment=pending#comments`.
- `redirect` diperiksa agar tidak menjadi open redirect (`//evil.com` ditolak).

## 8D: Pengaturan Diskusi dan notifikasi

Halaman `/admin/settings/discussion` (izin `settings.manage`), disimpan di tabel `settings`:

| Kunci | Arti | Default |
| --- | --- | --- |
| `discussion.allow_guests` | tamu boleh berkomentar (mati = wajib login) | `true` |
| `discussion.approval` | `manual`, atau `previous` (otomatis disetujui bila email pernah punya komentar disetujui) | `manual` |
| `discussion.max_depth` | balasan bersarang, 0 sampai 10 | `3` |
| `discussion.notify_author` | notifikasi ke penulis artikel | `true` |

- Pengaturan di-cache 30 detik per proses; setelah disimpan, proses itu langsung memakai nilai baru. Bila database gagal, dipakai nilai terakhir yang diketahui.
- Komentar bertaut banyak tetap `spam` apa pun mode persetujuannya.
- Notifikasi dikirim ke penulis artikel untuk komentar `pending` atau `approved`, bukan spam, dan tidak untuk komentar penulis sendiri. Tautannya ke editor artikel (supaya penulis tanpa `comments.moderate` tidak kena 403). Kegagalan hanya dicatat di log.

## Keamanan

Diterapkan:

- Isi komentar teks polos dan di-escape saat tampil; kontrol karakter dan bidi ditolak.
- Semua parameter SQL terikat; pencarian di-escape.
- Izin diperiksa di rute dan di service. Semua POST dilindungi CSRF.
- Token formulir HMAC, honeypot, rate limit berlapis, deteksi duplikat dan spam tautan.
- `next` dan `redirect` hanya path lokal.
- IP dan user agent hanya dilihat moderator.

Belum ada, dan dijadwalkan:

| Kontrol | Phase |
| --- | --- |
| Audit log moderasi dan perubahan pengaturan | 12 |
| Formulir dan daftar komentar di tema publik | 9 |
| Notifikasi ke moderator | belum dijadwalkan |

## Verifikasi manual

Isi centang setelah dicoba:

- [ ] `gofmt -l .`, `go build ./...`, `go vet ./...`, `go test ./internal/comments/...` lulus
- [ ] `SELECT name FROM permissions WHERE name LIKE 'comments.%';` berisi `comments.moderate` (yang tidak ada hanya bisa dipakai Super Admin)
- [ ] `\d settings` (key unik, value jsonb) dan `\d notifications` (tanpa kolom wajib selain `user_id`, `title`, `body`, `url`) sesuai asumsi
- [ ] Komentar uji lewat `psql`: tab, angka, pencarian, dan filter `?post=` benar
- [ ] Setujui, spam, sampah, pulihkan (kembali ke status sebelumnya), hapus permanen; tiap langkah tercatat di riwayat
- [ ] Aksi massal berhasil; tanpa pilihan atau aksi tidak terkirim
- [ ] Balas komentar disetujui: balasan `Disetujui` dan berindentasi; form balas hilang di batas kedalaman
- [ ] `<script>` di isi komentar tampil sebagai teks
- [ ] `curl` 8C: sukses `pending`; ulang persis = 422 duplikat; terlalu cepat = 422; token palsu = 422
- [ ] `nusa_hp` terisi: respons sukses tetapi tidak ada komentar baru
- [ ] Empat tautan: masuk tab Spam; lebih dari 5 kiriman per menit ditolak; 10 per IP per 10 menit = 429
- [ ] Tanpa `csrf_token` ditolak; `redirect=//evil.com` diabaikan
- [ ] Artikel draf atau `allow_comments = false`: 422 "ditutup"
- [ ] Pengaturan Diskusi tersimpan dan bertahan; matikan tamu = komentar tamu ditolak
- [ ] Mode `previous`: email yang pernah disetujui langsung `Disetujui`; email baru `Menunggu`
- [ ] Notifikasi muncul untuk penulis artikel; tidak untuk spam dan komentar sendiri
- [ ] Pengguna tanpa `comments.moderate` atau `settings.manage` mendapat 403

## Catatan dan isu yang diketahui

- Seluruh Phase 8 belum dijalankan atau di-compile di Termux.
- Dua asumsi skema belum dikonfirmasi: tabel `settings` (`ON CONFLICT (key)`) dan `notifications` (kolom wajib).
- Dashboard menghitung komentar dengan `status <> 'trashed'`, jadi spam ikut terhitung. Bisa diganti `status IN ('pending','approved')` di `Counts`, `DailySeries`, dan `RecentActivity`.
- Nama moderator di riwayat tampil sebagai "Moderator" atau "Sistem", belum nama asli.
- Aksi massal berjalan berurutan, bukan satu transaksi, dan hasilnya dirender langsung (refresh bisa meminta kirim ulang).
- Rate limit dalam memori per proses dan reset saat restart; batas database menutup celahnya.
- Di belakang proxy, `ClientIP` harus dikonfigurasi memercayai header proxy dengan benar, jika tidak semua pengunjung terlihat satu IP.
- Cache pengaturan 30 detik: instance lain menyusul dalam 30 detik setelah disimpan.
- Pengaturan "wajib login" menolak tamu; halaman registrasi publik belum ada.

## Langkah berikutnya

- **Phase 9:** tema, penyajian halaman publik, menu, widget, dan pemasangan formulir komentar (memakai `Guard.Token` dan `Service.Approved`).