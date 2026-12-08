# Antrean tugas HRIS

Sumber antrean untuk `/bekal:orchestrate` dan `/bekal:orchestrate-batch`. Setiap tugas punya id, milestone, prioritas (urutan dalam file), dependensi, area, dan acceptance criteria (AC) yang bisa dicek terhadap kode. Tugas yang menyentuh API dimulai dari kontrak di `backend/api/openapi.yaml`.

Milestone: **M0** fondasi · **M1** core HR · **M2** kehadiran · **M3** cuti & lembur · **M4** payroll · **M5** dashboard, laporan, admin, hardening.

---

## M0 — Fondasi

### HRIS-001 Scaffold monorepo
- Bergantung pada: —
- Area: root, backend, frontend
- Deskripsi: Buat struktur sesuai `docs/02-architecture.md`. Backend: `go.mod` (modul `github.com/mohammadalviyan/hris/backend`), `cmd/api`, `cmd/worker`, paket `internal/platform` (config dari env, logger slog, db pool pgx, helper transaksi). Frontend: Vite + React + TS + Tailwind + shadcn/ui + TanStack Router/Query, pnpm. Root: `Makefile` (`dev`, `lint`, `test`, `build`, `migrate`, `gen`, `audit`), `docker-compose.yml` (postgres, minio, mailpit), `.gitignore`, `.editorconfig`, CI GitHub Actions (lint + test + audit kedua sisi) di branch `master`. Versi: rilis stabil terbaru Go, Node LTS, pnpm, PostgreSQL, dikunci sesuai `02-architecture.md`; upgrade toolchain di laptop bila perlu. Repo belum punya commit: tugas ini membuat commit awal (docs + scaffold) dan push ke `origin master`.
- AC:
  - [ ] `make dev` menyalakan dependensi, API menjawab `GET /healthz` 200, frontend tampil di browser.
  - [ ] `make lint` dan `make test` lulus di kedua sisi (golangci-lint, eslint, tsc).
  - [ ] CI berjalan pada push/PR ke `master`.
  - [ ] `make audit` (govulncheck + `pnpm audit --audit-level high`) tanpa temuan; versi tiap alat tercatat di bagian "Perintah".
  - [ ] Bagian "Perintah" di `CLAUDE.md` diisi dengan perintah nyata.

### HRIS-002 Kontrak OpenAPI dan codegen
- Bergantung pada: HRIS-001
- Area: backend/api, backend, frontend/src/api
- Deskripsi: `openapi.yaml` awal (info, security cookie + CSRF, skema `Problem`, paginasi cursor, `Money` integer). `make gen` menjalankan oapi-codegen (strict server chi) dan openapi-typescript + openapi-fetch. Middleware: request id, recovery, problem+json, CSRF.
- AC:
  - [ ] Mengubah `openapi.yaml` lalu `make gen` memperbarui kode Go dan TS tanpa langkah manual.
  - [ ] Error validasi kembali sebagai problem+json dengan `errors[]` per field.
  - [ ] CI gagal bila hasil generate tidak sinkron dengan kontrak.

### HRIS-003 Basis data multi-tenant dan audit
- Bergantung pada: HRIS-001
- Area: backend/migrations, backend/internal/platform, backend/internal/tenant, backend/internal/audit
- Deskripsi: Migrasi `tenants` (tabel platform), `entities`, `users`, `user_recovery_codes`, `roles`, `user_roles`, `user_scopes`, `sessions`, `audit_logs`. Role DB `hris_owner` (migrasi, `hrisctl`) dan `hris_app` (non-owner, tanpa `BYPASSRLS`). RLS di semua tabel bisnis; middleware resolusi tenant dari subdomain (`{slug}.localhost` di dev) lalu set `app.tenant_id` dan `app.user_id` per transaksi. Helper enkripsi field (envelope, kunci lokal untuk dev; rancang agar kolom terenkripsi yang perlu unik bisa diberi blind index). Daftar kolom 🔒 di `03-data-model.md`, termasuk nominal payroll per karyawan; helper harus cukup cepat untuk dekripsi massal di worker (2.000 karyawan per run). CLI `hrisctl tenant create` (tenant, peran bawaan, Super Admin pertama + undangan; selama `EMAIL_ENABLED` nonaktif tautan undangan dicetak ke terminal). Seed dev tenant `nusantara` lewat `hrisctl`.
- AC:
  - [ ] Test integrasi: sesi tenant A tidak bisa membaca/menulis baris tenant B di setiap tabel (invariant).
  - [ ] Audit log append-only (UPDATE/DELETE ditolak di level DB).
  - [ ] Field terenkripsi tidak terbaca sebagai plaintext di DB.
  - [ ] Request ke subdomain tidak dikenal → 404; `hris_app` tidak bisa menulis tabel platform.
  - [ ] `hrisctl tenant create` idempoten per slug (slug yang sudah ada ditolak dengan pesan jelas).

