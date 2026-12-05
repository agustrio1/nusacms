# NusaCMS: Dokumentasi Phase 1 (Foundation)

Dec 5, 2026 · @Trio Agus

## Ringkasan

Phase 1 (Foundation) selesai dan sudah terverifikasi berjalan di Termux pada 5 Desember 2026: server HTTP menyala, terhubung ke PostgreSQL, dan keempat tes endpoint lulus.

Phase ini menyiapkan dasar yang dipakai 13 phase berikutnya:

- konfigurasi dari environment variable
- logging terstruktur (`log/slog`)
- connection pool PostgreSQL (`pgx v5`)
- server HTTP dengan graceful shutdown (`chi v5`)
- middleware request ID, request logger, dan recovery
- endpoint health `/healthz` dan `/readyz`
- migrasi pertama (ekstensi PostgreSQL dan fungsi `set_updated_at`)

Hasil tes: `/healthz` 200, `/readyz` 200 dengan `database: ok`, `/nope` 404 berformat JSON, dan header `X-Request-ID` kustom dikembalikan apa adanya.

## Struktur folder dan file

Phase 1 hanya menyentuh 15 file. Folder lain dari struktur lengkap NusaCMS baru terisi di phase berikutnya.

```text
nusacms/
├── .env.example
├── go.mod
├── cmd/server/main.go
├── internal/
│   ├── app/app.go
│   ├── config/config.go
│   ├── database/postgres.go
│   ├── health/handler.go
│   ├── logger/logger.go
│   ├── security/security.go
│   └── middleware/
│       ├── request_id.go
│       ├── request_logger.go
│       ├── recovery.go
│       └── errors.go
└── migrations/
    ├── 000001_initial_extensions.up.sql
    └── 000001_initial_extensions.down.sql
```

Peran folder utama:

| Folder | Peran |
| --- | --- |
| `cmd/server` | Titik masuk saja: memuat config, memasang signal, memanggil app |
| `internal/app` | Composition root: merakit dependensi, router, dan server |
| `internal/config` | Membaca dan memvalidasi environment variable |
| `internal/database` | Pool pgx dan helper transaksi |
| `internal/logger` | Setup `slog` (teks atau JSON) |
| `internal/middleware` | Middleware HTTP yang dipakai ulang |
| `internal/health` | Endpoint liveness dan readiness |
| `internal/security` | Placeholder; diisi hashing, token, sanitizer mulai Phase 3 |
| `migrations` | Migrasi SQL bernomor, pasangan `up` dan `down` |

## Penjelasan tiap file

### cmd/server/main.go

Titik masuk program. `main()` hanya memanggil `run()` dan keluar dengan kode 1 jika ada error. `run()` memuat config, membuat logger, memasang `signal.NotifyContext` (Ctrl+C dan SIGTERM), membuat `App`, lalu menjalankannya. `defer application.Close()` menutup pool database saat program selesai.

### internal/config/config.go

Membaca semua pengaturan dari environment variable, tanpa library tambahan. Semua error validasi dikumpulkan lalu dilaporkan sekaligus, jadi kamu tidak perlu memperbaiki satu per satu. Nilai `DATABASE_URL` tidak pernah ikut tercetak di pesan error. Variabel `Version` bisa ditimpa saat build lewat `-ldflags`.

| Variabel | Default | Fungsi |
| --- | --- | --- |
| `APP_ENV` | development | development, staging, atau production |
| `HTTP_ADDR` | :8080 | Alamat dan port server |
| `DATABASE_URL` | (wajib) | Koneksi PostgreSQL |
| `DB_MAX_CONNS` / `DB_MIN_CONNS` | 10 / 1 | Ukuran pool |
| `LOG_LEVEL` | info | debug, info, warn, error |
| `LOG_FORMAT` | text (json di production) | Format log |

Timeout HTTP (`HTTP_READ_HEADER_TIMEOUT`, `HTTP_READ_TIMEOUT`, `HTTP_WRITE_TIMEOUT`, `HTTP_IDLE_TIMEOUT`, `HTTP_SHUTDOWN_TIMEOUT`) dan pengaturan pool lain bisa diatur lewat `.env.example`.

### internal/logger/logger.go

Membuat `slog.Logger` yang menulis ke stdout, format teks untuk development dan JSON untuk production. Setiap baris log otomatis membawa field `service` dan `env`.

### internal/database/postgres.go

`Connect` membuat pool pgx dari config, lalu melakukan ping untuk memastikan database benar-benar terjangkau sebelum server menerima request. `Pool()` dipakai sqlc di Phase 2. `InTx` adalah cara standar menjalankan operasi multi-langkah secara atomik: commit jika fungsi sukses, rollback jika error atau panic.

### internal/middleware

