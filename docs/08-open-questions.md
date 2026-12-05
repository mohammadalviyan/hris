# 08 — Pertanyaan terbuka

| # | Pertanyaan | Memblokir | Status |
| --- | --- | --- | --- |
| 1 | Link wireframe dan design system dari Claude Design | HRIS-006 (token), layar P0 | Selesai 5 Des 2026: link di `07-ui-screens.md`, token di `design/tokens.json` |
| 2 | Tarif BPJS Ketenagakerjaan (JHT, JKK, JKM, JP) dan batas upah JP tahun berjalan dari sumber resmi | HRIS-023 seed final | Belum terverifikasi (situs BPJS TK maintenance saat riset) |
| 3 | Detail PPh 21: komponen bruto (premi yang dibayar perusahaan), perlakuan karyawan keluar tengah tahun, kelebihan potong Desember | HRIS-024 golden test | Perlu konsultan pajak |
| 4 | Golden test: siapa konsultan/praktisi payroll yang memverifikasi angka | Gate 1 | Belum ada |
| 5 | Vendor face recognition dengan data center Indonesia, atau model sendiri (cek lisensi komersial); ambang skor dan metode liveness di browser | HRIS-015 implementasi nyata (fake adapter tidak terblokir) | Belum dipilih |
| 6 | Durasi jenis cuti khusus sesuai regulasi terbaru | HRIS-019 seed | Perlu verifikasi |
| 7 | Metode prorata default (hari kerja vs hari kalender) dan apakah potongan absensi diaktifkan | HRIS-024 | Asumsi: hari kerja, potongan absensi nonaktif |
| 8 | Provider cloud region Jakarta (AWS/GCP/lokal) dan KMS | HRIS-033 | Belum dipilih |
| 9 | Nama produk dan domain | Branding, email | Belum |
| 10 | Cakupan enkripsi gaji: hanya `salary_assignments`/`salary_assignment_items`, atau juga nominal di `payroll_run_items` dan `payroll_item_lines`? | HRIS-008, HRIS-026 | Belum |
| 11 | HR Admin tidak melihat nominal gaji, tapi langkah 4 K03 (Gaji) ada di form HR. Siapa yang mengisi gaji karyawan baru? | HRIS-011 | Belum |
| 12 | Status kehadiran belum seragam: enum `attendance_records.status`, daftar status di 06, dan kode H/T/C/S/A/L di T03 (sakit dan dinas luar tidak ada di enum) | HRIS-016, HRIS-018 | Belum |
| 13 | Keunikan payroll run: "satu run per entitas per periode per jenis" vs beberapa run `supplementary` atau `thr` dalam satu periode | HRIS-026 | Belum |
| 14 | Approval tingkat 2 "HR": siapa approver-nya (semua HR Admin dalam scope, siapa pun yang pertama memutuskan?) | HRIS-020 | Belum |
| 15 | Mode pembulatan per komponen (half-up atau ke bawah) | HRIS-024 | Belum, perlu konsultan |
| 16 | Provider email produksi dan tujuan exporter OpenTelemetry yang datanya tetap di Indonesia | HRIS-033 (dev: mailpit, OTel ke stdout) | Belum |

## Keputusan 5 Des 2026

| Topik | Keputusan | Dicatat di |
| --- | --- | --- |
| Path modul Go | `github.com/mohammadalviyan/hris/backend` | 02, tasks HRIS-001 |
| Commit awal | HRIS-001 membuat commit awal dan push ke `origin master` | tasks HRIS-001 |
| Versi toolchain | Rilis stabil terbaru, dikunci, dicek `make audit` (govulncheck, pnpm audit) | 02, tasks HRIS-001 |
| Resolusi tenant | Subdomain `{slug}.<domain>`, dev `{slug}.localhost`; tanpa bypass RLS | 02, 04, 09 |
| Tabel global | Tabel platform tanpa `tenant_id`/RLS, hanya-baca bagi app; data tenant di tabel terpisah (`company_holidays`) | 02, 03 |
| Tenant + Super Admin pertama | CLI `hrisctl tenant create`; Super Admin pertama boleh tanpa data karyawan | 01, 02, 03, 06 |
| Atasan dan scope | Atasan diturunkan dari relasi atasan; tanpa scope = tanpa data area kerja; Super Admin semua | 01, 03, 06, tasks HRIS-005 |
| Design system | Pakai token Claude Design yang sudah ada; bagian yang belum tercakup memakai default shadcn | 07, design/, tasks HRIS-006 |
| Pemilih entitas/cabang | Disimpan di `localStorage` per pengguna | 07, 09, tasks HRIS-006 |
| 2FA dan password | Setup wajib saat login pertama, 10 kode pemulihan, password 12–128 karakter, sesi absolut 7 hari | 03, 04, 06, 09 |
| Spesifikasi UI | Disalin ke `09-ui-spec.md`, ditambah A01/A02 | 09 |