### HRIS-004 Auth: login, sesi, 2FA, reset password (A01, A02)
- Bergantung pada: HRIS-002, HRIS-003
- Area: backend/internal/auth, frontend/src/features/auth
- AC:
  - [ ] Login benar membuat sesi cookie httpOnly; `GET /auth/me` mengembalikan pengguna, peran, scope, menu.
  - [ ] Peran admin wajib 2FA TOTP; yang belum aktif dipaksa setup (QR) sebelum masuk app shell; 10 kode pemulihan sekali pakai tampil sekali dan bisa dipakai di langkah 2FA.
  - [ ] Password 12–128 karakter, tidak sama dengan email, hash argon2id.
  - [ ] 5 gagal berturut-turut mengunci 15 menit; pesan menjelaskan cara membuka.
  - [ ] Sesi idle 8 jam, absolut 7 hari; "Ingat saya" hanya membuat cookie persisten.
  - [ ] Reset password: tautan sekali pakai, berlaku 30 menit, respons sama untuk email terdaftar/tidak, berhasil reset mengakhiri sesi lain; email lewat `mailer.Sender` di belakang flag `EMAIL_ENABLED` (default nonaktif: tautan ditulis ke log di dev); diuji dengan fake mailer in-memory.
  - [ ] Halaman A01/A02 sesuai `docs/09-ui-spec.md` dan wireframe A01, termasuk state error dan loading. Komponen bersama belum ada (HRIS-006): pakai shadcn/ui + token `docs/design/tokens.json` langsung, lalu dirapikan ke komponen bersama di HRIS-006.

### HRIS-005 RBAC dan scope
- Bergantung pada: HRIS-004
- Area: backend/internal/tenant, backend/internal/platform, frontend/src/app
- AC:
  - [ ] Middleware menolak 403 untuk endpoint di luar peran sesuai matriks `06-modules.md#rbac`.
  - [ ] Filter scope entitas/cabang/departemen diterapkan di service; tanpa scope = tanpa data area kerja; Super Admin selalu semua; test untuk setiap peran.
  - [ ] Atasan diturunkan dari `employee_jobs.manager_employee_id` aktif (bukan peran tersimpan); `GET /auth/me` mengembalikan `is_manager`. Karena `employee_jobs` baru ada di HRIS-008, sediakan interface penyedia relasi atasan dengan implementasi kosong sampai HRIS-008.
  - [ ] Frontend menyembunyikan menu dan route tanpa akses; route langsung menampilkan halaman "Tidak punya akses".

### HRIS-006 App shell dan komponen bersama
- Bergantung pada: HRIS-005
- Area: frontend/src/app, frontend/src/components
- Deskripsi: Terapkan token dari `docs/design/tokens.json` (font Plus Jakarta Sans, angka tabular) ke variabel CSS dan tema Tailwind/shadcn; `docs/design/components-reference.css` dan wireframe `HF-*` sebagai acuan visual. Bangun AppShell, DataTable, SidePanel, Form helpers, StatusBadge, StatCard, Stepper, ConfirmDialog, Toast/Banner, SensitiveValue, EmptyState, ErrorState, Skeleton. Format helper Rupiah/tanggal/jam per zona waktu.
- AC:
  - [ ] Semua komponen punya contoh state loading/empty/error.
  - [ ] Sidebar per peran, pemilih entitas/cabang di header tersimpan di `localStorage` per id pengguna; pilihan di luar scope kembali ke "Semua entitas".
  - [ ] 375 px: sidebar menjadi drawer; tidak ada scroll horizontal.
  - [ ] Uji axe pada AppShell tanpa temuan serious/critical.

## M1 — Core HR

