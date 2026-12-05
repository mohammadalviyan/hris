# 04 — API

REST JSON di `/api/v1`. Kontrak lengkap ditulis di `backend/api/openapi.yaml` (sumber kebenaran); daftar ini adalah peta awalnya.

## Aturan kontrak

- Tenant ditentukan dari subdomain (`{slug}.<domain>`, dev `{slug}.localhost`), bukan dari parameter. API dan SPA satu origin; subdomain tidak dikenal → 404 problem+json.
- Auth via session cookie httpOnly (`Secure`, `SameSite=Lax`, tanpa `Domain`) + header `X-CSRF-Token` untuk method yang mengubah data.
- Error: `application/problem+json` (`type`, `title`, `status`, `detail`, `errors[]` per field dengan `field`, `code`, `message` dalam Bahasa Indonesia).
- Paginasi cursor: `?limit=25&cursor=...` → `{ items, next_cursor }`. Filter dan sort via query string.
- Uang dikirim sebagai integer rupiah (`"base_salary": 12500000`). Tanggal `YYYY-MM-DD`, waktu RFC 3339 dengan offset.
- Field sensitif dikirim ter-mask (`"nik_masked": "3174********0012"`); nilai asli lewat endpoint `reveal`.
- Idempotency: `Idempotency-Key` wajib untuk clock-in/out, submit pengajuan, dan aksi payroll.
- Konteks entitas/cabang dikirim lewat query `entity_id`, `branch_id`; server tetap menegakkan scope pengguna.

## Endpoint

### Auth & sesi
- `POST /auth/login` (body: email, password, remember) → `next`: `done` | `mfa_verify` | `mfa_setup` · `POST /auth/2fa/verify` (body: `code` atau `recovery_code`) · `POST /auth/logout` · `GET /auth/me` (pengguna, peran, `is_manager` turunan, scope, menu)
- `POST /auth/password/forgot` · `POST /auth/password/reset`
- `POST /auth/2fa/setup` (QR + kunci teks) · `POST /auth/2fa/enable` (body: code → 10 kode pemulihan, tampil sekali) · `POST /auth/2fa/recovery-codes` (buat ulang, butuh kode TOTP)

### Tenant, pengguna, audit
- `GET/PATCH /tenant` · `GET/POST /entities` · `GET/PATCH /entities/{id}`
- `GET/POST /users` (undang) · `PATCH /users/{id}` (peran, scope, status)
- `GET /audit-logs`

### Organisasi
- `GET/POST /branches` · `GET/PATCH/DELETE /branches/{id}`
- `GET/POST /departments` · `PATCH/DELETE /departments/{id}`
- `GET/POST /positions` · `GET/POST /grades`
- `GET /org-chart`

### Karyawan
- `GET /employees` (filter: q, entity, branch, department, contract_type, status; `salary_status=missing` hanya untuk Super Admin dan Payroll Admin) · `POST /employees` (tanpa gaji; gaji lewat `/employees/{id}/salary`)
- `GET/PATCH /employees/{id}`
- `GET/POST /employees/{id}/jobs` · `GET/POST /employees/{id}/contracts`
- `GET/PUT /employees/{id}/family` · `GET/PUT /employees/{id}/tax-profile` · `GET/PUT /employees/{id}/bpjs`
- `GET/POST /employees/{id}/bank-accounts` · `GET/POST /employees/{id}/documents` (upload via presigned URL)
- `GET/POST /employees/{id}/salary` (hanya Super Admin dan Payroll Admin, baca dan tulis; HR Admin 403). Response menyertakan peringatan bila gaji pokok di bawah upah minimum cabang; simpan tetap boleh dengan `below_min_wage_reason`
- `POST /employees/{id}/reveal` (body: field) — tercatat audit
- `POST /employees/imports` (CSV) · `GET /employees/imports/{id}` (hasil validasi per baris) · `POST /employees/imports/{id}/commit`
- `GET /me/profile` · `POST /me/profile/change-requests`

### Kehadiran
- `GET/POST /work-schedules` · `GET/PUT /branches/{id}/attendance-policy` · `GET /holidays?year=` (gabungan libur platform + perusahaan) · `GET/POST /company-holidays` · `DELETE /company-holidays/{id}`
- `POST /me/consents` · `POST /me/face-enrollments` (multipart 3 foto) · `GET /me/face-enrollments/status`
- `POST /me/attendance/clock-in` · `POST /me/attendance/clock-out` (body: foto, lat, lng, accuracy, reason opsional) → hasil verifikasi wajah, jarak ke cabang, status
- `GET /me/attendance?month=2026-12` · `POST /me/attendance/corrections`
- `GET /attendance/summary` (rekap per karyawan per hari; `status` per sel: `present`/`late`/`leave`/`sick`/`business_trip`/`absent`/`holiday`/`day_off`, plus flag `outside_geofence_approved`, `missing_clock_out`, `is_manual`; filter `anomaly=late|missing_clock_out|outside_geofence|absent`) · `GET /attendance/records/{id}`

### Cuti, lembur, approval
- `GET/POST /leave-types` (`category`: `leave`/`sick`/`business_trip`) · `GET /me/leave-balances` · `GET /employees/{id}/leave-balances` · `POST /leave-balances/adjustments`
- `POST /me/leave-requests` · `GET /me/leave-requests` · `POST /me/leave-requests/{id}/cancel`
- `POST /leave-requests/preview` (hitung hari kerja, saldo setelahnya, bentrok tim)
- `POST /me/overtime-requests` · `GET /me/overtime-requests`
- `GET /approvals?status=pending&type=` (pengajuan yang langkah aktifnya milik pengguna: sebagai atasan, atau sebagai anggota pool HR sesuai scope; item yang sudah diputuskan anggota pool lain tidak lagi `pending`) · `POST /approvals/{id}/approve` · `POST /approvals/{id}/reject` (alasan wajib) · `POST /approvals/bulk-approve`
- `GET /team-calendar?from=&to=`

### Payroll
- `GET/POST /salary-components` · `PATCH /salary-components/{id}`
- `GET /payroll-runs` (termasuk total per run dari kolom plaintext) · `POST /payroll-runs` (entity, period, kind, cutoff; `thr_holiday` wajib untuk `thr`, `corrects_run_id` wajib untuk `supplementary`; duplikat `regular` atau `thr` → 409)
- `GET /payroll-runs/{id}` (ringkasan, peringatan) · `GET /payroll-runs/{id}/items` · `GET /payroll-runs/{id}/items/{itemId}` (calc_trace)
- `POST /payroll-runs/{id}/calculate` (job) · `POST /payroll-runs/{id}/submit-review` · `POST /payroll-runs/{id}/approve` · `POST /payroll-runs/{id}/lock` (body: konfirmasi periode; 409 `run_stale` bila sejak run dihitung ada run lain di entitas dan periode yang sama yang dikunci, run harus dihitung ulang) · `POST /payroll-runs/{id}/publish-payslips`
- `GET /me/payslips` · `GET /me/payslips/{id}` · `GET /me/payslips/{id}/pdf`
- `GET /me/tax-slips` · `POST /tax-slips/generate?year=`

### Laporan & dashboard
- `GET /dashboard/hr` · `GET /dashboard/me`
- `GET /reports/{code}` + `?format=xlsx|pdf` — kode: `headcount`, `attendance`, `leave`, `overtime`, `payroll_summary`, `bpjs`, `pph21`
- `GET /notifications` · `POST /notifications/{id}/read`
