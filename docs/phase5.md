# NusaCMS: Ringkasan Phase 5 (Admin UI)

Dec 6, 2026

## Ringkasan

Phase 5 membangun antarmuka admin NusaCMS: pipeline Tailwind v4 lewat bun (tanpa CDN), design system, layout admin dengan sidebar dan header, installer web ala WordPress, dan dashboard dengan widget dari PostgreSQL.

Phase ini dikerjakan dalam empat bagian:

| Bagian | Isi | Status |
| --- | --- | --- |
| 5A | Pipeline Tailwind v4, token warna terang dan gelap, kelas komponen, JavaScript lokal | Dinyatakan aman |
| 5B | Layout admin, sidebar, header, notifikasi, halaman Role, penyajian aset statis | Dinyatakan aman |
| Installer | Pemasangan pertama lewat browser (admin pertama, judul situs) | Dinyatakan aman |
| 5C | Dashboard: 14 widget, grafik, filter rentang, Quick Draft | Menunggu verifikasi |

## Struktur file

```text
package.json
web/
├── assets/input.css                  sumber CSS (Tailwind v4)
├── web.go                            embed template + aset, Renderer, StaticHandler
├── static/
│   ├── css/app.css                   hasil build
│   ├── js/theme-init.js              tema + keadaan sidebar sebelum halaman digambar
│   ├── js/admin.js                   komponen Alpine (CSP) + header CSRF untuk HTMX
│   ├── js/htmx.min.js                hasil salin dari node_modules
│   ├── js/alpine.min.js              hasil salin (build CSP)
│   └── ui-kit.html                   pratinjau komponen (khusus development)
├── handlers/
│   ├── nav.go                        satu definisi menu sidebar
│   ├── admin.go                      Shell, RequireAny, placeholder, halaman Role
│   ├── install.go                    installer web
│   ├── dashboard.go                  handler dashboard + fragmen HTMX
│   └── dashboard_view.go             kartu, grafik, format angka, kesehatan sistem
└── templates/
    ├── layouts/{admin,setup}.html
    ├── partials/{sidebar,header}.html
    ├── install/install.html
    └── admin/{dashboard,notice,roles}.html
internal/
├── app/app.go                        wiring dan rute
├── config/install.go                 INSTALL_TOKEN
├── install/                          layanan pemasangan pertama
├── notifications/                    notifikasi untuk header
├── dashboard/                        query dashboard
└── middleware/install_gate.go        gerbang ke /install
```

## 5A: Pipeline dan design system

- **Tailwind v4 tanpa `tailwind.config.js`.** Konfigurasi ada di CSS: `@theme`, `@source`, dan `@custom-variant dark`.
- **Pemindaian kelas dibatasi.** `source(none)` mematikan deteksi otomatis, dan `@source` hanya menunjuk `web/templates`, `web/handlers`, dan `internal`.
- **Token semantik.** Warna seperti `bg-surface` dan `text-foreground` membaca variabel CSS. Mode gelap cukup mengganti variabel di kelas `.dark` pada `<html>`.
- **Alpine versi CSP (`@alpinejs/csp`).** Tidak butuh `unsafe-eval`. Semua logika ada di `admin.js`, dan template hanya memanggil nama komponen dan method.
- **HTMX seri 2** dipasang lewat bun lalu disalin ke `web/static/js`. Tidak ada CDN.
- **Kelas komponen:** tombol, form, card, badge, alert, tabel (`data-table`, karena `table` bentrok dengan utility Tailwind), tab, pagination, dropdown, modal, empty state, spinner, tooltip CSS, dan kelas shell admin.

Perintah build:

```bash
bun add -d tailwindcss @tailwindcss/cli htmx.org@2 @alpinejs/csp
bun run build     # vendor + css:build
```

Jalankan `bun run css:build` setiap kali template memakai kelas Tailwind baru, dan sebelum `go build` (aset di-embed ke binary).

## 5B: Layout admin