### HRIS-007 Organisasi (O01, S01 sebagian)
- Bergantung pada: HRIS-006
- Area: backend/internal/org, frontend/src/features/org
- AC:
  - [ ] CRUD entitas (NPWP, BPJS, risiko JKK), cabang (zona waktu, koordinat, radius, wilayah upah minimum), departemen bertingkat, jabatan, grade.
  - [ ] Menghapus cabang/departemen yang masih punya karyawan aktif ditolak dengan pesan jelas.
  - [ ] Bagan organisasi dari relasi atasan, dibatasi `Filter(organization.chart)`: Super Admin semua, admin scope + tim sendiri, Atasan tim langsung, Karyawan atasan + rekan seatasan + bawahan langsung (keputusan #18).
  - [ ] Entitas dan cabang hanya untuk pemegang `organization.view`, dibatasi scope; departemen, jabatan, grade daftar referensi tenant.

### HRIS-008 API data karyawan
- Bergantung pada: HRIS-007
- Area: backend/internal/employee, migrations
- Deskripsi: Tabel karyawan sesuai `03-data-model.md` (jobs effective-dated, kontrak, keluarga, profil pajak, BPJS, rekening, dokumen via presigned URL, salary assignments). Masking + endpoint reveal dengan audit.
- AC:
  - [ ] Validasi NIK/NPWP 16 digit, email unik, nomor karyawan unik per tenant.
  - [ ] Perubahan jabatan/gaji membuat baris effective-dated baru; riwayat bisa dibaca.
  - [ ] Field sensitif ter-mask di response; reveal NIK/NPWP/rekening dan dokumen pribadi hanya Super Admin dan HR Admin (Payroll Admin dan Atasan 403, test); reveal tercatat di audit.
  - [ ] Implementasi `auth.ManagerResolver.Reporting` (`IsManager`, `ReportsTo`) dari `employee_jobs` aktif, dipasang di cmd/api.
  - [ ] Implementasi `org.ActiveEmployeeCounter` (cabang, departemen, jabatan, grade) dan `org.ChartSource` (bagan, `ChartQuery.Filter.SQL` atas jabatan aktif + filter entitas/cabang) dari `employee_jobs` aktif, dipasang di cmd/api lewat `org.WithActiveEmployeeCounter`/`org.WithChartSource`; FK komposit `employee_jobs` → `branches`/`departments`/`positions`/`grades`.
  - [ ] Gaji hanya dibaca dan ditulis Super Admin dan Payroll Admin (HR Admin 403, test); `POST /employees` tidak menerima gaji; `GET /employees?salary_status=missing` untuk peran payroll.
  - [ ] Peringatan: kontrak PKWT berakhir ≤ 30 hari, total PKWT > 5 tahun, gaji di bawah upah minimum cabang (di `POST /employees/{id}/salary`, simpan dengan alasan).

### HRIS-009 Daftar karyawan (K01)
- Bergantung pada: HRIS-008
- Area: frontend/src/features/employee
- AC:
  - [ ] Cari nama/nomor/email; filter entitas, cabang, departemen, status kerja, status; sort; paginasi 25.
  - [ ] State kosong total (ajakan tambah/impor), tidak ada hasil (hapus filter), loading skeleton, error.
  - [ ] Atasan hanya melihat tim langsung.

### HRIS-010 Detail karyawan (K02)
- Bergantung pada: HRIS-008
- Area: frontend/src/features/employee
- AC:
  - [ ] Header + tab sesuai spesifikasi UI; tab Gaji hanya untuk Super Admin dan Payroll Admin, keduanya bisa menambah gaji baru (effective-dated) dengan peringatan UMK; tab Dokumen dan tombol Tampilkan NIK/NPWP/rekening hanya untuk Super Admin dan HR Admin.
  - [ ] Peringatan di header (kontrak, wajah belum terdaftar, data wajib belum lengkap, gaji belum diatur untuk peran payroll).
  - [ ] Tab riwayat menampilkan perubahan dari audit log.

### HRIS-011 Form tambah/ubah karyawan (K03)
- Bergantung pada: HRIS-008
- Area: frontend/src/features/employee, backend/internal/employee (draf di server, `/employee-drafts`)
- AC:
  - [ ] Super Admin 4 langkah, HR Admin 3 langkah (langkah Gaji tidak dirender); bisa simpan draf, keluar tanpa simpan menawarkan simpan draf.
  - [ ] Karyawan yang disimpan HR Admin berstatus "Gaji belum diatur" dan pesan setelah simpan menyebut gaji diisi Payroll Admin.
  - [ ] Error per field saat blur + ringkasan saat simpan; tombol simpan tidak disabled.
  - [ ] Langkah 4: gaji di bawah upah minimum → peringatan, tetap bisa disimpan dengan alasan.

### HRIS-012 Impor karyawan CSV (K04)
- Bergantung pada: HRIS-008
- Area: backend/internal/employee, frontend/src/features/employee
- Backend selesai 8 Des 2026: kontrak `/employees/imports*` (template, unggah, mapping, hasil, commit 202 + polling, hapus), migrasi 00012 (`employee_imports`, `employee_import_rows`), commit di latar belakang dengan lease dan idempoten per baris; frontend K04 menyusul di sesi FE.
- AC:
  - [ ] Unggah CSV, petakan kolom, validasi per baris dengan error per sel.
  - [ ] Commit hanya baris valid; laporan hasil dapat diunduh.
  - [ ] Template CSV tersedia di layar.

### HRIS-013 Profil saya dan perubahan data (E01)
- Bergantung pada: HRIS-008, HRIS-020
- Area: backend/internal/employee, frontend/src/features/me
- AC:
  - [ ] Karyawan melihat datanya (sensitif ter-mask) dan mengajukan perubahan.
  - [ ] Perubahan diterapkan hanya setelah disetujui HR (memakai mesin approval).

## M2 — Kehadiran

### HRIS-014 Jadwal, kebijakan kehadiran, hari libur (S02, S03 sebagian)
- Bergantung pada: HRIS-007
- Area: backend/internal/attendance, frontend/src/features/settings
- Backend selesai 8 Des 2026: kontrak `/work-schedules`, `/attendance-policies`, `/branches/{id}/attendance-policy`, `/holidays`, `/company-holidays`; migrasi 00013 (`work_schedules`, `attendance_policies`, `company_holidays`, platform `holidays`); `hrisctl holidays import` dengan seed 2026 dan 2027 dari SKB 3 Menteri; frontend S02/S03 menyusul di sesi FE.
- AC:
  - [ ] Jadwal kerja (hari, jam, istirahat, toleransi telat) dan kebijakan per cabang (wajib wajah, wajib geofence, izinkan di luar dengan alasan).
  - [ ] Libur nasional & cuti bersama per tahun dari tabel platform `holidays` (seed/`hrisctl`); HR mengelola `company_holidays`; `GET /holidays` menggabungkan keduanya.
  - [ ] Peta untuk mengatur titik dan radius geofence cabang.

### HRIS-015 Consent dan pendaftaran wajah (T04)
- Bergantung pada: HRIS-008
- Area: backend/internal/attendance (facematch adapter), frontend/src/features/attendance
- Deskripsi: Interface `facematch.Provider` (Enroll, Verify dengan liveness) + implementasi fake untuk dev/test. Vendor nyata menyusul (lihat 08-open-questions).
- AC:
  - [x] Pendaftaran ditolak tanpa consent biometrik tercatat (versi teks + waktu) (backend, 8 Des 2026; layar T04 di sesi FE).
  - [x] 3 pose direkam dengan indikator kualitas; embedding disimpan terenkripsi (backend, 8 Des 2026; layar T04 di sesi FE).
  - [x] Mencabut consent menghapus embedding dan menonaktifkan clock-in wajah (backend, 8 Des 2026; layar T04 di sesi FE).

### HRIS-016 API clock-in/clock-out
- Bergantung pada: HRIS-014, HRIS-015
- Area: backend/internal/attendance
- AC:
  - [ ] Clock-in sukses hanya bila wajah terverifikasi (liveness + skor ≥ ambang) dan lokasi di dalam geofence, atau kebijakan mengizinkan di luar dengan alasan.
  - [ ] Idempotency-Key mencegah catatan ganda saat request diulang (invariant: satu clock-in per karyawan per hari kerja walau request paralel).
  - [ ] Menyimpan akurasi GPS, IP, user agent, jarak; akurasi > 100 m ditandai.
  - [ ] Status terlambat dihitung dengan zona waktu cabang.
  - [ ] Status dan flag sesuai `03-data-model.md#kehadiran`: clock-in di luar geofence yang disetujui → flag `outside_geofence_approved` (status tetap `present`/`late`); absen manual → `is_manual`.

### HRIS-017 Layar clock-in (T01) dan kartu kehadiran di beranda
- Bergantung pada: HRIS-016
- Area: frontend/src/features/attendance, frontend/src/features/home
- AC:
  - [ ] Alur izin kamera & lokasi → kamera + instruksi liveness → cek lokasi (peta, jarak) → hasil.
  - [ ] Gagal wajah (maks. 3) → opsi ajukan absen manual; di luar radius → tampil jarak + opsi alasan; izin ditolak → langkah membuka izin browser.
  - [ ] Berfungsi penuh di 375 px.

### HRIS-018 Rekap kehadiran (T03), kehadiran saya (T02), koreksi absen
- Bergantung pada: HRIS-016, HRIS-020
- Area: backend/internal/attendance, frontend/src/features/attendance
- AC:
  - [ ] Tabel karyawan × hari dengan kode + teks (H/T/C/S/D/A/L) dan penanda flag, total per kode per baris, filter anomali (terlambat, tidak clock-out, di luar lokasi, alpa), ekspor.
  - [ ] Job harian (River) setelah akhir hari kerja per zona waktu cabang membuat baris `absent` dan menandai `missing_clock_out`; idempoten (invariant: dijalankan dua kali tidak membuat baris ganda); status dihitung ulang saat pengajuan cuti/sakit/dinas luar disetujui atau dibatalkan dan saat koreksi disetujui.
  - [ ] Klik sel membuka panel detail (jam, foto verifikasi, peta, catatan).
  - [ ] Karyawan melihat riwayat bulanan dan mengajukan koreksi (approval atasan).
  - [ ] Payroll Admin (`leave.approved.view`) melihat T03 hanya baca dalam scope, dengan cuti disetujui (termasuk tidak dibayar) dan lembur disetujui untuk rentang cut-off; pengajuan menunggu/ditolak tidak tampil (keputusan #20).

## M3 — Cuti & lembur

### HRIS-019 Jenis cuti, saldo, akrual (S03)
- Bergantung pada: HRIS-014
- Area: backend/internal/leave, frontend/src/features/settings
- AC:
  - [ ] Seed jenis cuti default (lihat 06-modules, durasi ⚠ diverifikasi), dapat diubah tenant; setiap jenis punya `category` (`leave`/`sick`/`business_trip`), termasuk Sakit dan Dinas luar (tanpa kuota).
  - [ ] Saldo via ledger; job akrual (River) tahunan/bulanan dan carry-over; job idempoten (invariant: dijalankan dua kali tidak menggandakan saldo).
  - [ ] Penyesuaian saldo manual oleh HR tercatat audit.

### HRIS-020 Mesin approval generik
- Bergantung pada: HRIS-008
- Area: backend/internal/approval
- AC:
  - [ ] Mendukung subjek: cuti, lembur, koreksi absen, perubahan data, absen manual.
  - [ ] Langkah berjenjang per jenis (default atasan langsung; opsional HR); atasan tidak ada → HR.
  - [ ] Langkah HR memakai pool: HR Admin yang scope-nya mencakup pekerjaan aktif pemohon; pool kosong → Super Admin; pemohon dikecualikan dari pool untuk pengajuannya sendiri; `decided_by_employee_id` tercatat; notifikasi ke semua anggota pool.
  - [ ] Keputusan ganda pada langkah yang sama ditolak (invariant: dua approver menekan setujui/tolak bersamaan menghasilkan satu keputusan).
  - [ ] Tolak wajib alasan; notifikasi ke pemohon.

### HRIS-021 Pengajuan cuti & lembur (C01, C02, C03)
- Bergantung pada: HRIS-019, HRIS-020
- Area: backend/internal/leave, frontend/src/features/leave
- AC:
  - [ ] Preview: hari kerja (tanpa akhir pekan & libur), saldo setelahnya, bentrok dengan rekan tim.
  - [ ] Lampiran wajib untuk cuti sakit > 1 hari; saldo kurang ditolak kecuali kebijakan mengizinkan.
  - [ ] Pembatalan sebelum/ sesudah disetujui sesuai aturan; saldo kembali lewat ledger.
  - [ ] Lembur: jam mulai–selesai, jenis hari otomatis, peringatan bila melebihi batas.

### HRIS-022 Persetujuan (C04) dan kalender tim (C05)
- Bergantung pada: HRIS-021
- Area: frontend/src/features/approval, frontend/src/features/leave
- AC:
  - [ ] Tab Menunggu/Disetujui/Ditolak, filter jenis, pilih banyak → setujui sekaligus.
  - [ ] Panel detail: saldo pemohon, siapa lagi cuti di tanggal itu, riwayat langkah.
  - [ ] Tahap HR tampil untuk semua HR Admin dalam lingkup; keputusan yang kalah cepat ditampilkan "Sudah diputuskan oleh {nama}".
  - [ ] Kalender tim bulanan dengan cuti dan libur.

## M4 — Payroll

### HRIS-023 Rule set bertanggal dan seed regulasi
- Bergantung pada: HRIS-003
- Area: backend/internal/payroll/rules, migrations
- AC:
  - [ ] Tabel `rule_*` sesuai 03-data-model dengan `effective_from`; resolver "aturan yang berlaku pada tanggal X".
  - [ ] Seed TER A/B/C (lampiran PP 58/2023), PTKP, tarif Pasal 17, BPJS, pengali lembur, upah minimum contoh, `rule_rounding` (default `half_up` rupiah penuh, PKP `floor` ribuan) — setiap seed mencantumkan sumber; angka ⚠ ditandai belum terverifikasi.
  - [ ] Tidak ada tarif regulasi yang di-hardcode di kode (dicek di review).

### HRIS-024 Mesin hitung payroll (pure) + golden test
- Bergantung pada: HRIS-023
- Area: backend/internal/payroll/engine
- AC:
  - [ ] `engine.Calculate(input, rules) (result, trace)` tanpa akses DB/waktu sistem.
  - [ ] Mengimplementasikan urutan hitung, prorata, lembur, BPJS, PPh 21 TER, rekonsiliasi Desember/masa terakhir, THR sesuai `05-payroll-rules.md`.
  - [ ] Pembulatan per komponen dibaca dari `rule_rounding` dan tercatat di trace.
  - [ ] PPh 21 kumulatif atas run terkunci di periode yang sama (input `prior_locked_runs`).
  - [ ] Semua kasus di `testdata/golden` lulus; kasus minimum di 05-payroll-rules tersedia (expected boleh ditandai `pending_verification` sampai dicek konsultan).
  - [ ] Tidak ada float di seluruh paket.

### HRIS-025 Komponen gaji (P05)
- Bergantung pada: HRIS-008, HRIS-023
- Area: backend/internal/payroll, frontend/src/features/payroll
- AC:
  - [ ] CRUD komponen dengan sifat: earning/deduction, tetap/tidak tetap, kena pajak, dasar THR/lembur/BPJS.
  - [ ] Komponen yang sudah dipakai di run terkunci tidak bisa dihapus (hanya dinonaktifkan).
  - [ ] Tulis komponen hanya bila entitasnya tercakup (`Filter.CoversEntity`, keputusan #21).

### HRIS-026 Siklus payroll run
- Bergantung pada: HRIS-024, HRIS-025, HRIS-018, HRIS-021
- Area: backend/internal/payroll
- AC:
  - [ ] Buat run (entitas, periode, jenis, cut-off); hitung via job River; simpan item, baris, trace, peringatan, `rule_snapshot`, total per run.
  - [ ] Keunikan: satu `regular` per entitas per periode, satu `thr` per hari raya, `supplementary` bernomor urut dengan `corrects_run_id` (partial unique index; duplikat → 409).
  - [ ] Nominal item, baris, dan `calc_trace` tersimpan terenkripsi; total per run plaintext; karyawan aktif tanpa gaji menjadi peringatan dan tidak dihitung.
  - [ ] Lock ditolak (409 `run_stale`) bila `based_on_locked_run_ids` berbeda dengan run terkunci di periode itu saat lock.
  - [ ] Transisi status hanya sesuai alur; hitung ulang hanya di draft/review.
  - [ ] Lock butuh konfirmasi periode; setelah locked tidak ada perubahan (invariant: tidak ada tulis ke item run locked, termasuk dari job hitung yang terlambat).
  - [ ] Run `supplementary` untuk koreksi; run `thr`.
  - [ ] Scope (keputusan #21): aksi run dan total run hanya bila `Filter.CoversEntity(run.entity_id)`; daftar run memakai `Filter.EntitySQL` atau item karyawan dalam scope; scope cabang/departemen melihat item karyawannya saja, aksi 403 (test per peran).

### HRIS-027 Layar payroll (P01, P02, P03)
- Bergantung pada: HRIS-026
- Area: frontend/src/features/payroll
- AC:
  - [ ] P01 daftar run (kolom jenis) + buat run (THR pilih hari raya, susulan pilih run yang dikoreksi).
  - [ ] P02 stepper status, ringkasan + selisih vs bulan lalu, peringatan yang bisa diklik ke baris, tabel karyawan, dialog kunci yang menyebut dampak.
  - [ ] P03 menampilkan calc trace per langkah dengan aturan & versi yang dipakai.

### HRIS-028 Slip gaji PDF dan P04
- Bergantung pada: HRIS-026
- Area: backend/internal/payroll, frontend/src/features/payslip
- AC:
  - [ ] Publish menghasilkan PDF per karyawan (job, enkripsi server-side di storage) dan notifikasi di aplikasi; email notifikasi (tautan saja, tanpa nominal dan lampiran) hanya bila `EMAIL_ENABLED` aktif.
  - [ ] P04: daftar bulan, slip terpilih, nominal tersembunyi default, unduh PDF; 375 px.
  - [ ] Karyawan hanya bisa mengakses slipnya sendiri (test).

### HRIS-029 Bukti potong 1721-A1 dan laporan pajak/BPJS
- Bergantung pada: HRIS-026
- Area: backend/internal/payroll, backend/internal/report
- AC:
  - [ ] 1721-A1 per karyawan per tahun (dan saat keluar) sebagai PDF.
  - [ ] Laporan PPh 21 bulanan dan iuran BPJS per program, ekspor xlsx; agregasi nominal per karyawan dihitung di worker setelah dekripsi.

## M5 — Dashboard, laporan, admin, hardening

### HRIS-030 Dashboard HR (D01) dan beranda karyawan (D02) lengkap
- Bergantung pada: HRIS-018, HRIS-022, HRIS-028
- Area: backend/internal/report, frontend/src/features/home
- AC:
  - [ ] Kartu angka kehadiran hari ini yang bisa diklik ke T03 terfilter; daftar perlu tindakan (termasuk gaji belum diatur untuk peran payroll).
  - [ ] Tenant baru → checklist setup.
  - [ ] Beranda karyawan: kehadiran, saldo cuti, slip terakhir, pengajuan; versi atasan.

### HRIS-031 Laporan (L01)
- Bergantung pada: HRIS-029
- Area: backend/internal/report, frontend/src/features/report
- AC:
  - [ ] Laporan headcount, kehadiran, cuti, lembur, ringkasan payroll, BPJS, PPh 21 dengan filter dan ekspor xlsx/PDF.
  - [ ] Laporan bergaji hanya untuk peran payroll.

### HRIS-032 Admin: profil perusahaan, pengguna & peran, log audit (S01, S04, S05)
- Bergantung pada: HRIS-005, HRIS-007
- Area: backend/internal/tenant, backend/internal/audit, frontend/src/features/settings
- AC:
  - [ ] Undang pengguna via email (di belakang `EMAIL_ENABLED`; nonaktif → tautan ke log di dev), tetapkan peran dan scope, nonaktifkan pengguna.
  - [ ] Log audit dengan filter pelaku, jenis, rentang tanggal; tampil before/after.

### HRIS-033 Hardening sebelum Gate 1
- Bergantung pada: semua tugas M0–M5
- Area: semua
- AC:
  - [ ] `/bekal:code-review` keamanan menyeluruh: RLS, scope, masking, CSRF, rate limit, upload.
  - [ ] Payroll 2.000 karyawan sintetis selesai dalam batas yang ditetapkan; clock-in 500 request serentak tanpa error.
  - [ ] e2e Playwright untuk alur clock-in, cuti→approval, payroll run→slip, dengan axe tanpa temuan serious/critical.
  - [ ] Deploy ke region Jakarta, backup harian teruji restore.
  - [ ] Test bahwa log dan isi email tidak memuat NIK, NPWP, rekening, atau nominal gaji.
  - [ ] Bila provider email sudah dipilih (08 #16): `EMAIL_ENABLED` aktif di produksi dan test integrasi pengiriman lulus. Bila belum, tercatat sebagai syarat sebelum pelanggan memakai undangan dan reset password. Backend OpenTelemetry tidak wajib untuk Gate 1.
  - [ ] Golden test diverifikasi konsultan (tidak ada `pending_verification`).