- `request_id.go`: memberi setiap request sebuah ID dan mengembalikannya di header `X-Request-ID`. ID dari klien dipakai hanya jika panjangnya 8 sampai 64 karakter dan berisi `A-Z a-z 0-9 - _`, supaya tidak bisa dipakai untuk menyuntik baris palsu ke log.
- `request_logger.go`: satu baris log per request (method, path, status, ukuran, durasi). Query string sengaja tidak dicatat karena bisa berisi token. Level log naik ke warn untuk 4xx dan error untuk 5xx.
- `recovery.go`: menangkap panic, mencatat stack trace di log server, dan membalas klien dengan 500 generik. Stack trace tidak pernah dikirim ke klien.
- `errors.go`: `WriteJSONError` menulis respons error JSON seragam dengan `request_id`.

### internal/health/handler.go

- `/healthz` (liveness): hanya menyatakan proses hidup, tidak menyentuh database.
- `/readyz` (readiness): ping database dengan batas 2 detik. Jika gagal, balas 503 dengan status `unavailable` tanpa membocorkan teks error database.

### internal/app/app.go

Composition root. `New` menyambungkan database lalu membangun `http.Server` dengan semua timeout dari config. `routes()` memasang middleware dengan urutan RequestID, RequestLogger, lalu Recovery, sehingga logger ikut mencatat 500 yang ditulis Recovery. Handler 404 dan 405 mengembalikan JSON. `Run` menjalankan server dan, saat sinyal berhenti datang, memanggil `Shutdown` dengan batas waktu agar request yang sedang berjalan selesai dulu.

### internal/security/security.go

Hanya berisi deklarasi `package security`. File ini sempat kosong dan membuat `go build` gagal dengan `expected 'package', found 'EOF'`; sekarang sudah diisi dan akan menampung hashing, token, dan sanitizer mulai Phase 3.

## Database

Migrasi 000001 menyiapkan tiga ekstensi PostgreSQL dan satu fungsi trigger. Ekstensi `pgcrypto` untuk helper kriptografi, `citext` untuk email dan slug yang tidak peka huruf besar-kecil, dan `pg_trgm` untuk indeks pencarian cepat. Fungsi `set_updated_at()` mengisi kolom `updated_at` otomatis lewat trigger di tabel-tabel berikutnya.

File `down` sengaja tidak memakai `CASCADE`. Jika migrasi lain masih memakai ekstensi atau fungsi itu, rollback gagal, sehingga urutan rollback harus dari nomor terbesar ke terkecil.

Koneksi development memakai user `postgres` tanpa password: `postgres://postgres@localhost:5432/nusacms?sslmode=disable`. Untuk production, buat role khusus dengan hak terbatas (Phase 14).

Rencana migrasi berikutnya, tiap nomor bergantung pada yang di atasnya:

| Nomor | Isi | Bergantung pada |
| --- | --- | --- |
| 000002 | users | 1 |
| 000003 | authentication (sessions, token reset dan verifikasi, login\_attempts) | 2 |
| 000004 | rbac (roles, permissions, role\_permissions, user\_roles) | 2 |
| 000005 | taxonomy (categories, tags) | 2 |
| 000006 | media (media\_folders, media) | 2 |
| 000007 | posts (post\_categories, post\_tags, post\_revisions) | 2, 5, 6 |
| 000008 | pages (page\_revisions) | 2, 6 |
| 000009 | comments | 2, 7 |
| 000010 | appearance (menus, menu\_items, widget\_areas, widgets) | 7, 8 |
| 000011 | themes (themes, theme\_settings, theme\_activations) | 2 |
| 000012 | plugins (plugins, plugin\_settings, plugin\_hooks, plugin\_activations) | 2 |
| 000013 | settings, redirects | 2 |
| 000014 | audit\_logs, notifications | 2 |
| 000015 | api\_tokens, webhooks | 2 |

Tabel `theme_settings` muncul dua kali di spesifikasi awal; tabel ini dibuat sekali, di migrasi 000011.

## Keamanan

Yang sudah diterapkan di Phase 1:

- Kredensial database hanya dibaca dari environment dan tidak pernah dicatat di log maupun pesan error.
- Panic menghasilkan 500 generik berisi request ID; stack trace hanya ada di log server.
- `X-Request-ID` dari klien dibatasi karakter dan panjangnya untuk mencegah log injection.
- Query string tidak masuk log akses karena bisa membawa token reset.
- `/readyz` tidak pernah menampilkan teks error database.
- Timeout baca, tulis, idle, dan batas ukuran header mengurangi risiko serangan slowloris.

Sengaja belum ada, dan dijadwalkan:

| Kontrol | Phase |
| --- | --- |
| CSRF, rate limiting, batas ukuran body request | 3 |
| Security headers dan Content Security Policy | 3 dan 14 |
| Pengaturan trusted proxy untuk IP klien (`RealIP` sengaja tidak dipakai karena header bisa dipalsukan) | 3 |
| Role database dengan hak terbatas dan grant tabel audit append-only | 2, 12, 14 |