- **Aset statis** disajikan dari binary di `/static/*`, di luar CSRF dan sesi. Hanya `css/` dan `js/` yang di-embed, listing direktori dimatikan, dan `ui-kit.html` serta `uploads/` tidak ikut.
- **Satu definisi menu** (`nav.go`) menjadi sumber untuk sidebar, rute placeholder, dan pengecekan izin. Menu yang belum ada halamannya menampilkan "Segera hadir" lewat rute yang tetap dilindungi permission.
- **Sidebar** bisa diciutkan di layar lebar (atribut `data-sidebar` di `<html>`, jadi tidak berkedip) dan menjadi drawer di layar sempit.
- **Header:** pencarian global, menu "Baru" (quick create), notifikasi dari tabel `notifications`, menu akun, ganti tema (terang, gelap, sistem), dan logout lewat POST dengan CSRF.
- **Halaman Role** (hanya baca) menggantikan rute uji teks dari Phase 4.
- **HTMX:** setiap request membawa header `X-CSRF-Token` dari `<meta name="csrf-token">`. Meta `htmx-config` mematikan indikator inline dan `allowEval`, serta `historyCacheSize` 0.
- **Renderer** punya `RenderFragment` untuk respons HTMX parsial.

## Installer web

Saat belum ada satu pun pengguna, semua halaman mengarah ke `/install`. Pengguna mengisi judul situs, username, email, nama tampilan, password, dan pilihan mesin pencari. Setelah submit, Super Admin dibuat dan pengguna langsung masuk ke dashboard.

- **Terkunci setelah terpasang.** Status terpasang berarti ada baris di `users`, termasuk yang di-soft-delete.
- **Aman dari pemasangan bersamaan.** Pembuatan admin berjalan dalam satu transaksi dengan advisory lock dan pengecekan ulang di dalam lock.
- **`INSTALL_TOKEN` (opsional).** Bila diisi, formulir meminta kode itu. Disarankan untuk server publik.
- **Password** di-hash Argon2id sebelum transaksi dibuka, tidak pernah dikirim balik ke formulir, dan tidak dicatat di log.
- `createadmin` tetap ada untuk instalasi tanpa browser.

## 5C: Dashboard

Semua angka berasal dari query PostgreSQL.

| Widget | Izin | Catatan |
| --- | --- | --- |
| Total Artikel, Terbit, Draf | `posts.view` | Selisih "baru dalam periode" |
| Total Halaman | `pages.view` atau `pages.manage` | |
| Total Komentar, Menunggu Moderasi | `comments.moderate` | Kartu moderasi bertanda bila > 0 |
| Total Pengguna | `users.view` atau `users.manage` | |
| Tayangan Bulanan | semua | Nonaktif: "Analitik belum diaktifkan" |
| Grafik aktivitas | `posts.view` atau `comments.moderate` | SVG dari server, seri dibatasi per izin |
| Draf cepat | `posts.create` | HTMX, memicu penyegaran "Artikel terbaru" |
| Artikel terbaru | `posts.view` atau `posts.edit_own` | Tanpa `posts.view`: hanya milik sendiri |
| Aktivitas terbaru | `posts.view` | Artikel, halaman, dan komentar baru |
| Peristiwa audit | `audit.view` | Kosong sampai Phase 12 |
| Login terakhir | semua | Dari `login_attempts` |
| Aksi cepat | per tautan | Badge jumlah komentar menunggu |
| Kesehatan sistem | `system.health` | Polling 60 detik |
| Tema aktif, Plugin aktif | `themes.manage`, `plugins.manage` | |

Rute dashboard:

| Metode | URL | Izin | Respons |
| --- | --- | --- | --- |
| GET | `/admin/dashboard` | `dashboard.view` | Halaman penuh |
| GET | `/admin/dashboard/overview?range=7d\|30d\|90d` | `dashboard.view` | Fragmen HTMX |
| GET | `/admin/dashboard/recent-posts` | `posts.view` atau `posts.edit_own` | Fragmen HTMX |
| GET | `/admin/dashboard/health` | `system.health` | Fragmen HTMX |
| POST | `/admin/dashboard/quick-draft` | `posts.create` | Fragmen HTMX |

