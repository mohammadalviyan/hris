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
| Face recognition | Adapter interface `facematch.Provider`; implementasi vendor ditentukan kemudian (lihat 08-open-questions) | Bisa ganti vendor tanpa mengubah modul absensi |
| Observability | `log/slog` JSON + OpenTelemetry | Telusur request dan job |
| Lokal | docker compose: postgres, minio, mailpit | Satu perintah untuk menyalakan dependensi |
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

Aturan dependensi antar modul: modul memanggil modul lain lewat interface service, tidak membaca tabel modul lain secara langsung. `payroll/engine` adalah paket murni (tanpa DB, tanpa waktu sistem) agar bisa diuji dengan golden test.

## Multi-tenant

- Shared database, shared schema. Setiap tabel bisnis punya `tenant_id uuid not null`.
- **Tabel platform** (tanpa `tenant_id`, tanpa RLS, hanya-baca bagi role aplikasi): `tenants`, semua `rule_*`, dan `holidays` (libur nasional & cuti bersama). Data ini dikelola lewat migrasi/seed atau `hrisctl`, bukan dari aplikasi tenant. Data milik tenant yang mirip (libur perusahaan, override aturan bila nanti diizinkan) masuk tabel terpisah yang ber-`tenant_id` + RLS, mis. `company_holidays`.
- **Resolusi tenant dari subdomain.** Setiap tenant diakses di `{slug}.<domain>` (dev: `{slug}.localhost`; browser mengarahkan `*.localhost` ke mesin lokal). Middleware membaca `Host`, mencari `tenants.slug` (tabel platform), lalu memakai `tenant_id` itu untuk `SET LOCAL app.tenant_id` sebelum query lain, termasuk login. Karena tenant sudah diketahui sebelum login, pencarian user dan sesi tetap berjalan di bawah RLS; tidak ada jalur yang mem-bypass RLS. Subdomain tidak dikenal → 404. Cookie sesi tanpa atribut `Domain`, jadi terikat ke satu subdomain. SPA dan API satu origin (`/api/v1`; di dev lewat proxy Vite).
- **Role database:** `hris_owner` pemilik skema, dipakai migrasi dan `hrisctl`; `hris_app` dipakai `api` dan `worker`, bukan owner, tanpa `BYPASSRLS`, hanya `SELECT` pada tabel platform.
- Row Level Security aktif di semua tabel bisnis: policy `tenant_id = current_setting('app.tenant_id')::uuid`.
- Setiap request membuka transaksi dan `SET LOCAL app.tenant_id`, `app.user_id`. Role DB aplikasi bukan owner tabel (agar RLS tidak di-bypass).
- Lingkup data per pengguna (entitas/cabang/departemen) ditegakkan di service layer + filter query.
- Test wajib: data tenant A tidak terlihat dari sesi tenant B di setiap repository.

## Operator platform

Tidak ada konsol operator atau signup mandiri di MVP. Tenant baru dibuat dengan CLI:

```sh
hrisctl tenant create --slug nusantara --name "PT Nusantara Teknologi" --admin-email admin@nusantara.test
```

Perintah itu membuat baris `tenants`, peran bawaan, dan pengguna Super Admin pertama (tanpa `employee_id`), lalu mengirim email undangan untuk mengatur password. 2FA wajib diaktifkan saat Super Admin pertama kali masuk.

## Keamanan dan privasi

- Enkripsi field sensitif (NIK, NPWP, nomor rekening, gaji di `salary_assignments`, embedding wajah) dengan envelope encryption (kunci data per tenant, kunci master di KMS).
- Masking di response API; endpoint `POST .../reveal` untuk peran berhak, tercatat di audit.
- Audit log append-only untuk semua perubahan data karyawan, gaji, rekening, payroll run, peran.
- Consent tercatat (jenis, versi teks, waktu) — wajib sebelum pendaftaran wajah.
- Rate limit login; kunci akun setelah 5 gagal.

## Hosting

Region Jakarta (AWS ap-southeast-3, GCP asia-southeast2, atau cloud lokal). Kontainer untuk `api` dan `worker`, PostgreSQL managed, object storage di region yang sama, backup harian dengan retensi ditentukan.

## Performa

- Payroll run 2.000 karyawan selesai dalam hitungan menit di worker.
- Clock-in pagi: lonjakan serentak; endpoint clock-in tidak melakukan kerja berat sinkron selain verifikasi wajah.
