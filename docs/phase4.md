# NusaCMS --- Ringkasan Phase 4: Role-Based Access Control (RBAC)

> **Status:** Implementasi telah disiapkan dan menunggu validasi di
> lingkungan Termux.\
> **Catatan:** Phase 4 belum dinyatakan selesai sampai seluruh
> pemeriksaan build, test, dan validasi database berhasil dijalankan.

## 1. Tujuan Phase 4

Phase 4 berfokus pada penerapan **Role-Based Access Control (RBAC)**
untuk mengatur hak akses pengguna NusaCMS berdasarkan role dan
permission.

Tujuan utamanya:

-   Memusatkan pemeriksaan permission agar konsisten di seluruh
    aplikasi.
-   Mendukung pemeriksaan akses pada level request dan service.
-   Menerapkan perlindungan terhadap eskalasi hak akses.
-   Melindungi role sistem dan akun Super Admin.
-   Memastikan perubahan permission berlaku pada request berikutnya.

## 2. Struktur file yang disiapkan

``` text
internal/
├── rbac/
│   ├── permissions.go
│   ├── rbac.go
│   ├── access.go
│   ├── service.go
│   ├── store_pg.go
│   └── service_test.go
└── middleware/
    └── rbac.go

internal/app/
└── app.go
```

Tanggung jawab utama:

  -----------------------------------------------------------------------
  File                                Tanggung jawab
  ----------------------------------- -----------------------------------
  `permissions.go`                    Konstanta permission yang digunakan
                                      aplikasi

  `rbac.go`                           Tipe dan kontrak utama RBAC

  `access.go`                         Pemeriksaan akses per request

  `service.go`                        Operasi pengelolaan role dan
                                      permission beserta aturan
                                      keamanannya

  `store_pg.go`                       Adapter penyimpanan PostgreSQL/SQLC

  `service_test.go`                   Unit test service RBAC

  `middleware/rbac.go`                Middleware untuk memuat access
                                      context dan membatasi route

  `app.go`                            Registrasi middleware dan route
                                      aplikasi
  -----------------------------------------------------------------------

Seluruh implementasi RBAC ditempatkan dalam satu package `internal/rbac`
untuk menghindari circular dependency.

## 3. Desain pemeriksaan akses

Objek `Access` disediakan untuk setiap request dan memuat informasi
akses pengguna.

Kemampuan yang direncanakan:

-   `Can`: memeriksa apakah pengguna memiliki permission.
-   `Require`: memastikan permission tersedia sebelum operasi
    dilanjutkan.
-   `CanOrOwn`: mendukung pemeriksaan permission dengan aturan
    kepemilikan resource.
-   Lazy loading: data permission dimuat saat diperlukan dan digunakan
    kembali selama request yang sama.

Tidak digunakan cache permission lintas-request. Dengan demikian,
perubahan role atau permission akan berlaku pada request berikutnya
setelah perubahan tersimpan.

## 4. Aturan keamanan

Implementasi mengikuti aturan berikut:

1.  **Super Admin bypass** --- role `super-admin` memiliki jalur bypass
    permission secara eksplisit.
2.  **Fail closed** --- jika pemeriksaan akses gagal karena masalah
    sistem atau database, akses tidak diberikan.
3.  **Service-level authorization** --- operasi sensitif tetap memeriksa
    hak akses di service, bukan hanya mengandalkan middleware route.
4.  **Anti-escalation** --- pengguna tidak boleh memberikan role atau
    permission yang melampaui kewenangannya.
5.  **System role protection** --- role sistem tidak boleh diubah atau
    dihapus melalui operasi pengelolaan role biasa.
6.  **Super Admin protection** --- operasi yang dapat menghilangkan
    Super Admin terakhir harus dicegah.
7.  **Transaction locking** --- perubahan yang berpotensi menghapus
    Super Admin terakhir menggunakan transaksi dan penguncian untuk
    menghindari race condition.
8.  **Database trigger** --- trigger yang sudah tersedia menjadi lapisan
    perlindungan tambahan untuk perubahan role sistem.

Middleware harus membedakan kegagalan otorisasi dan kegagalan internal:

-   Permission tidak mencukupi: respons `403 Forbidden`.
-   Kesalahan database atau sistem saat memeriksa akses: respons
    `500 Internal Server Error`, bukan `403`.

## 5. Integrasi route