Keputusan desain 5C:

- Satu widget yang gagal dimuat hanya menampilkan "Gagal memuat"; halaman tetap tampil.
- Fragmen HTMX selalu berstatus 200, karena HTMX tidak menukar respons 4xx dan 5xx.
- Quick Draft menyimpan judul dan catatan singkat ke kolom `excerpt`. Isi artikel diisi editor di Phase 6, karena format blok belum ditetapkan.
- Hari dihitung dengan zona waktu `settings.site.timezone`, dan `time/tzdata` ditanam di binary.

## Keamanan

Diterapkan:

- Izin diperiksa di server untuk setiap rute admin (termasuk placeholder dan fragmen), bukan hanya dengan menyembunyikan menu. Widget yang tidak berhak tidak dimuat dari database.
- Tidak ada skrip inline: semua JavaScript dari `/static/`, dan CSP `script-src 'self'` tetap berlaku.
- Semua teks pengguna di-escape `html/template`. Grafik SVG dibuat dari angka.
- Semua parameter SQL terikat. Rentang tanggal hanya dari tiga nilai tetap.
- Logout dan semua POST dilindungi CSRF. Halaman admin memakai `Cache-Control: no-store`.
- Installer: advisory lock, token pemasangan dengan `ConstantTimeCompare`, dan rate limit yang sama dengan login.

Belum ada, dan dijadwalkan:

| Kontrol | Phase |
| --- | --- |
| Audit log (peristiwa audit di dashboard terisi) | 12 |
| Menandai notifikasi sudah dibaca | 12 |
| Tayangan Bulanan (butuh fitur analitik) | belum dijadwalkan |
| Keputusan commit atau build CI untuk `app.css` | 14 |

## Verifikasi manual

Isi centang setelah dicoba:

- [ ] `bun run build`, `gofmt -l .`, `go build ./...`, `go vet ./...` lulus
- [ ] `go test ./internal/dashboard/... ./web/handlers/... ./internal/install/...` lulus
- [ ] `/static/css/app.css` menghasilkan 200, sedangkan `/static/css/` dan `/static/ui-kit.html` menghasilkan 404
- [ ] Database kosong: `/` mengarah ke `/install`, formulir kosong menampilkan pesan per field, data benar langsung masuk ke dashboard
- [ ] `/install` setelah terpasang mengarah ke `/login`
- [ ] Dengan `INSTALL_TOKEN`, formulir meminta kode pemasangan
- [ ] Sidebar: grup menu terbuka, ciut di layar lebar, dan drawer di layar sempit
- [ ] Ganti tema bertahan setelah refresh
- [ ] Dashboard: delapan kartu cocok dengan hasil `SELECT count(*)`
- [ ] Tombol 7, 30, dan 90 hari mengganti kartu dan grafik tanpa reload
- [ ] Quick Draft: judul kosong menampilkan pesan, judul benar tersimpan, dan "Artikel terbaru" ikut diperbarui
- [ ] Pengguna berrole `author` atau `contributor` hanya melihat widget yang berhak
- [ ] `/admin/themes` untuk pengguna tanpa izin menampilkan "Akses ditolak" (403)

## Catatan dan isu yang diketahui

- 5C belum diverifikasi di Termux.
- Informasi "login sebelumnya" bergantung pada `login_attempts` yang mencatat login sukses dengan `user_id`. Bila tidak, kartu menampilkan "Belum ada riwayat login sebelumnya".
- Quick Draft tanpa JavaScript hanya menyimpan, tanpa pesan sukses atau error.
- `time/tzdata` menambah ukuran binary sekitar 450 KB.
- Halaman login masih memakai CSS inline lama, belum Tailwind.
- `INSTALL_TOKEN` belum tercatat di `.env.example`.
- Password database yang pernah muncul di percakapan sebaiknya diganti, dan tidak ditulis di dokumen.

## Langkah berikutnya

Phase 6 (Konten): artikel, halaman, kategori, tag, revisi, editor blok, dan alur penerbitan. Ini fase terbesar, jadi akan dibagi beberapa bagian.
