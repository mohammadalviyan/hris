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

Diisi setelah HRIS-001 (scaffold). Sumber kebenaran: `Makefile` di root dan profil dari `/bekal:project-profile`.
