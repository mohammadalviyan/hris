# HRIS — panduan untuk Claude Code

SaaS HRIS untuk perusahaan perkantoran di Indonesia (> 200 karyawan, multi-entitas, multi-cabang).
Satu repo berisi backend (Go) dan frontend (React + TypeScript). Semua keputusan produk ada di `docs/`.
Baca `docs/README.md` dulu sebelum mengerjakan tugas apa pun.

## Struktur repo

```
backend/    Go: API HTTP, worker job, migrasi, kontrak OpenAPI (backend/api/openapi.yaml)
frontend/   React + TypeScript + Vite (SPA), client API hasil generate dari OpenAPI
docs/       requirement, arsitektur, data model, aturan payroll, antrean tugas (docs/tasks.md)
```

## Git

- Branch utama: `master`. Jangan membuat atau memakai `main`.
- Jangan commit atau push kecuali diminta. Pesan commit dalam bahasa Inggris, format Conventional Commits (`feat(payroll): ...`).

## Workflow agent

- Plugin `bekal` dipakai untuk orkestrasi: `/bekal:orchestrate`, `/bekal:orchestrate-batch`, `/bekal:code-review`, `/bekal:project-profile`.
- Antrean tugas ada di `docs/tasks.md` (id `HRIS-NNN`, dependensi, acceptance criteria). Kerjakan sesuai urutan dependensi.
- Kontrak dulu: setiap perubahan API diawali dengan mengubah `backend/api/openapi.yaml`, lalu codegen untuk kedua sisi. Setiap perubahan tabel diawali migrasi.
- Bila sebuah tugas bertentangan dengan `docs/`, berhenti dan tanyakan. Bila keputusan baru diambil, perbarui dokumen yang relevan di `docs/` dalam perubahan yang sama.

## Aturan yang tidak boleh dilanggar

1. **Uang tidak pernah float.** Simpan dan hitung rupiah sebagai `int64` (rupiah penuh) atau `shopspring/decimal`; pembulatan hanya di titik yang ditulis di `docs/05-payroll-rules.md`.
2. **Isolasi tenant di database.** Setiap tabel bisnis punya `tenant_id` dan Row Level Security PostgreSQL. Query tidak boleh mengandalkan filter manual saja. Pengecualian hanya tabel platform hanya-baca (`tenants`, `rule_*`, `holidays`); tenant ditentukan dari subdomain, tidak ada jalur yang mem-bypass RLS (lihat `docs/02-architecture.md`).
3. **Aturan regulasi bertanggal berlaku.** Tarif TER, PTKP, BPJS, pengali lembur, UMK disimpan di tabel `rule_*` dengan `effective_from`, tidak di-hardcode di kode.
4. **Payroll yang sudah dikunci tidak berubah.** Koreksi lewat run susulan.
5. **Data sensitif.** NIK, NPWP, rekening, gaji, embedding wajah dienkripsi at-rest dan di-mask di API kecuali peran berhak meminta `reveal` (tercatat di audit log).
6. **Semua data di Indonesia.** Jangan menambah layanan pihak ketiga yang menyimpan data karyawan di luar Indonesia.
7. **Perubahan logika payroll wajib lolos golden test** di `backend/internal/payroll/testdata/`.

## Konvensi kode

- Backend: modular monolith, satu paket per modul di `backend/internal/<modul>` (handler → service → store). sqlc untuk query, goose untuk migrasi, River untuk job.
- Frontend: fitur per folder `frontend/src/features/<modul>`; TanStack Router/Query/Table, React Hook Form + Zod, shadcn/ui + Tailwind.
- Teks UI dalam Bahasa Indonesia, sentence case; identifier kode dalam bahasa Inggris.
- Setiap halaman, tabel, form punya state loading, kosong, error (lihat `docs/07-ui-screens.md`).

## Perintah

Sumber kebenaran: `Makefile` di root (`make help` untuk daftar lengkap) dan profil dari `/bekal:project-profile`.
Sekali di awal: `cp .env.example .env` (tanpa `.env`, Makefile memakai `.env.example`).

