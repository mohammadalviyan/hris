# 08 — Pertanyaan terbuka

| # | Pertanyaan | Memblokir | Status |
| --- | --- | --- | --- |
| 1 | Link wireframe dan design system dari Claude Design | HRIS-006 (token), layar P0 | Selesai 5 Des 2026: link di `07-ui-screens.md`, token di `design/tokens.json` |
| 2 | Tarif BPJS Ketenagakerjaan (JHT, JKK, JKM, JP) dan batas upah JP tahun berjalan dari sumber resmi | HRIS-023 seed final | Belum terverifikasi (situs BPJS TK maintenance saat riset) |
| 3 | Detail PPh 21: komponen bruto (premi yang dibayar perusahaan), perlakuan karyawan keluar tengah tahun, kelebihan potong Desember, PPh kumulatif untuk beberapa run dalam satu masa (THR, susulan; lihat #13) | HRIS-024 golden test | Perlu konsultan pajak |
| 4 | Golden test: siapa konsultan/praktisi payroll yang memverifikasi angka | Gate 1 | Belum ada |
| 5 | Vendor face recognition dengan data center Indonesia, atau model sendiri (cek lisensi komersial); ambang skor dan metode liveness di browser | HRIS-015 implementasi nyata (fake adapter tidak terblokir) | Belum dipilih |
| 6 | Durasi jenis cuti khusus sesuai regulasi terbaru | HRIS-019 seed | Perlu verifikasi |
| 7 | Metode prorata default (hari kerja vs hari kalender) dan apakah potongan absensi diaktifkan | HRIS-024 | Asumsi: hari kerja, potongan absensi nonaktif |
| 8 | Provider cloud region Jakarta (AWS/GCP/lokal) dan KMS | HRIS-033 | Belum dipilih |
| 9 | Nama produk dan domain | Branding, email | Belum |
| 10 | Cakupan enkripsi gaji: hanya `salary_assignments`/`salary_assignment_items`, atau juga nominal di `payroll_run_items` dan `payroll_item_lines`? | HRIS-008, HRIS-026 | Selesai 5 Des 2026: nominal per karyawan di run ikut dienkripsi, total per run plaintext |
| 11 | HR Admin tidak melihat nominal gaji, tapi langkah 4 K03 (Gaji) ada di form HR. Siapa yang mengisi gaji karyawan baru? | HRIS-011 | Selesai 5 Des 2026: hanya Super Admin dan Payroll Admin; HR Admin membuat karyawan tanpa gaji |
| 12 | Status kehadiran belum seragam: enum `attendance_records.status`, daftar status di 06, dan kode H/T/C/S/A/L di T03 (sakit dan dinas luar tidak ada di enum) | HRIS-016, HRIS-018 | Selesai 5 Des 2026: status inti + flag, sakit dan dinas luar lewat kategori jenis cuti |
| 13 | Keunikan payroll run: "satu run per entitas per periode per jenis" vs beberapa run `supplementary` atau `thr` dalam satu periode | HRIS-026 | Selesai 5 Des 2026: `regular` satu, `supplementary` beberapa, `thr` per hari raya; perlakuan PPh kumulatif ikut verifikasi #3 |
| 14 | Approval tingkat 2 "HR": siapa approver-nya (semua HR Admin dalam scope, siapa pun yang pertama memutuskan?) | HRIS-020 | Selesai 5 Des 2026: pool HR Admin dalam scope, keputusan pertama berlaku |
| 15 | Mode pembulatan per komponen (half-up atau ke bawah) | HRIS-024 | Sebagian: mekanisme `rule_rounding` diputuskan 5 Des 2026; nilai per komponen menunggu konsultan (#4) |
| 16 | Provider email produksi dan tujuan exporter OpenTelemetry yang datanya tetap di Indonesia | HRIS-033 (tidak memblokir: keduanya di belakang flag nonaktif) | Ditunda 5 Des 2026: `EMAIL_ENABLED` dan `OTEL_ENABLED` default nonaktif, tanpa layanan tambahan di docker. Provider email dipilih saat ada layanan yang bisa dilanggani (bersama #8); backend OTel diputuskan nanti, datanya wajib di Indonesia |
| 17 | Rate limit login dan lupa password per IP, dan alamat klien di balik proxy/load balancer (header tepercaya) | HRIS-033 | Terbuka 6 Des 2026: HRIS-004 hanya mengunci akun (5 gagal → 15 menit) dan mencatat `RemoteAddr`. Catatan: pesan akun terkunci membuktikan email terdaftar; diterima demi pesan yang jelas di A01 |
| 18 | Jangkauan "Lihat" Organisasi: Atasan, Karyawan (bagan), dan admin ber-scope melihat seluruh struktur dan bagan tenant, atau hanya bagian dalam scope/timnya? | HRIS-009 (organisasi, bagan) | Terbuka 6 Des 2026: HRIS-005 memberi izin `organization.chart`/`organization.view` sesuai matriks; filter baris bawaan untuk Atasan = tim langsung, Karyawan = diri sendiri, jadi modul organisasi perlu keputusan ini |
| 19 | Atasan "Lihat tim langsung" pada Karyawan: termasuk dokumen pribadi dan field sensitif (NIK, NPWP, rekening, nilai `reveal`)? Siapa saja yang boleh `reveal`? | HRIS-008, HRIS-010 | Terbuka 6 Des 2026: sementara dokumen pribadi hanya Super Admin dan HR Admin (`employees.documents.view`), gaji hanya Super Admin dan Payroll Admin; izin `reveal` belum ada di matriks |
| 20 | Payroll Admin "Lihat" Cuti & lembur: di layar mana? Tidak ada layar untuk Payroll (C04/C05 untuk Atasan dan HR) dan menu Persetujuan tidak tampil baginya | HRIS-019, HRIS-020 | Terbuka 6 Des 2026: izin `leave.view` ada untuk Payroll Admin tanpa menu |
| 21 | Scope Payroll Admin pada payroll run (objek per entitas): Payroll Admin yang hanya punya scope cabang/departemen boleh membuat atau mengunci run entitas itu? Atau run dibatasi scope entitas saja? | HRIS-026 | Terbuka 6 Des 2026 |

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
| #10 Enkripsi gaji | Nominal per karyawan di `payroll_run_items`, `payroll_item_lines.amount`, dan `calc_trace` dienkripsi; `warnings` hanya kode tanpa nominal; total per run plaintext di `payroll_runs`; agregasi laporan di worker; PDF slip dengan enkripsi server-side | 02, 03, 05, tasks HRIS-003/026/028/029 |
| #11 Pengisi gaji | Gaji hanya dibaca dan ditulis Super Admin dan Payroll Admin. K03 langkah Gaji hanya untuk Super Admin; HR Admin 3 langkah, karyawan berstatus "Gaji belum diatur" sampai Payroll Admin mengisi di tab Gaji K02. Peringatan UMK di form gaji | 03, 04, 06, 07, 09, tasks HRIS-008/010/011/030 |
| #12 Status kehadiran | Enum `present`/`late`/`leave`/`sick`/`business_trip`/`absent`/`holiday`/`day_off` (kode H/T/C/S/D/A/L) + flag `outside_geofence_approved`, `missing_clock_out`, `is_manual`; sakit dan dinas luar lewat `leave_types.category`; job harian membuat `absent` | 03, 04, 06, 09, tasks HRIS-016/018/019 |
| #13 Keunikan payroll run | Satu `regular` per entitas per periode; `supplementary` beberapa (`sequence`, `corrects_run_id`); satu `thr` per `thr_holiday`. PPh 21 kumulatif per periode ⚠; lock ditolak bila run terkunci di periode berubah sejak dihitung | 03, 04, 05, 06, 09, tasks HRIS-024/026/027 |
| #14 Approver tingkat HR | Pool HR Admin yang scope-nya mencakup pemohon, keputusan pertama berlaku, pemohon dikecualikan, pool kosong → Super Admin; `approval_steps.approver_role` + `decided_by_employee_id` | 03, 04, 06, 09, tasks HRIS-020/022 |
| #15 Pembulatan | Tabel platform `rule_rounding` bertanggal; seed `half_up` rupiah penuh per komponen, PKP `floor` ribuan; nilai ⚠ menunggu konsultan | 03, 05, tasks HRIS-023/024 |
| #16 Email dan telemetri | Email tanpa data sensitif (slip hanya tautan) lewat `mailer.Sender`, di belakang `EMAIL_ENABLED` default nonaktif (dev: tautan ke log; `hrisctl` mencetak tautan undangan). OpenTelemetry di belakang `OTEL_ENABLED` default nonaktif, tanpa collector/backend di docker; log `slog` ke stdout tetap. Log tanpa PII; layanan di luar Indonesia tidak dipakai. Provider dan backend ditunda; mailpit tetap di compose untuk mencoba email dev dengan flag aktif | 02, 06, tasks HRIS-003/004/028/032/033 |

## Keputusan 6 Des 2026

| Topik | Keputusan | Dicatat di |
| --- | --- | --- |
| HRIS-004 auth | Lockout 423 `account-locked` + `locked_until`; login salah 401 `invalid-credentials`; sesi "menunggu 2FA" (`sessions.mfa_pending`, 15 menit, hanya endpoint 2FA, token diganti setelah 2FA); `GET /auth/tenant` publik untuk A01; `POST /auth/password/reset` juga menerima token undangan; QR 2FA dibuat server sebagai PNG data URI; `APP_ENV` default `production` | 02, 03, 04, 06 |
| HRIS-005 RBAC | Satu matriks izin di `backend/internal/rbac` (izin × penerima × menu) dipakai untuk 403 per operasi dan menu `/auth/me`; setiap operasi kontrak wajib punya aturan (test), deny by default; otorisasi setelah CSRF, sebelum validasi; jangkauan baris dari penerima (Super Admin semua, admin `user_scopes`, Atasan tim langsung, Saya diri sendiri) lewat `Subject.Filter`; Atasan dari `auth.ManagerResolver` (kosong sampai HRIS-008); 403 tidak diaudit | 02, 04, 06 |