Route sementara yang disiapkan untuk integrasi:

-   `/admin/dashboard`
-   `/admin/roles`

Middleware access dipasang setelah middleware session, sehingga
identitas pengguna sudah tersedia sebelum pemeriksaan RBAC dilakukan.

Route yang membutuhkan permission menggunakan middleware
`RequirePermission`.

## 6. Permission

Implementasi awal mendefinisikan 17 permission inti yang harus
dicocokkan dengan seed permission database:

``` text
dashboard.view
posts.view
posts.create
posts.edit
posts.edit_own
posts.publish
posts.delete
posts.restore
pages.manage
media.upload
comments.moderate
users.manage
roles.manage
plugins.manage
themes.manage
settings.manage
audit.view
```

Database Phase 2 memiliki 41 permission seed. Daftar permission dalam
kode merupakan subset inti, sehingga perlu dipastikan semua key yang
dirujuk kode memang tersedia di tabel `permissions`.

Jalankan pemeriksaan berikut:

``` bash
psql "$DATABASE_URL" -c "select k from unnest(array['dashboard.view','posts.view','posts.create','posts.edit','posts.edit_own','posts.publish','posts.delete','posts.restore','pages.manage','media.upload','comments.moderate','users.manage','roles.manage','plugins.manage','themes.manage','settings.manage','audit.view']) k where k not in (select key from permissions);"
```

**Hasil yang diharapkan:** tidak ada baris yang dikembalikan.

## 7. Unit test yang disiapkan

Daftar skenario test:

-   `TestAccessAndRequire`
-   `TestSystemRoleProtection`
-   `TestCustomRoleCeiling`
-   `TestRoleAssignmentRules`
-   `TestDeleteRoleInUse`

Pengujian menggunakan fake store agar aturan service dapat diuji tanpa
bergantung pada database sungguhan.

Perlu diperhatikan bahwa asumsi tipe dan method SQLC pada `store_pg.go`
harus diverifikasi terhadap kode hasil generate di repository.

## 8. Langkah validasi di Termux

Jalankan perintah berikut dari direktori repository NusaCMS:

### Format kode

``` bash
gofmt -l .
```

Jika ada file Go yang belum terformat, format file terkait atau
jalankan:

``` bash
gofmt -w .
```

### Build seluruh package

``` bash
go build ./...
```

### Jalankan test RBAC dan middleware

``` bash
go test ./internal/rbac/... ./internal/middleware/...
```

### Validasi permission database

Jalankan query pada bagian Permission di atas. Pastikan hasilnya kosong.

### Pemeriksaan akhir

``` bash
git status
```

Sebelum menyatakan Phase 4 selesai, pastikan seluruh pemeriksaan
berhasil dan tidak ada file rahasia atau backup database yang ikut masuk
ke Git.

## 9. Cakupan yang belum termasuk Phase 4

Pekerjaan berikut dapat dilanjutkan pada fase berikutnya:

-   UI admin untuk mengelola role dan permission.
-   Audit log untuk mencatat perubahan role dan permission.
-   Mekanisme invalidasi cache permission lintas-request jika kelak
    cache ditambahkan.

Rencana fase terkait:

-   UI pengelolaan admin: Phase 5.
-   Audit log: Phase 12.
-   Cache dan invalidasi permission: Phase 14.

## 10. Kriteria penyelesaian Phase 4

Phase 4 dapat dinyatakan selesai setelah:

-   [ ] Seluruh file RBAC terintegrasi ke aplikasi.
-   [ ] `gofmt -l .` tidak menunjukkan file yang belum terformat.
-   [ ] `go build ./...` berhasil.
-   [ ] Unit test RBAC dan middleware berhasil.
-   [ ] Semua permission yang dirujuk kode tersedia di database.
-   [ ] Aturan perlindungan role sistem dan Super Admin telah diuji.
-   [ ] Tidak ada file `.env`, kredensial, atau backup database yang
    ikut di-commit.

------------------------------------------------------------------------

**Ringkasan:** Phase 4 menyiapkan fondasi otorisasi NusaCMS berbasis
role dan permission, termasuk perlindungan role sistem, pencegahan
privilege escalation, dan pemeriksaan akses pada middleware maupun
service. Statusnya tetap **menunggu validasi** sampai semua kriteria
penyelesaian di atas terpenuhi.