| Perintah | Isi |
| --- | --- |
| `make dev` | `make up` + `make migrate` + install frontend, lalu API (`:8081`; `:8080` dipakai nginx lokal) dan Vite (`:5173`, tenant di `http://{slug}.localhost:5173`) |
| `make up` / `make down` / `make reset-db` | Dependensi docker compose (postgres, minio, mailpit); `reset-db` menghapus volume |
| `make run-api` / `make run-worker` | Jalankan satu binary saja |
| `make lint` | Backend: `gofmt -l`, `golangci-lint run`, `go build`. Frontend: `pnpm lint`, `typecheck`, `format:check` |
| `make test` | Backend: `make test-db` lalu `go test -race ./...` (test integrasi memakai database `hris_test`, bukan `hris`). Frontend: `pnpm test` |
| `make test-db` | Buat database test `hris_test` (role dan grant sama dengan `hris`) bila belum ada; aman dijalankan ulang, tanpa `reset-db`. Menolak bila `TEST_DATABASE_*` menunjuk database `DATABASE_URL` |
| `make build` | `backend/bin/{api,worker,hrisctl}` + `pnpm build` |
| `make migrate` / `migrate-down` / `migrate-status` | goose di `backend/migrations` dengan `DATABASE_OWNER_URL` (role `hris_owner`) |
| `make migration name=create_x` | Buat file migrasi SQL baru (urutan berurutan, bukan timestamp) |
| `make seed` | `make migrate` lalu buat tenant dev `nusantara` (`http://nusantara.localhost:5173`); aman dijalankan ulang |
| `make gen` | `go generate ./...` + `pnpm gen:api` |
| `make audit` | `govulncheck ./...` + `pnpm audit --audit-level high`; wajib bersih |

Satu paket atau satu test: `cd backend && go test -race ./internal/platform/...` atau `go test -run TestInTx ./internal/platform/`.

Role database: `api` dan `worker` memakai `DATABASE_URL` (`hris_app`, bukan owner, tanpa `BYPASSRLS`); migrasi dan `hrisctl` memakai `DATABASE_OWNER_URL` (`hris_owner`). Di dev, `hris_app` dibuat oleh `backend/dev/postgres-init.sh` saat volume postgres pertama kali dibuat.

Tenant dev: `make seed` (atau `sh backend/dev/seed.sh` setelah `make migrate`) membuat tenant `nusantara` lewat `hrisctl tenant create` dan mencetak tautan undangan Super Admin; aman dijalankan ulang. Fitur menu Saya (clock-in, pendaftaran wajah) butuh akun yang tertaut ke karyawan: buat karyawan beremail `admin@nusantara.test` di aplikasi, lalu `cd backend && go run ./cmd/hrisctl user link-employee --slug nusantara --email admin@nusantara.test`, lalu muat ulang halaman. Test integrasi butuh `TEST_DATABASE_URL` (`hris_app`) dan `TEST_DATABASE_OWNER_URL` (`hris_owner`, untuk fixture tenant), keduanya ke database `hris_test` di container postgres yang sama, tidak pernah ke database dev `hris`: test meninggalkan tenant `test-*` dan menerapkan migrasi sendiri lewat goose sebelum berjalan. `backend/dev/postgres-init.sh` membuat `hris_test` untuk volume baru, `make test-db` untuk volume lama; `dbtest.Open` gagal bila URL test sama dengan `DATABASE_URL`. `.env` lama yang masih menunjuk `hris` harus disalin ulang dari `.env.example`. Sisa tenant test di database dev (sebelum `hris_test` ada) dihapus sekali jalan dengan `sh backend/dev/purge-test-tenants.sh` (dry run, hanya slug `test-<12 hex>`), lalu `--yes` untuk menghapus. sqlc (`backend/sqlc.yaml`, query di `internal/<modul>/queries`) dijalankan oleh `make gen`.

Versi alat (dikunci, dicek 5 Des 2026; ubah semua tempat sekaligus):

| Alat | Versi | Dikunci di |
| --- | --- | --- |
| Go | 1.27.4 | `backend/go.mod` (`toolchain go1.27.4`, `go 1.27.0`) |
| golangci-lint | v2.15.0 | `Makefile` (`GOLANGCI_LINT_VERSION`, binary lokal via Homebrew), `.github/workflows/ci.yml` |
| govulncheck | v1.10.0 | `Makefile` (`go run ...@v1.10.0`), `ci.yml` |
| goose | v3.30.2 | `Makefile` (`go run ...@v3.30.2`) |
| chi / pgx | v5.5.0 / v5.13.0 | `backend/go.mod` |
| PostgreSQL | 19.0 (`postgres:19.0-alpine`) | `docker-compose.yml`, `ci.yml` |
| MinIO | `pgsty/minio:RELEASE.2026-08-04T00-00-00Z` | `docker-compose.yml` (image resmi MinIO tidak lagi dirilis) |
| Mailpit | v1.34.1 | `docker-compose.yml` |
| Node, pnpm | lihat `frontend/.nvmrc` dan `packageManager` di `frontend/package.json` | frontend |
