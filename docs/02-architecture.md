# 02 — Arsitektur

## Tech stack

| Lapisan | Pilihan | Alasan |
| --- | --- | --- |
| Kontrak API | OpenAPI 3.1 di `backend/api/openapi.yaml` → oapi-codegen (Go, strict server) + openapi-typescript / openapi-fetch (TS) | Kedua sisi dibangun dari spesifikasi yang sama |
| Backend | Go (versi stabil terbaru), modular monolith, router chi; modul `github.com/mohammadalviyan/hris/backend` | Satu deploy, batas modul jelas |
| Database | PostgreSQL; sqlc; migrasi goose | Query bertipe, RLS untuk multi-tenant |
| Job | River (antrean di PostgreSQL) | Payroll run, PDF slip, email, akrual cuti tanpa infra tambahan |
| Uang | `int64` rupiah penuh atau `shopspring/decimal` | Tidak pernah float |
| Frontend | React + TypeScript + Vite (SPA), pnpm | Aplikasi di balik login, tidak butuh SSR |
| Routing & data FE | TanStack Router, TanStack Query, TanStack Table | HRIS penuh tabel dan filter |
| Form FE | React Hook Form + Zod | Validasi di klien selaras dengan kontrak |
| UI kit | shadcn/ui + Tailwind; token dari design system Claude Design | Komponen ada di repo, mudah diubah agent |
| Auth | Session cookie httpOnly + CSRF token; TOTP 2FA untuk admin | Sederhana dan aman untuk SPA satu domain |
| File | S3-compatible object storage di region Indonesia | Dokumen karyawan, foto verifikasi, PDF slip |
| PDF | Template HTML → PDF (mis. Gotenberg) di worker | Slip dan 1721-A1 |
| Face recognition | Adapter interface `facematch.Provider` (`internal/facematch`: Enroll tiga pose → templat, Verify dengan liveness, Delete salinan di vendor) dipilih lewat `FACEMATCH_PROVIDER`. Kosong = pendaftaran wajah nonaktif (503). `fake` (perbandingan hash rata-rata gambar, tanpa model) hanya untuk dev dan test: konfigurasi ditolak dan API tidak mau start bila `APP_ENV` bukan `development`. Implementasi vendor ditentukan kemudian (08 #5); vendor wajib memproses dan menyimpan data di Indonesia | Bisa ganti vendor tanpa mengubah modul absensi |
| Observability | `log/slog` JSON ke stdout (selalu aktif, tanpa PII: hanya id). OpenTelemetry di belakang flag `OTEL_ENABLED`, default `false`: tanpa exporter, tanpa collector atau backend di docker compose. Backend telemetri diputuskan nanti, datanya wajib di Indonesia (08 #16) | Telusur request dan job tanpa membebani laptop dev |
| Email | Interface `mailer.Sender` di belakang flag `EMAIL_ENABLED`, default `false`: adapter `log` tidak mengirim apa pun; di `development` (`APP_ENV=development`; tanpa `APP_ENV` dianggap `production`) penerima, subjek, dan tautan ditulis ke log. Dengan flag aktif, adapter SMTP mengirim ke `SMTP_ADDR` (dev: mailpit `localhost:1025`) dari `EMAIL_FROM`. Isi email tanpa data sensitif (tanpa nominal, NIK, NPWP, rekening, lampiran slip). Provider produksi ditunda sampai ada layanan yang dilanggani (08 #8, #16) | Undangan, reset password, notifikasi slip tetap bisa dicoba tanpa provider |
| Lokal | docker compose: postgres, minio, mailpit. Mailpit (SMTP `localhost:1025`, UI `http://localhost:8025`) menangkap email dev bila `EMAIL_ENABLED=true` dengan adapter SMTP; dengan flag default tidak ada email yang sampai ke mailpit. API di `:8081` (`HTTP_ADDR`), Vite di `:5173`; perintah lengkap di bagian Perintah `CLAUDE.md` | Satu perintah (`make dev`) untuk menyalakan dependensi |
| Versi & kerentanan | Rilis stabil terbaru Go, Node LTS, pnpm, PostgreSQL saat HRIS-001; versi dikunci di `go.mod` (`toolchain`), `.nvmrc`, `packageManager`, dan tag image compose. `make audit` = `govulncheck ./...` + `pnpm audit --audit-level high`, dijalankan di CI | Dependensi minim kerentanan; versi sama di laptop dan CI |

## Struktur repo

```
backend/
  cmd/api/main.go
  cmd/worker/main.go
  cmd/hrisctl/main.go   CLI operator: buat tenant + Super Admin pertama
  api/openapi.yaml
  internal/
    platform/      config, db pool, tx helper, RLS session, logger, errors, money
    auth/          login, session, 2FA, reset password
    rbac/          matriks izin peran, aturan per operasi API, menu, filter scope data
    tenant/        tenant, entitas, pengguna, peran, scope
    org/           cabang, departemen, jabatan, grade
    employee/      data karyawan, kontrak, keluarga, dokumen, rekening, BPJS, pajak
    attendance/    jadwal, kebijakan, clock-in, wajah, geofence, rekap, koreksi
    leave/         jenis cuti, saldo, akrual, pengajuan cuti & lembur
    approval/      mesin approval generik (cuti, lembur, koreksi absen, perubahan data)
    payroll/       komponen, rule set, mesin hitung (pure), run, slip
    report/        laporan dan ekspor
    audit/         log audit
  migrations/
frontend/
  src/app, src/components, src/features/<modul>, src/api, src/lib
docs/
Makefile              target root: dev, lint, test, build, migrate, gen, audit
docker-compose.yml
```

Aturan dependensi antar modul: modul memanggil modul lain lewat interface service, tidak membaca tabel modul lain secara langsung. Pengecualian baca saja (HRIS-008): query `employee` boleh JOIN tabel referensi organisasi (entitas, cabang, departemen, jabatan, grade) dan tabel platform upah minimum untuk nama, validasi referensi, dan filter; menulisnya tetap hanya lewat modul `org`. Arah sebaliknya lewat interface: `org` dan `auth` memanggil `employee.Directory` (`org.ActiveEmployeeCounter`, `org.ChartSource`, `auth.ManagerResolver`). `payroll/engine` adalah paket murni (tanpa DB, tanpa waktu sistem) agar bisa diuji dengan golden test.

## Multi-tenant

- Shared database, shared schema. Setiap tabel bisnis punya `tenant_id uuid not null`.
- **Tabel platform** (tanpa `tenant_id`, tanpa RLS, hanya-baca bagi role aplikasi): `tenants`, semua `rule_*`, `min_wage_regions` (daftar wilayah upah minimum, kode ISO 3166-2:ID), dan `holidays` (libur nasional & cuti bersama). Data ini dikelola lewat migrasi/seed atau `hrisctl`, bukan dari aplikasi tenant. Data milik tenant yang mirip (libur perusahaan, override aturan bila nanti diizinkan) masuk tabel terpisah yang ber-`tenant_id` + RLS, mis. `company_holidays`. Profil perusahaan yang diubah tenant di S01 (nama tampilan, zona waktu bawaan) ada di `company_profiles` (satu baris per tenant, `tenant_id` + RLS); `tenants.name` dan `tenants.timezone_default` tetap nilai pendaftaran dari `hrisctl` dan menjadi cadangan selama baris profil belum ada (HRIS-007). Tidak ada fungsi `SECURITY DEFINER` atau jalur tulis lain ke `tenants`.
- **Resolusi tenant dari subdomain.** Setiap tenant diakses di `{slug}.<domain>` (dev: `{slug}.localhost`; browser mengarahkan `*.localhost` ke mesin lokal). Middleware membaca `Host`, mencari `tenants.slug` (tabel platform), lalu memakai `tenant_id` itu untuk `SET LOCAL app.tenant_id` sebelum query lain, termasuk login. Karena tenant sudah diketahui sebelum login, pencarian user dan sesi tetap berjalan di bawah RLS; tidak ada jalur yang mem-bypass RLS. Subdomain tidak dikenal atau tenant berstatus `suspended` → 404 problem+json. Cookie sesi tanpa atribut `Domain`, jadi terikat ke satu subdomain. SPA dan API satu origin (`/api/v1`; di dev lewat proxy Vite).
- **Role database:** `hris_owner` pemilik skema, dipakai migrasi dan `hrisctl`; `hris_app` dipakai `api` dan `worker`, bukan owner, tanpa `BYPASSRLS`, hanya `SELECT` pada tabel platform.
- Row Level Security aktif dan `FORCE` di semua tabel bisnis: policy `tenant_isolation` dengan `tenant_id = app_tenant_id()` (fungsi yang membaca `app.tenant_id`; tanpa setting hasilnya NULL sehingga tidak ada baris yang cocok dan insert ditolak). Relasi antar tabel tenant memakai FK komposit `(tenant_id, parent_id)` agar baris tidak bisa menunjuk induk milik tenant lain.
- Helper `platform.InTenantTx` membuka transaksi dan menjalankan `set_config('app.tenant_id' / 'app.user_id', ..., true)` sebagai statement pertama; middleware `tenant.Middleware` menaruh tenant hasil resolusi `Host` di context request.
- Test invariant (`backend/migrations/rls_test.go`) berjalan sebagai `hris_app` di Postgres nyata dan gagal bila ada tabel ber-`tenant_id` yang belum diuji atau tanpa RLS.
- Test integrasi memakai database sendiri, `hris_test`, dengan role dan grant yang sama (`hris_owner` pemilik, `hris_app` tanpa `BYPASSRLS`), tidak pernah database dev `hris`: test membuat tenant tanpa menghapusnya (audit log append-only) dan menerapkan migrasi lewat goose. `backend/dev/postgres-init.sh` membuat kedua database (idempoten; dijalankan docker compose untuk volume baru, `make test-db` untuk volume lama, dan CI); `dbtest.Open` dan `make test-db` menolak URL test yang menunjuk database `DATABASE_URL`.
- Setiap request membuka transaksi dan `SET LOCAL app.tenant_id`, `app.user_id`. Role DB aplikasi bukan owner tabel (agar RLS tidak di-bypass).
- Lingkup data per pengguna (entitas/cabang/departemen) ditegakkan di service layer + filter query: service mengambil `rbac.SubjectFrom(ctx).Filter(<izin>)` lalu memasang predikatnya (`Filter.SQL`, atau predikat yang sama dengan `sqlc.arg` di query sqlc) ke WHERE; untuk satu baris yang sudah dimuat dipakai `Filter.Allows`. Objek milik satu entitas (payroll run, komponen gaji) memakai `Filter.CoversEntity` atau `Filter.EntitySQL`: hanya Super Admin dan scope entitas yang mencakupnya. Aturan jangkauan di [06-modules.md](06-modules.md#rbac).
- Otorisasi (HRIS-005, `internal/rbac`): rantai `/api/` adalah resolusi tenant → pencocokan operasi OpenAPI → sesi → CSRF → otorisasi, sebelum validasi request. Setiap operasi kontrak punya satu aturan di `internal/rbac/operations.go` (publik, sesi menunggu 2FA, sesi penuh, atau izin dari matriks); operasi tanpa aturan ditolak 403 dan test gagal bila ada operasi kontrak tanpa aturan. Status atasan dan atasan pengguna sendiri diturunkan lewat `auth.ManagerResolver` → `rbac.Reporting` (`IsManager`, `ReportsTo`; implementasi kosong sampai `employee_jobs` ada di HRIS-008).
- Test wajib: data tenant A tidak terlihat dari sesi tenant B di setiap repository.

## Operator platform

Tidak ada konsol operator atau signup mandiri di MVP. Tenant baru dibuat dengan CLI:

```sh
hrisctl tenant create --slug nusantara --name "PT Nusantara Teknologi" --admin-email admin@nusantara.test
```

Perintah itu membuat, dalam satu transaksi, baris `tenants`, kunci data tenant pertama (`tenant_keys`), peran bawaan, dan pengguna Super Admin pertama (tanpa `employee_id`, status `invited`), lalu mengirim email undangan untuk mengatur password. Selama `EMAIL_ENABLED` nonaktif, tautan undangan dicetak ke terminal. 2FA wajib diaktifkan saat Super Admin pertama kali masuk.

- Tautan undangan: `{TENANT_BASE_URL dengan subdomain}/undangan#token=...`, berlaku 7 hari, sekali pakai. Token di fragment agar tidak tercatat di log server atau proxy; database hanya menyimpan SHA-256 token di `user_tokens` (tabel yang sama dipakai tautan reset password di HRIS-004).
- Slug yang sudah dipakai ditolak tanpa perubahan apa pun (exit code 3); slug cadangan platform (`www`, `api`, `app`, `admin`, dll.) ditolak sebagai input tidak valid.
- Dev: `sh backend/dev/seed.sh` membuat tenant `nusantara` lewat `hrisctl` (aman dijalankan ulang).
- Libur nasional dan cuti bersama: `hrisctl holidays import --file backend/seed/holidays/2027.csv` (CSV atau JSON, satu baris per tanggal dan jenis, wajib kolom `source`). Idempoten; `--replace` menghapus libur tahun yang sama yang tidak ada di file (untuk SKB revisi). `seed.sh` mengimpor semua file di `backend/seed/holidays`; di produksi operator menjalankannya setiap SKB tahun baru terbit (lihat `backend/seed/holidays/README.md`).

## Keamanan dan privasi

- Enkripsi field sensitif (NIK, NPWP, nomor rekening, embedding wajah, isi draf form karyawan `employee_drafts.payload`, baris impor CSV `employee_import_rows.cells`, gaji di `salary_assignments` dan `salary_assignment_items`, serta nominal payroll per karyawan di `payroll_run_items`, `payroll_item_lines.amount`, dan `calc_trace`) dengan envelope encryption (kunci data per tenant, kunci master di KMS). Total per run di `payroll_runs` disimpan plaintext agar daftar dan ringkasan run tidak perlu dekripsi massal; agregasi nominal per karyawan untuk laporan dihitung di worker setelah dekripsi. PDF slip dan 1721-A1 di object storage memakai enkripsi server-side. Daftar kolom 🔒 lengkap: [03-data-model.md](03-data-model.md).
- Implementasi enkripsi field (`internal/fieldcrypt`): kunci akar 256-bit acak per tenant per versi di `tenant_keys`, dibungkus kunci master (dev: `FIELD_ENCRYPTION_MASTER_KEY` lokal; produksi: KMS di region Indonesia). Dari kunci akar, HKDF menurunkan kunci AES-256-GCM untuk nilai dan kunci HMAC-SHA256 untuk blind index. Tenant id dan nama kolom diikat sebagai additional data, jadi ciphertext yang disalin ke tenant atau kolom lain gagal didekripsi. Kolom terenkripsi yang harus unik atau dicari dengan kesamaan diberi kolom `<kolom>_bidx` + unique index (contoh: `entities.npwp_bidx`). Kunci yang sudah dibuka di-cache per proses; dekripsi 42.000 nilai (run 2.000 karyawan) sekitar 5 ms.
- Masking di response API; endpoint `POST .../reveal` untuk peran berhak, tercatat di audit.
- File karyawan (`internal/storage`): API tidak pernah meneruskan isi file. Browser mengunggah dan mengunduh langsung ke object storage S3-compatible dengan URL presigned (AWS Signature V4 di query string; PUT 15 menit dengan ukuran dan content type ditandatangani, GET 5 menit dengan `Content-Disposition: attachment`). Server hanya menandatangani URL, memeriksa objek ada (HEAD), dan mencatat kunci objek. Konfigurasi `S3_ENDPOINT`, `S3_PUBLIC_ENDPOINT`, `S3_REGION` (default `ap-southeast-3`), `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`; tanpa `S3_ENDPOINT` unggahan nonaktif (503). Dev memakai MinIO dari docker compose dan API membuat bucket saat start. Kunci objek: `tenants/{tenant}/employees/{employee}/{purpose}/{uuid}.{ext}`. Objek yang dokumennya dihapus belum dibersihkan (tindak lanjut).
- Audit log append-only untuk semua perubahan data karyawan, gaji, rekening, payroll run, peran. `hris_app` hanya punya SELECT/INSERT dan trigger menolak UPDATE/DELETE/TRUNCATE untuk semua role; pelaku tercatat diambil dari sesi transaksi (`app.user_id`), tidak bisa dipalsukan aplikasi. Batas: owner skema bisa melepas trigger lewat DDL, jadi kredensial `hris_owner` di produksi hanya dipakai pipeline migrasi dan `hrisctl`.
- Consent tercatat (jenis, versi teks, waktu, IP, user agent), wajib sebelum pendaftaran wajah (HRIS-015). Teks persetujuan disimpan di kode (`internal/attendance/consenttext`, satu file Markdown per versi, sekarang `biometric-v1`); versi yang dikirim klien harus versi yang berlaku. Foto pendaftaran hanya ada di memori selama permintaan dan tidak pernah disimpan, dicatat di log, atau masuk audit; yang disimpan hanya templat dari provider, dienkripsi fieldcrypt dengan nama field terikat ke id karyawan (`face_enrollments.embedding:<employee_id>`). Mencabut consent menghapus templat (hard delete) dalam transaksi yang sama, lalu meminta provider menghapus salinannya.
- Rate limit login; kunci akun setelah 5 gagal. HRIS-004 menerapkan kunci akun; rate limit per IP belum ada (08 #17).

## Hosting

Region Jakarta (AWS ap-southeast-3, GCP asia-southeast2, atau cloud lokal). Kontainer untuk `api` dan `worker`, PostgreSQL managed, object storage di region yang sama, backup harian dengan retensi ditentukan.

## Performa

- Payroll run 2.000 karyawan selesai dalam hitungan menit di worker.
- Clock-in pagi: lonjakan serentak; endpoint clock-in tidak melakukan kerja berat sinkron selain verifikasi wajah.
