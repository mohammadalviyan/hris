# 03 — Data model

Konvensi: semua tabel bisnis punya `id uuid`, `tenant_id uuid`, `created_at`, `updated_at`, `created_by`, dan RLS. Pengecualian: **tabel platform** (`tenants`, `rule_*`, `holidays`) tanpa `tenant_id` dan tanpa RLS, hanya-baca bagi role aplikasi (lihat [02-architecture.md](02-architecture.md#multi-tenant)). Data yang berubah dari waktu ke waktu (jabatan, gaji, aturan) memakai `effective_from date` (dan `effective_to` bila perlu), bukan update di tempat. Kolom bertanda 🔒 dienkripsi at-rest.

## Diagram ringkas

```
tenants ─┬─ company_profiles (nama tampilan, zona waktu bawaan)
         ├─ entities ─┬─ branches
         │            └─ (npwp, bpjs numbers)
         ├─ departments, positions, grades
         ├─ users ── user_roles ── user_scopes
         └─ employees ─┬─ employee_jobs (effective-dated: entity, branch, dept, position, grade, manager)
                       ├─ employment_contracts
                       ├─ employee_family / employee_tax_profiles / employee_bpjs / employee_bank_accounts
                       ├─ employee_documents
                       ├─ salary_assignments ── salary_assignment_items
                       ├─ face_enrollments ── consents
                       ├─ attendance_records ── attendance_corrections
                       ├─ leave_balances ── leave_ledger
                       ├─ leave_requests / overtime_requests ── approval_requests ── approval_steps
                       └─ payroll_run_items ── payroll_item_lines   (payroll_runs per entity + period)
platform (tanpa tenant_id): tenants, rule_ter_rates, rule_ptkp, rule_pph21_brackets, rule_bpjs, rule_overtime_multipliers, min_wage_regions, rule_min_wages, rule_rounding, holidays
audit_logs, notifications
```

## Tabel

### Tenant & akses

| Tabel | Kolom kunci |
| --- | --- |
| tenants | name, slug (unik global, dipakai sebagai subdomain; huruf kecil, angka, tanda hubung), status, plan, timezone_default. Tabel platform, hanya-baca bagi aplikasi: `name` dan `timezone_default` adalah nilai pendaftaran |
| company_profiles | tenant_id (unik: satu baris per tenant), display_name, timezone_default. Profil perusahaan S01 yang diubah tenant (`PATCH /tenant`); tanpa baris, nilai `tenants` dipakai. `GET /auth/tenant` membaca `display_name` |
| entities | tenant_id, legal_name, npwp 🔒, npwp_bidx (blind index, unik per tenant), bpjs_tk_number, bpjs_kes_number, address, logo_object_key, jkk_risk_rate (pecahan, mis. 0.0024 untuk 0,24%) |
| users | tenant_id, employee_id (nullable: hanya Super Admin pertama dari `hrisctl` sebelum ditautkan ke data karyawannya), email (unik per tenant), password_hash (argon2id), totp_secret 🔒 (juga menyimpan rahasia yang belum diaktifkan selama setup), totp_enabled_at, totp_last_step (langkah waktu TOTP terakhir yang diterima, mencegah kode dipakai ulang), status (`invited`/`active`/`inactive`), failed_login_count, locked_until |
| user_recovery_codes | user_id, code_hash (SHA-256 terikat user_id dari kode 80 bit `xxxx-xxxx-xxxx-xxxx`), used_at — 10 kode per pengguna, diganti semua saat 2FA diaktifkan atau kode dibuat ulang |
| roles | tenant_id, code (`super_admin`, `hr_admin`, `payroll_admin`, `employee`), name. Atasan bukan peran yang ditetapkan: diturunkan dari `employee_jobs.manager_employee_id` aktif |
| user_roles | user_id, role_id |
| user_scopes | user_id, scope_type (`entity`/`branch`/`department`), scope_id. Tanpa baris = tanpa akses data area kerja; Super Admin selalu semua data. Data diri sendiri (menu Saya), tim langsung Atasan, dan bagan tim sendiri tidak memerlukan scope. Scope cabang/departemen menjangkau karyawan di dalamnya, tidak pernah seluruh entitas: objek milik entitas (`payroll_runs`, `salary_components`) butuh scope entitas (keputusan #21) |
| sessions | user_id, token_hash, remember (bool), last_seen_at, idle_expires_at (+8 jam sejak aktivitas terakhir), absolute_expires_at (+7 hari), mfa_pending (`verify`/`setup`: password benar tapi 2FA belum; sesi ini hanya ke endpoint 2FA, berakhir 15 menit setelah login), mfa_verified_at, ip, user_agent |
| user_tokens | user_id, kind (`invite`/`password_reset`), token_hash (SHA-256), expires_at, used_at. Tautan sekali pakai: undangan 7 hari, reset password 30 menit |
| tenant_keys | version, wrapped_key (kunci akar tenant dibungkus kunci master), master_key_id. Kunci enkripsi field per tenant; `hris_app` hanya baca. Versi 1 dibuat `hrisctl tenant create`; versi baru lewat `fieldcrypt.Keyring.CreateTenantKey` sebagai owner (perintah CLI rotasi belum ada) |

Tabel turunan pengguna (`user_recovery_codes`, `user_roles`, `user_scopes`, `sessions`, `user_tokens`) juga punya `tenant_id` + RLS dan FK komposit `(tenant_id, user_id)`. Kolom 🔒 bertipe `bytea` berisi ciphertext dari `internal/fieldcrypt`, tidak pernah plaintext.

### Organisasi

| Tabel | Kolom kunci |
| --- | --- |
| branches | entity_id (FK komposit ke entitas), name (unik per entitas tanpa beda huruf besar), address, timezone (`Asia/Jakarta`/`Asia/Makassar`/`Asia/Jayapura`), lat, lng (diisi berdua atau kosong berdua), geofence_radius_m (10–10.000, bawaan 100), min_wage_region_code (FK ke `min_wage_regions`) |
| departments | name (unik per induk), parent_id (bertingkat, paling dalam 10 tingkat, tanpa siklus), cost_center |
| positions | name (unik per departemen), department_id (opsional) |
| grades | name (unik per tenant), salary_min 🔒, salary_max 🔒 (rupiah penuh sebagai teks desimal terenkripsi; hanya `organization.grade_salary.*`, audit hanya mencatat `salary_range_set`) |

Menghapus cabang, departemen, jabatan, atau grade ditolak 409 selama masih ada karyawan aktif (`org.ActiveEmployeeCounter`, diisi HRIS-008 dari `employee_jobs`); departemen juga ditolak selama punya subdepartemen atau jabatan. Menghapus cabang atau departemen ikut menghapus baris `user_scopes` yang menunjuknya (dicatat di audit). Entitas belum bisa dihapus.

### Karyawan

| Tabel | Kolom kunci |
| --- | --- |
| employees | employee_number, full_name, nik 🔒 + nik_bidx, birth_place, birth_date, gender, religion, marital_status, email, phone, address, photo_object_key, join_date, status (`active`/`inactive`), end_date, end_reason |
| employee_jobs | employee_id, effective_from, entity_id, branch_id, department_id, position_id, grade_id, manager_employee_id, work_pattern (`5_day`/`6_day`) |
| employment_contracts | employee_id, type (`pkwtt`/`pkwt`/`probation`), start_date, end_date, extension_of_id, document_object_key |
| employee_family | employee_id, name, relation, birth_date, is_tax_dependent, is_bpjs_dependent |
| employee_tax_profiles | employee_id, effective_from, npwp 🔒 + npwp_bidx, ptkp_status (`TK/0`…`K/3`), ter_category (turunan) |
| employee_bpjs | employee_id, bpjs_tk_number, bpjs_kes_number, jp_enrolled, extra_family_count |
| employee_bank_accounts | employee_id, bank_code, account_number 🔒, account_name, is_primary |
| employee_uploads | employee_id, purpose (`document`/`contract`/`photo`), object_key, file_name, content_type, size_bytes, expires_at, used_at |
| employee_documents | employee_id, type, object_key, file_name, content_type, size_bytes, expires_at |
| profile_change_requests | employee_id, field_changes jsonb, status → approval |
| employee_drafts | owner_user_id, employee_id (nullable: draf ubah), step (1–4), title, payload 🔒 (isi form K03 sebagai JSON), expires_at |
| employee_imports | owner_user_id, file_name, delimiter, headers (jsonb), mapping (jsonb), status (`needs_mapping`/`validated`/`committing`/`committed`), commit_lease_until, expires_at, committed_at |
| employee_import_rows | import_id, line, cells 🔒 (sel satu baris sebagai array JSON), status (`pending`/`valid`/`invalid`/`created`/`failed`), errors (jsonb), employee_id |

Aturan tabel karyawan (HRIS-008, migrasi `00009_create_employees.sql`):

- Unik per tenant: `employee_number` (tanpa beda huruf besar/kecil; bila kosong dibuat otomatis 5 digit berurutan, mis. `00001`), `email` (disimpan huruf kecil), dan NIK lewat `nik_bidx`. Satu NIK satu record: karyawan yang masuk lagi diaktifkan kembali, tidak dibuat baru. NPWP yang sudah dipakai karyawan lain ditolak service (`npwp_bidx` tidak unik karena riwayat satu karyawan mengulang NPWP yang sama).
- Effective-dated (`employee_jobs`, `employee_tax_profiles`, `salary_assignments`): perubahan menambah baris dengan `effective_from` baru, unik per karyawan; baris lama tidak diubah. Baris yang berlaku pada suatu hari adalah `effective_from` terbaru yang tidak melewati hari itu. "Hari ini" dihitung di WIB (Asia/Jakarta); view `employee_current_jobs`, `employee_current_contracts`, `employee_current_salaries` (`security_invoker`, jadi RLS pemanggil berlaku) memberi baris yang berlaku hari ini. Kontrak yang berlaku: `start_date` terbaru yang sudah mulai.
- `employee_jobs` menunjuk cabang lewat FK komposit `(tenant_id, entity_id, branch_id)`, jadi cabang selalu milik entitas jabatan itu; FK komposit juga ke departemen, jabatan, grade, dan atasan (karyawan). Karyawan tidak pernah dihapus; semua FK `RESTRICT`.
- `employee_uploads`: unggahan presigned langkah 1 (lihat [04-api.md](04-api.md#karyawan)); langkah 2 wajib menyebut `object_key` yang diterbitkan untuk karyawan dan tujuan yang sama, dalam 24 jam, sekali pakai.
- `employment_contracts`: PKWTT tanpa `end_date`, PKWT dan probation wajib `end_date` (CHECK). `extension_of_id` menunjuk kontrak karyawan yang sama.
- `salary_assignments.below_min_wage_reason`: diisi bila gaji pokok disimpan di bawah upah minimum cabang. `base_salary` 🔒 berisi rupiah penuh sebagai teks desimal sebelum dienkripsi.

Draf form K03 (HRIS-011, migrasi `00011_create_employee_drafts.sql`):

- `employee_drafts` menyimpan isi form tambah/ubah karyawan apa adanya sebagai satu objek JSON 🔒 (`payload`, maksimal 64 KiB sebelum dienkripsi; additional data fieldcrypt mengikat tenant dan id draf, jadi ciphertext yang disalin ke draf lain gagal dibuka). `step` dan `title` (nama yang sudah diketik, boleh kosong) plaintext untuk daftar draf. Draf di browser saja tidak dipakai karena form memuat NIK, NPWP, rekening, dan gaji.
- Pribadi bagi pemiliknya: selain policy `tenant_isolation`, setiap query modul `employee` memfilter `owner_user_id = app_user_id()` (pengguna sesi transaksi). FK `(tenant_id, owner_user_id)` ke `users` `CASCADE`; FK `(tenant_id, employee_id)` ke `employees` `RESTRICT`. Satu draf ubah per pemilik per karyawan (unique index parsial), paling banyak 20 draf aktif per pemilik (dicek service di bawah advisory lock per pemilik).
- Berlaku 30 hari sejak terakhir disimpan (`expires_at` = `updated_at` + 30 hari). Draf kedaluwarsa tidak pernah dibaca dan dihapus malas oleh daftar dan pembuatan draf di tenant yang sama (semua pemilik). Job pembersihan menyusul bila worker sudah menjalankan River.

Impor CSV K04 (HRIS-012, migrasi `00012_create_employee_imports.sql`):

- File unggahan tidak disimpan. Setiap baris data disimpan sebagai satu array JSON sel 🔒 di `employee_import_rows.cells`; additional data fieldcrypt mengikat tenant, id impor, dan nomor baris. Judul kolom, pemetaan, dan `errors` (kode dan pesan per sel, tanpa nilai sel) plaintext.
- Pribadi bagi pemiliknya seperti draf: query memfilter `owner_user_id = app_user_id()` (baris lewat impornya). FK owner ke `users` `CASCADE`, baris ke impor `CASCADE`, `employee_id` ke `employees` `RESTRICT`. Paling banyak 5 impor aktif per pemilik (advisory lock per pemilik).
- Berlaku 24 jam sejak diunggah; saat commit dimulai `expires_at` dijamin minimal 24 jam lagi. Kedaluwarsa tidak dibaca dan dihapus malas saat unggah (semua pemilik di tenant), kecuali yang masih `committing` dengan lease hidup.
- `commit_lease_until` terisi tepat selama `committing` (CHECK); `committed_at` tepat saat `committed`; `employee_id` tepat saat baris `created`. Baris dibuat dan ditandai `created` dalam satu transaksi, jadi commit yang dilanjutkan setelah proses mati melewatinya.

### Gaji

| Tabel | Kolom kunci |
| --- | --- |
| salary_components | entity_id, code, name, kind (`earning`/`deduction`), recurrence (`fixed`/`variable`), taxable (bool), is_thr_basis (bool), is_overtime_basis (bool), is_bpjs_basis (bool) |
| salary_assignments | employee_id, effective_from, base_salary 🔒, below_min_wage_reason |
| salary_assignment_items | salary_assignment_id, component_id, amount 🔒 |

Gaji hanya ditulis dan dibaca Super Admin dan Payroll Admin (keputusan #11). Karyawan dibuat tanpa gaji; karyawan aktif tanpa baris `salary_assignments` yang berlaku berstatus gaji `missing`. Status ini turunan (bukan kolom), dipakai filter `salary_status` dan peringatan payroll.

### Kehadiran

| Tabel | Kolom kunci |
| --- | --- |
| work_schedules | name (unik per tenant tanpa beda huruf besar), days_of_week (`integer[]`, ISO 1 = Senin … 7 = Minggu, 1–7 hari), start_time, end_time (`time`, jam lokal zona waktu cabang, end > start: tanpa shift lintas tengah malam), break_minutes (0–240, lebih pendek dari rentang kerja), late_tolerance_min (0–120). Berlaku untuk seluruh tenant, dipilih per cabang lewat kebijakan |
| attendance_policies | branch_id (unik: satu kebijakan per cabang, ikut terhapus bila cabang dihapus), schedule_id (jadwal yang dipakai tidak bisa dihapus), require_face, require_geofence (butuh titik lokasi cabang), allow_outside_with_reason (hanya bila require_geofence) |
| holidays | date, name, type (`national`/`collective_leave`), source (dasar hukum, mis. SKB 3 Menteri). Tabel platform tanpa `tenant_id`, unik per (date, type), diisi per tahun lewat `hrisctl holidays import` dari `backend/seed/holidays` |
| company_holidays | date (2000–2100), name, entity_id nullable (null = semua entitas tenant); unik per (date, entity_id) dengan `NULLS NOT DISTINCT`; entitas yang masih punya libur perusahaan tidak bisa dihapus |
| consents | employee_id, kind (`biometric`), text_version (mis. `biometric-v1`), granted_at, revoked_at, ip, user_agent (≤ 512), created_by. Paling banyak satu consent aktif (`revoked_at IS NULL`) per karyawan per jenis (unique index parsial). Mencabut mengisi `revoked_at`; baris tetap ada sebagai bukti (migrasi 00014) |
| face_enrollments | employee_id (unik: satu templat per karyawan, daftar ulang menggantinya), consent_id (consent aktif saat mendaftar; `ON DELETE CASCADE`), embedding 🔒 (templat provider, bukan foto), provider, provider_ref (rujukan salinan di vendor, null untuk fake), quality_score (0–100, terendah dari tiga pose), status (`active`), enrolled_at. Dihapus permanen saat consent dicabut |
| face_enrollment_attempts | employee_id, attempted_at. Penghitung rate limit pendaftaran (10 per 60 menit per karyawan), tanpa data gambar; baris di luar jendela dihapus malas |
| attendance_records | employee_id, work_date (unik per karyawan), clock_in_at, clock_out_at (keduanya nullable), clock_in_lat/lng/accuracy_m, clock_out_lat/lng/accuracy_m, branch_id, inside_geofence, face_score, liveness_passed, selfie_object_key, ip, user_agent, status (`present`/`late`/`absent`/`leave`/`sick`/`business_trip`/`holiday`/`day_off`), leave_request_id (nullable, sumber status `leave`/`sick`/`business_trip`), outside_geofence_approved (bool), missing_clock_out (bool), is_manual (bool) |
| attendance_corrections | attendance_record_id or work_date, requested_in/out, reason → approval |

Status kehadiran (keputusan #12): satu status inti per karyawan per hari, ditambah flag yang bisa muncul bersamaan dengan status mana pun.

| Status | Kode T03 | Sumber |
| --- | --- | --- |
| `present` | H | Clock-in dalam toleransi |
| `late` | T | Clock-in melewati `late_tolerance_min`, dihitung di zona waktu cabang |
| `leave` | C | Pengajuan disetujui dengan `leave_types.category = leave` |
| `sick` | S | Pengajuan disetujui dengan `category = sick` |
| `business_trip` | D | Pengajuan disetujui dengan `category = business_trip` (dinas luar) |
| `absent` | A | Hari kerja terjadwal tanpa clock-in dan tanpa pengajuan disetujui |
| `holiday` | L | `holidays` atau `company_holidays` |
| `day_off` | L | Bukan hari kerja menurut jadwal (akhir pekan) |

Flag: `outside_geofence_approved` (clock-in di luar geofence yang disetujui; menggantikan status lama `outside_approved`), `missing_clock_out`, `is_manual` (absen manual setelah gagal wajah). Urutan prioritas: libur/hari istirahat → pengajuan disetujui → clock-in → `absent`. Status dihitung ulang saat clock-in, saat pengajuan disetujui atau dibatalkan, saat koreksi disetujui, dan oleh job harian setelah akhir hari kerja di zona waktu cabang (membuat baris `absent` dan menandai `missing_clock_out`; idempoten).

### Cuti & lembur & approval

| Tabel | Kolom kunci |
| --- | --- |
| leave_types | code, name, category (`leave`/`sick`/`business_trip`; menentukan status kehadiran), paid, quota_days, accrual (`annual_upfront`/`monthly`/`none`), carry_over_max, requires_attachment_after_days, gender_restriction |
| leave_balances | employee_id, leave_type_id, period_year, balance_days (decimal 0.5) |
| leave_ledger | employee_id, leave_type_id, delta_days, reason (`accrual`/`request`/`cancel`/`adjust`/`expire`), ref_id |
| leave_requests | employee_id, leave_type_id, start_date, end_date, half_day, working_days, reason, attachment_key, substitute_employee_id, status |
| overtime_requests | employee_id, work_date, start_at, end_at, minutes, day_type (`workday`/`rest_day`/`holiday`), reason, status |
| approval_requests | subject_type, subject_id, requester_employee_id, status, current_step |
| approval_steps | approval_request_id, step_no, approver_role (`manager`/`hr`), approver_employee_id (nullable; diisi untuk langkah `manager`), decision, decided_by_employee_id, comment, decided_at |

Langkah `hr` (keputusan #14) tidak menunjuk satu orang: pool-nya semua HR Admin yang `user_scopes`-nya mencakup pekerjaan aktif pemohon (entitas, cabang, atau departemen), dihitung saat dibaca. Bila pool kosong, langkah jatuh ke Super Admin. Pemohon tidak termasuk pool untuk pengajuannya sendiri. Keputusan pertama berlaku; `decided_by_employee_id` mencatat siapa. Langkah `manager` tanpa atasan aktif diganti langkah `hr`.

### Payroll

| Tabel | Kolom kunci |
| --- | --- |
| payroll_runs | entity_id, period (YYYY-MM, masa pembayaran = masa pajak), kind (`regular`/`supplementary`/`thr`), sequence (urutan run `supplementary` dalam periode), corrects_run_id (run terkunci yang dikoreksi, untuk `supplementary`), thr_holiday (hari raya, untuk `thr`), attendance_cutoff_from/to, status (`draft`/`calculating`/`review`/`approved`/`locked`/`published`), rule_snapshot jsonb, based_on_locked_run_ids uuid[], employee_count, total_gross, total_deductions, total_bpjs_employee, total_bpjs_employer, total_pph21, total_net, locked_at, locked_by |
| payroll_run_items | payroll_run_id, employee_id, gross 🔒, total_deductions 🔒, bpjs_employee 🔒, bpjs_employer 🔒, pph21 🔒, net 🔒, warnings jsonb (kode peringatan saja, tanpa nominal), calc_trace jsonb 🔒 |
| payroll_item_lines | payroll_run_item_id, component_code, label, amount 🔒, kind, taxable |
| payslips | payroll_run_item_id, object_key (PDF), published_at, viewed_at |
| tax_withholding_slips | employee_id, tax_year, kind (`1721_A1`), object_key |

Keunikan run (keputusan #13), ditegakkan dengan partial unique index (run berstatus apa pun dihitung):

- `regular`: satu per `(entity_id, period)`.
- `supplementary`: boleh lebih dari satu per `(entity_id, period)`, unik per `(entity_id, period, sequence)`; `corrects_run_id` wajib.
- `thr`: satu per `(entity_id, period, thr_holiday)`.

Enkripsi (keputusan #10): nominal per karyawan dan `calc_trace` dienkripsi. Total per run (`total_*`, `employee_count`) plaintext agar P01/P02 tidak perlu dekripsi massal; total entitas tidak menunjuk gaji satu orang. PDF slip dan 1721-A1 di object storage memakai enkripsi server-side. Agregasi laporan yang butuh nominal per karyawan dihitung di worker setelah dekripsi, bukan dengan `SUM` di SQL.

### Aturan bertanggal (tabel platform)

Dikelola lewat migrasi/seed. Override per tenant belum ada di MVP; bila nanti dibutuhkan, dibuat sebagai tabel ber-`tenant_id` + RLS terpisah, dan resolver memilih override tenant sebelum nilai platform.

| Tabel | Kolom kunci |
| --- | --- |
| rule_ter_rates | category (A/B/C), kind (`monthly`/`daily`), bracket_min, bracket_max, rate, effective_from |
| rule_ptkp | status, annual_amount, effective_from |
| rule_pph21_brackets | bracket_min, bracket_max, rate, effective_from |
| rule_bpjs | program (`jht`/`jkk`/`jkm`/`jp`/`kes`), employer_rate, employee_rate, wage_cap, wage_floor_rule, effective_from |
| rule_overtime_multipliers | work_pattern, day_type, hour_from, hour_to, multiplier, effective_from |
| min_wage_regions | code (PK, ISO 3166-2:ID: `ID-JB` provinsi, `ID-JB-3273` kabupaten/kota), name, province, kind (`province`/`regency_city`). Seed: 38 provinsi; kabupaten/kota menyusul |
| rule_min_wages | region_code (FK `min_wage_regions`), amount (bigint rupiah penuh), effective_from; unik per wilayah + tanggal. Belum ada nominal (⚠ menunggu sumber resmi, 08) |
| rule_rounding | component (`prorata`, `overtime`, `bpjs`, `pph21_monthly`, `pph21_annual`, `thr`, `net`, `pkp`), mode (`half_up`/`floor`), unit (1 atau 1000 rupiah), effective_from |

### Lain-lain

| Tabel | Kolom kunci |
| --- | --- |
| audit_logs | actor_user_id (null untuk `hrisctl` dan job), action (nama bertitik, mis. `tenant.create`), entity_type, entity_id, employee_id (karyawan yang dibahas entri, juga bila baris yang berubah milik tabel anak seperti jabatan atau rekening; null bila bukan tentang karyawan; indeks `(tenant_id, employee_id, at, id)` untuk riwayat K02), before jsonb, after jsonb (sudah di-mask), ip, at. Append-only: `hris_app` hanya SELECT/INSERT, trigger menolak UPDATE/DELETE/TRUNCATE untuk semua role; policy INSERT mewajibkan `actor_user_id` sama dengan `app.user_id` sesi |
| notifications | user_id, kind, payload jsonb, read_at |
