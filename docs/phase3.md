# NusaCMS: Dokumentasi Phase 3 (Authentication)

Dec 5, 2026 · @Trio Agus

## Ringkasan

Phase 3 menambahkan autentikasi: login, logout, sesi berbasis cookie, hashing password Argon2id, middleware sesi, proteksi CSRF, rate limit login, dan lockout akun. Phase ini dikerjakan dalam tiga bagian:

- **3A**: komponen keamanan dasar (hashing, token, CSRF, security headers, batas body)
- **3B**: paket `internal/auth` (logika login dan sesi, adaptor sqlc, tes dengan store palsu)
- **3C**: lapisan HTTP (handler, template, middleware sesi, rate limit, router) dan perintah `createadmin`

Status: dinyatakan aman oleh pengguna pada 5 Desember 2026. Hasil `go build` dan `go test` untuk 3A dan 3B sudah dilaporkan lulus.

## Struktur file

```text
cmd/createadmin/main.go
internal/
├── config/config.go            (diperluas: AuthConfig)
├── app/app.go                  (diperluas: wiring auth, grup rute)
├── security/
│   ├── password.go             Argon2id
│   ├── password_test.go
│   └── token.go                token acak, SHA-256 (bytea)
├── auth/
│   ├── auth.go                 tipe, error, interface Store
│   ├── service.go              login, autentikasi sesi, logout, rotasi
│   ├── store_pg.go             adaptor sqlc
│   ├── service_test.go
│   ├── context.go              Principal di context
│   └── cookie.go               cookie sesi
└── middleware/
    ├── csrf.go, csrf_test.go
    ├── security_headers.go
    ├── body_limit.go
    ├── clientip.go
    ├── ratelimit.go, ratelimit_test.go
    └── session.go              Session dan RequireAuth
web/
├── web.go                      embed template + Renderer
├── handlers/auth.go
└── templates/
    ├── layouts/auth.html
    └── auth/login.html
```


Alur utama

Login (POST /login): rate limit per IP, cek CSRF, validasi form, lalu auth.Service.Login. Service memeriksa throttle IP dan identifier, mencari user, memeriksa lockout, memverifikasi password, memeriksa status akun, lalu membuat sesi baru. Token mentah hanya dikirim lewat cookie; database menyimpan SHA-256-nya.

Request terautentikasi: middleware Session membaca cookie, memanggil Authenticate, dan menaruh Principal di context. RequireAuth mengarahkan request anonim ke /login (atau 401 + HX-Redirect untuk HTMX).

Logout (POST /logout): sesi dicabut di database dan cookie dihapus. Rute ini dilindungi CSRF.

Kebijakan dan konfigurasi

Variabel
Default
Fungsi
CSRF_SECRET
(wajib, min. 32 karakter)
Kunci tanda tangan token CSRF
COOKIE_SECURE
true di production, selain itu false
Flag Secure dan prefix __Host-
SESSION_TTL
12h
Masa berlaku sesi biasa
SESSION_REMEMBER_TTL
720h
Masa berlaku "ingat saya"
SESSION_IDLE_TIMEOUT
2h
Sesi biasa mati jika diam
LOGIN_MAX_ATTEMPTS
5
Gagal per akun dalam jendela waktu
LOGIN_MAX_IP_ATTEMPTS
30
Gagal per IP dalam jendela waktu
LOGIN_ATTEMPT_WINDOW
15m
Jendela hitung percobaan gagal
LOGIN_LOCK_DURATION
15m
Lama akun terkunci
LOGIN_RATE_LIMIT_PER_MIN
10
Batas POST /login per IP per menit

Password minimal 10 dan maksimal 128 karakter.

Keputusan desain

• Argon2id (64 MiB, 3 iterasi, 2 thread), parameter tersimpan di hash sehingga bisa di-upgrade bertahap.
• Token sesi acak 256 bit; database hanya menyimpan hash (bytea, 32 byte).
• Setiap login menerbitkan token baru, jadi session fixation tidak mungkin. Sesi lama dicabut saat login.
• Tidak ada rotasi token periodik: request HTMX paralel yang membawa token lama akan gagal. Rotasi hanya lewat RotateSession setelah perubahan hak atau password.
• CSRF: cookie bertanda tangan HMAC (double-submit) plus pemeriksaan header Origin. Token CSRF terikat sesi ditunda ke Phase 14; kolom sessions.csrf_secret sudah terisi.
• Pesan error login generik; waktu respons disamakan untuk akun yang tidak ada atau terkunci.
• Health endpoint (/healthz, /readyz) di luar CSRF dan sesi.
• IP klien dari RemoteAddr; header proxy tidak dipercaya sampai Phase 14.
• Auth bergantung pada interface Store, dan semua kode tipe sqlc ada di store_pg.go.

Keamanan

Diterapkan:

• Cookie sesi HttpOnly, SameSite=Lax, Secure + prefix __Host- di production
• Redirect next hanya path relatif lokal
• Cache-Control: no-store untuk halaman login dan area terproteksi
• Rate limit berlapis: limiter HTTP, throttle service, lockout akun
• Security headers dan Content Security Policy, batas body 1 MiB
• Kredensial dan secret tidak masuk log maupun pesan error

Belum ada, dan dijadwalkan:

Kontrol
Phase
Registrasi, lupa/reset password, verifikasi email, ganti password
3D (butuh SMTP)
Audit log login/logout
12
Token CSRF terikat sesi, proxy tepercaya, rate limit bersama
14
Rehash password otomatis saat login
setelah query khusus dibuat
Two-factor authentication
belum dijadwalkan

Catatan: limiter HTTP ada di memori (hilang saat restart, satu instance). createadmin melewati audit log karena audit baru ada di Phase 12.

Verifikasi manual

Isi centang setelah dicoba:

• ☐ go build ./... dan go test ./... lulus
• ☐ createadmin berhasil membuat Super Admin
• ☐ /login tampil di browser
• ☐ /admin sebelum login mengarah ke /login?next=%2Fadmin
• ☐ Password salah dan akun tidak ada menghasilkan pesan yang sama (401)
• ☐ Login benar mengarah ke /admin dan menampilkan sapaan
• ☐ Lima kali gagal lalu login benar menghasilkan pesan terlalu banyak percobaan
• ☐ login_attempts dan sessions terisi sesuai
• ☐ POST /login tanpa token CSRF menghasilkan 403
• ☐ /healthz menghasilkan 200 tanpa Set-Cookie

Catatan

• Pesan error password pendek di ErrPasswordTooShort bisa diubah menjadi "password minimal 10 karakter" agar lebih jelas.
• /admin dan gaya halaman login masih sementara sampai Phase 5 (Tailwind).
• Password database yang pernah muncul di dokumen sebelumnya sebaiknya diganti dan tidak ditulis di dokumen.

Langkah berikutnya

Phase 4 (RBAC): service permission, middleware RequirePermission, penugasan role dengan penguncian Super Admin, dan proteksi di level service.