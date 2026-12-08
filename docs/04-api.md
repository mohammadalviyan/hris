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

## Kontrak dan codegen (HRIS-002)

- `servers` di `openapi.yaml` adalah `/`, jadi setiap path ditulis lengkap (`/api/v1/employees`). `GET /healthz` ada di luar `/api/v1`: tanpa tenant, tanpa sesi, tanpa CSRF.
- `make gen` menjalankan `go generate ./...` (oapi-codegen strict server + chi ke `backend/internal/httpapi/api.gen.go`, versi dikunci lewat baris `tool` di `backend/go.mod`) lalu `pnpm gen:api` (openapi-typescript ke `frontend/src/api/schema.gen.ts`). `make gen-check` gagal bila hasilnya beda dengan yang di-commit; CI menjalankannya.
- Semua request dicek terhadap kontrak sebelum handler jalan (parameter, body, content type). Body JSON maksimal 1 MiB; file diunggah lewat presigned URL.
- Frontend memanggil API lewat `api` dari `frontend/src/api/client.ts` (openapi-fetch). `unwrap()` melempar `ApiError` berisi problem dan `fieldErrors`.

## Error (problem+json)

Body mengikuti RFC 9457, ditambah `request_id` (sama dengan header `X-Request-Id`) dan `errors[]` untuk validasi. Pemetaan error ke status ada di satu tempat (`httpapi.ErrorWriter`). Respons 500 tidak pernah memuat pesan internal; penyebabnya dicatat di log bersama request id.

| `type` | Status | Kapan |
| --- | --- | --- |
| `urn:hris:problem:bad-request` | 400 | Body bukan JSON, body wajib kosong, content type tidak didukung |
| `urn:hris:problem:validation` | 422 | Field tidak valid; semua field dilaporkan sekaligus di `errors[]` |
| `urn:hris:problem:unauthorized` | 401 | Belum login atau sesi berakhir |
| `urn:hris:problem:invalid-credentials` | 401 | Login gagal: email atau password salah (tanpa menyebut yang mana; juga email tidak terdaftar, akun undangan, akun nonaktif) |
| `urn:hris:problem:mfa-required` | 401 | Sesi masih menunggu 2FA; hanya endpoint 2FA dan logout yang menerimanya |
| `urn:hris:problem:account-locked` | 423 | Akun terkunci setelah 5 gagal berturut-turut; body memuat `locked_until` (RFC 3339) |
| `urn:hris:problem:forbidden` | 403 | Tidak berhak: operasi di luar peran pengguna menurut matriks RBAC (title "Akses ditolak"). Tidak dicatat di log audit. Operasi Saya (`/me/...`) oleh akun yang belum tertaut ke karyawan memakai detail khusus yang meminta pengguna menghubungi admin |
| `urn:hris:problem:csrf` | 403 | Token CSRF salah atau request lintas origin |
| `urn:hris:problem:not-found` | 404 | Data atau alamat tidak ada (juga data yang tidak boleh diketahui pemanggil) |
| `urn:hris:problem:method-not-allowed` | 405 | Method salah untuk path itu |
| `urn:hris:problem:conflict` | 409 | Bertentangan dengan keadaan data |
| `urn:hris:problem:payload-too-large` | 413 | Body lebih dari 1 MiB (atau batas operasi `x-max-body-bytes`) |
| `urn:hris:problem:too-many-requests` | 429 | Terlalu banyak percobaan; header `Retry-After` (detik). Dipakai pendaftaran wajah |
| `urn:hris:problem:internal` | 500 | Bug atau gangguan |

`errors[].field` memakai path bertitik untuk body (`children.1.name`, cocok dengan nama field React Hook Form) dan nama parameter untuk query/header (`limit`). `errors[].code`: `required`, `invalid_type`, `too_short`, `too_long`, `too_small`, `too_large`, `invalid_enum`, `invalid_format`, `unknown_field`, `invalid`, `same_as_email` (password sama dengan email), `invalid_token` (tautan reset atau undangan tidak dikenal, kedaluwarsa, atau sudah dipakai), `duplicate` (nilai yang harus unik sudah dipakai, mis. NPWP entitas atau nama cabang dalam satu entitas), `below_min_wage` (gaji pokok di bawah upah minimum cabang tanpa alasan; problem membawa `min_wage`, skema `SalaryValidationProblem`). Validasi bisnis di service memakai kode yang sama atau kode baru yang ditambahkan ke daftar ini.

Problem boleh membawa anggota tambahan (RFC 9457 bagian 3.2) lewat `httpapi.Error.Extensions`, mis. `locked_until` pada `account-locked`; skema kontraknya ditulis di `openapi.yaml` (`AccountLockedProblem`).

## Sesi dan CSRF

- Cookie sesi bernama `hris_session` (dibuat HRIS-004). Cookie CSRF bernama `hris_csrf`: bisa dibaca JavaScript, `Secure`, `SameSite=Lax`, tanpa `Domain`, umur 7 hari.
- Perlindungan untuk POST, PUT, PATCH, DELETE di `/api/` punya dua lapis:
  1. `http.CrossOriginProtection` dari Go menolak request yang ditandai browser sebagai lintas origin (`Sec-Fetch-Site`, atau `Origin` yang tidak sama dengan `Host`). Subdomain tenant lain dihitung lintas origin.
  2. Header `X-CSRF-Token` harus sama dengan token yang diharapkan. Bila ada cookie sesi, token = HMAC-SHA256 berkunci token sesi (`httpapi.SessionCSRFToken`), jadi terikat ke sesi tanpa kolom tambahan di `sessions`. Bila belum login (login, lupa dan reset password), token = nilai cookie `hris_csrf` (double-submit).
- Server menyelaraskan cookie `hris_csrf` di setiap respons `/api/`. SPA selalu menyalin cookie itu ke header. Bila cookie belum ada (request tulis pertama, mis. login), client membuat token acak 43 karakter base64url, memasangnya sebagai cookie, lalu mengirimnya di header; sebelum login server hanya mencocokkan header dengan cookie.
- Saat login berhasil, HRIS-004 memanggil `httpapi.SetCSRFCookie(w, httpapi.SessionCSRFToken(sessionToken))` di respons yang sama agar token langsung pindah ke token terikat sesi. Syaratnya: nilai cookie `hris_session` adalah token sesi mentah (DB hanya menyimpan `token_hash`), karena kunci HMAC diambil dari nilai cookie itu.
- Middleware sesi (HRIS-004, `internal/auth`) berjalan setelah resolusi tenant dan sebelum CSRF, dan menolak secara default: setiap operasi di `/api/` butuh sesi lengkap kecuali yang terdaftar publik (`GET /auth/tenant`, `POST /auth/login`, `/auth/logout`, `/auth/password/forgot`, `/auth/password/reset`) atau menerima sesi yang menunggu 2FA (`/auth/2fa/verify`, `/auth/2fa/setup`, `/auth/2fa/enable`). Tanpa sesi → 401 `unauthorized`; sesi menunggu 2FA → 401 `mfa-required`. Cookie sesi yang tidak berlaku lagi dihapus di respons yang sama. Respons di `/api/v1/auth/` memakai `Cache-Control: no-store`.
- Otorisasi (HRIS-005) berjalan setelah CSRF dan sebelum validasi request: operasi yang butuh izin menjawab 403 `forbidden` bila peran pengguna tidak punya izin itu, juga bila body-nya tidak valid. Aturan setiap operasi ada di `backend/internal/rbac/operations.go` dengan kunci nama operasi seperti di kode hasil generate (`operationId` `getMe` → `GetMe`); operasi baru di kontrak wajib menambah aturannya di perubahan yang sama, dan operasi yang memeriksa izin wajib mencantumkan respons `403`.
- Setelah 2FA berhasil (`/auth/2fa/verify`, atau `/auth/2fa/enable` saat setup wajib) token sesi diganti, jadi `hris_session` dan `hris_csrf` dipasang ulang. Logout menghapus `hris_session` dan memasang `hris_csrf` acak baru.
- Kedua cookie memakai `Secure`. Chrome dan Firefox menganggap `http://{slug}.localhost` aman sehingga menyimpannya; Safari belum diuji, jadi pakai Chrome atau Firefox untuk dev lokal bila cookie tidak tersimpan.

## Endpoint

### Auth & sesi
- `GET /auth/tenant` (publik: slug dan nama perusahaan untuk A01; subdomain tidak dikenal → 404)
- `POST /auth/login` (body: email, password, remember) → `next`: `done` | `mfa_verify` | `mfa_setup`; 401 `invalid-credentials`, 423 `account-locked` · `POST /auth/2fa/verify` (body: tepat satu dari `code` atau `recovery_code`) → 204 · `POST /auth/logout` → selalu 204 · `GET /auth/me` (pengguna, peran, `is_manager` turunan, scope, menu)
- `POST /auth/password/forgot` → selalu 202 tanpa body · `POST /auth/password/reset` (body: token, password) → 204. Menerima token reset (`/atur-ulang-password#token=`, 30 menit) maupun token undangan (`/undangan#token=`, 7 hari); undangan membuat pengguna `active`. Berhasil → semua sesi pengguna diakhiri, kunci akun dibuka
- `POST /auth/2fa/setup` (QR PNG data URI + kunci teks base32 + URI `otpauth://`) · `POST /auth/2fa/enable` (body: code → 10 kode pemulihan, tampil sekali) · `POST /auth/2fa/recovery-codes` (buat ulang, butuh kode TOTP)
- Sesi yang menunggu 2FA (setelah password benar, `next` ≠ `done`) berakhir 15 menit setelah login dan tidak bisa dilanjutkan setelah halaman dimuat ulang: SPA kembali ke A01

### Tenant, pengguna, audit
- `GET/PATCH /tenant` (profil perusahaan S01: nama tampilan, zona waktu bawaan; disimpan di `company_profiles`, tabel platform `tenants` tetap hanya-baca) · `GET/POST /entities` · `GET/PATCH /entities/{id}` · `POST /entities/{id}/reveal` (NPWP entitas, diaudit). Membuat entitas sementara hanya Super Admin
- `GET/POST /users` (undang) · `PATCH /users/{id}` (peran, scope, status)
- `GET /audit-logs`

### Organisasi
- `GET/POST /branches` · `GET/PATCH/DELETE /branches/{id}`
- `GET/POST /departments` · `PATCH/DELETE /departments/{id}`
- `GET/POST /positions` · `PATCH/DELETE /positions/{id}` · `GET/POST /grades` · `PATCH/DELETE /grades/{id}` (rentang gaji grade hanya untuk `organization.grade_salary.*`)
- `GET /min-wage-regions` (daftar hanya-baca wilayah upah minimum dari tabel platform, nominal yang berlaku hari ini)
- Daftar organisasi kecil sehingga tanpa paginasi: `{ items }` tanpa `next_cursor`. `PATCH`: field yang tidak dikirim tetap, `null` mengosongkan field opsional, body `{}` → 422. Hapus yang masih dipakai karyawan aktif atau data lain → 409 dengan `detail` yang menjelaskan sebabnya
- `GET /org-chart` (orang sesuai jangkauan `organization.chart`: Super Admin semua, admin scope + tim sendiri, Atasan tim langsung, Karyawan atasan + rekan seatasan + bawahan langsung; keputusan #18). Entitas dan cabang hanya untuk pemegang `organization.view`, dibatasi scope

### Karyawan
- Jangkauan: setiap baca dan tulis satu karyawan dicek terhadap jabatan yang berlaku hari ini dengan `Subject.Filter` izin operasinya (daftar memakai filter yang sama di SQL). Karyawan di luar jangkauan → 404, bukan 403.
- `GET /employees` (filter: q, entity_id, branch_id, department_id, contract_type, status; sort; 25 per halaman dengan `next_cursor` dan `total`; cursor hanya berlaku untuk filter dan sort yang sama, selain itu 422 di `cursor`; `salary_status=missing|set` hanya untuk Super Admin dan Payroll Admin, peran lain 403) · `POST /employees` (tanpa gaji: field tak dikenal → 422 `unknown_field`; jabatan awal berlaku sejak `join_date`, kontrak awal wajib)
- `GET/PATCH /employees/{id}` (detail K02 dengan `current_job`, `current_contract`, `warnings`, `missing_fields`, `access`; PATCH menonaktifkan dengan `status` + `end_date`)
- `GET/POST /employees/{id}/jobs` · `GET/POST /employees/{id}/contracts` (respons membawa `warnings`) · `POST /employees/{id}/contracts/{contractId}/download`
- `GET/PUT /employees/{id}/family` · `GET/PUT /employees/{id}/tax-profile` (per `effective_from`) · `GET/PUT /employees/{id}/bpjs`
- `GET/POST /employees/{id}/bank-accounts` · `PATCH/DELETE /employees/{id}/bank-accounts/{accountId}` (rekening pertama otomatis utama; menghapus rekening utama selagi ada rekening lain → 409)
- Unggah file dua langkah: `POST /employees/{id}/uploads` memberi URL PUT presigned (15 menit, ukuran dan content type ditandatangani, PDF/JPG/PNG ≤ 10 MB, foto JPG/PNG ≤ 2 MB), klien mengirim file langsung ke object storage, lalu memakai `object_key` di `POST /employees/{id}/documents`, `POST /employees/{id}/contracts` (`document_object_key`), atau `PATCH /employees/{id}` (`photo_object_key`). Server memeriksa objek sudah ada dengan ukuran yang sama sebelum mencatatnya. Tanpa object storage terkonfigurasi operasi file → 503.
- `GET/POST /employees/{id}/documents` · `DELETE /employees/{id}/documents/{documentId}` · `POST /employees/{id}/documents/{documentId}/download` (URL GET presigned 5 menit, `Cache-Control: no-store`, diaudit). Dokumen pribadi dan dokumen kontrak hanya Super Admin dan HR Admin
- `GET/POST /employees/{id}/salary` (hanya Super Admin dan Payroll Admin, baca dan tulis; HR Admin 403). Response menyertakan peringatan bila gaji pokok di bawah upah minimum cabang; simpan tetap boleh dengan `below_min_wage_reason`, tanpa alasan → 422 `below_min_wage`. Upah minimum diambil dari wilayah cabang jabatan yang berlaku pada `effective_from`; bila nominal belum ada (#23) pemeriksaan dilewati dan `min_wage.status` = `unavailable`/`no_region` dengan peringatan `min_wage_unavailable`
- `GET /employees/{id}/history` (tab Riwayat perubahan K02, HRIS-010): entri log audit karyawan, terbaru dulu, paginasi cursor (`at`, `id`). Izin dan jangkauan sama dengan detail (`employees.view`; di luar jangkauan 404). Entri: pelaku (nama karyawan pengguna, email bila belum tertaut, "Sistem" tanpa pengguna), `action` + `label`, `detail`, dan `changes[]` (`field`, `label`, `kind` `text`/`date`/`sensitive`, `before`, `after`) hasil beda snapshot. Hanya field yang terdaftar di `employee/history.go` yang dikirim; NIK, NPWP, rekening hanya ter-mask; `reveal` dan unduhan tanpa nilai. Entri gaji hanya untuk `employees.salary.view`, entri dokumen dan field `contract.document` hanya untuk `employees.documents.view`
- `POST /employees/{id}/reveal` (body: field `nik`/`npwp`/`bank_account`) — hanya Super Admin dan HR Admin (`employees.identity.reveal`, keputusan #19), tercatat audit; peran lain 403
- Draf form K03 (HRIS-011): `GET /employee-drafts` (draf milik pemanggil yang belum kedaluwarsa, terbaru diubah dulu, tanpa `payload`, tanpa paginasi; `?employee_id=` untuk draf ubah satu karyawan) · `POST /employee-drafts` (`employee_id` opsional untuk draf ubah, `step` 1–4, `title` ≤ 200, `payload` objek JSON) · `GET /employee-drafts/{id}` (dengan `payload`, `Cache-Control: no-store`) · `PUT /employee-drafts/{id}` (ganti `step`, `title`, `payload`; masa berlaku 30 hari sejak simpan) · `DELETE /employee-drafts/{id}`. Hanya `employees.manage` (Super Admin, HR Admin), peran lain 403. Draf pribadi: draf pengguna lain atau yang kedaluwarsa → 404, juga bagi Super Admin. `payload` buram bagi server dan disimpan terenkripsi: lebih dari 64 KiB → 422 `too_large` di `payload`; langkah Gaji di kunci teratas `payload.salary`, dari pemanggil tanpa `employees.salary.manage` (HR Admin) → 422 `unknown_field` di `payload.salary` (ditolak, bukan dibuang diam-diam), dan dibuang saat dibaca bila pemanggil tidak lagi memegang izin itu. Draf ubah: karyawan harus dalam jangkauan `employees.manage` (selain itu 422 `invalid` di `employee_id`); bila karyawan keluar dari jangkauan, drafnya tidak tampil dan dibuka → 404, tapi masih bisa dihapus. Draf ubah kedua untuk karyawan yang sama atau lebih dari 20 draf aktif → 409. `POST /employees` tidak berubah (tanpa `draft_id`): klien menghapus draf setelah simpan berhasil. Audit `employee_draft.create` dan `employee_draft.delete` tanpa isi form dan tanpa `employee_id` audit (tidak tampil di riwayat karyawan); simpan langkah tidak diaudit
- Impor CSV K04 (HRIS-012): `GET /employees/imports/template` (kolom template: `field`, judul Indonesia, wajib, format, contoh; tanpa kolom gaji bagi yang tidak memegang `employees.salary.manage`; klien membuat file template: BOM + judul dipisah `;`) · `POST /employees/imports` (`multipart/form-data`, part `file`) · `GET /employees/imports/{id}` (semua baris, tanpa paginasi, `Cache-Control: no-store`) · `PUT /employees/imports/{id}/mapping` (`columns: [{index, field|null}]`, pengganti penuh, validasi ulang) · `POST /employees/imports/{id}/commit` · `DELETE /employees/imports/{id}`. Hanya `employees.manage` (Super Admin, HR Admin), peran lain 403. Impor pribadi bagi pengunggahnya (pengguna lain 404, juga Super Admin) dan berlaku 24 jam (diperpanjang 24 jam saat commit dimulai, agar laporan masih bisa diunduh).
  - File: UTF-8 dengan atau tanpa BOM, pemisah `,` atau `;` (dideteksi dari baris judul; baris pertama `sep=;` dari Excel dihormati), paling besar 2 MiB, 2.000 baris data, 60 kolom, sel ≤ 1.000 karakter. Baris kosong dilewati, baris pendek diisi sel kosong. Error 422 di `file`: `too_large`, `required` (kosong atau tanpa baris data), `invalid_format` (bukan UTF-8, judul kosong atau ganda, kutip rusak, sel tambahan berisi). Body > 2 MiB + 64 KiB → 413: batas body per operasi lewat ekstensi `x-max-body-bytes` di kontrak (operasi lain tetap 1 MiB). File asli tidak pernah disimpan; hanya baris yang sudah dibaca, terenkripsi. Paling banyak 5 impor aktif per pengguna (409).
  - Pemetaan: server menebak dari judul kolom (judul template, nama field, atau alias; tanpa beda huruf besar, spasi, tanda baca); kolom gaji tidak pernah ditebak untuk HR Admin dan dipetakan manual → 422 `unknown_field` di `columns.N.field`. Selama ada field wajib yang belum dipetakan status `needs_mapping` (`missing_fields`), baris `pending`; setelah lengkap semua baris divalidasi (status `validated`).
  - Validasi per sel dengan aturan `POST /employees` plus kolom tambahan: referensi entitas (nama legal), cabang (dalam entitas itu), departemen, jabatan, grade dicari dari nama; entitas/cabang/departemen di luar scope `employees.manage` → `out_of_scope` di sel itu (baris tidak valid, bukan 403); NIK 16 digit, notasi ilmiah Excel atau kurang dari 16 digit → `nik_mangled`; tanggal `YYYY-MM-DD`, `DD/MM/YYYY`, `DD-MM-YYYY`; nilai pilihan dalam Bahasa Indonesia atau kode API (L/P, Kawin, PKWT/kontrak, 5/6); NPWP 15 digit lama diberi awalan `0`; kode bank yang kehilangan nol di depan dilengkapi; rupiah `12500000`, `12.500.000`, `Rp 12.500.000`. Kode error sel: `required`, `too_long`, `invalid_format`, `invalid_enum`, `invalid`, `duplicate` (dipakai karyawan lain di tenant), `duplicate_in_file` (NIK, email, nomor karyawan, NPWP sama dengan baris lain; semua baris yang sama ditandai), `not_found`, `ambiguous`, `out_of_scope`, `nik_mangled`, `manager_invalid` (baris atasan di file tidak valid atau gagal disimpan), `below_min_wage`, `unknown_field` (gaji tanpa izin), `save_failed` (field `row`). Atasan = nomor karyawan aktif yang sudah ada atau baris lain di file; rantai atasan yang berputar di file tidak valid.
  - Respons: `values` berisi sel apa adanya untuk field yang dipetakan; NIK, NPWP, nomor rekening ter-mask; gaji pokok selalu `null`. Pesan error tidak pernah memuat nilai sel. Laporan hasil yang bisa diunduh dibuat klien dari respons `GET`.
  - Commit: 202 dengan status `committing`, lalu klien memanggil `GET` sampai `committed`; saat `committed` → 200 dengan hasil yang sama (idempoten); `needs_mapping` atau tanpa baris `valid` → 409; mapping saat atau setelah commit → 409, hapus saat `committing` → 409 (setelah `committed` boleh; karyawan yang sudah dibuat tetap ada). Commit berjalan di latar belakang proses API dengan lease (`commit_lease_until`, 2 menit, diperpanjang tiap 40 detik). Proses mati atau restart → status tetap `committing` sampai lease habis, lalu panggilan commit berikutnya melanjutkan (202). Baris divalidasi ulang di awal setiap run (yang tidak lolos → `failed` dengan error sel), lalu setiap baris dibuat dalam transaksinya sendiri lewat jalur yang sama dengan `POST /employees` (plus profil pajak, rekening, gaji bila terisi; tanggal berlaku = tanggal masuk) dan ditandai `created` di transaksi yang sama, dengan baris dikunci lebih dulu, jadi tidak ada karyawan yang dibuat dua kali walau dua run berjalan bersamaan. Baris atasan dalam file dibuat lebih dulu. Satu baris gagal tidak membatalkan baris lain. Audit: `employee.create` (dan pajak/rekening/gaji) per karyawan, plus satu `employee_import.commit` berisi jumlah baris tanpa isi file. Run pindah ke job River setelah worker menjalankan River (lihat [08](08-open-questions.md)).
- `GET /me/profile` · `POST /me/profile/change-requests`

### Kehadiran
- Pengaturan S02/S03 (HRIS-014), semua dengan `settings.attendance_leave` (Super Admin, HR Admin) kecuali `GET /holidays`:
  - `GET/POST /work-schedules` · `PUT/DELETE /work-schedules/{id}`. PUT pengganti penuh. Jam `HH:MM` lokal, hari ISO (1 = Senin); hari diurutkan dan ganda dibuang. 422: nama ganda (`duplicate`), `end_time` tidak setelah `start_time`, istirahat tidak lebih pendek dari rentang kerja, di luar batas. Respons memuat `branch_count`. Hapus jadwal yang masih dipakai kebijakan cabang → 409. Mengubah jadwal tidak mengubah kehadiran yang sudah tercatat.
  - `GET /attendance-policies` (semua cabang dalam scope, `policy: null` bila belum diatur) · `GET/PUT /branches/{id}/attendance-policy` (pengganti penuh, satu per cabang; cabang di luar scope → 404). `require_geofence` tanpa titik lokasi cabang → 422; `allow_outside_with_reason` tanpa `require_geofence` → 422. `PATCH /branches/{id}` yang mengosongkan titik lokasi saat kebijakannya mewajibkan geofence → 422 di `latitude`.
  - `GET /holidays?year=&entity_id=` untuk semua pengguna yang login: libur nasional dan cuti bersama dari tabel platform ditambah libur perusahaan yang berlaku untuk semua entitas atau entitas yang terlihat (entitas dalam scope, entitas cabang dalam scope, atau entitas penugasan sendiri), diurutkan per tanggal (platform lebih dulu pada tanggal sama). `entity_id` mempersempit ke satu entitas yang terlihat (lainnya → 422). Tahun di luar 2000–2100 → 422.
  - `GET/POST /company-holidays?year=` · `DELETE /company-holidays/{id}`. Libur untuk semua entitas (`entity_id` null) hanya dibuat dan dihapus Super Admin (lainnya 422 saat membuat, 403 saat menghapus); entitas harus dalam scope. Tanggal dan entitas sama → 422 `duplicate` di `date`.
- Consent dan pendaftaran wajah T04 (HRIS-015), semua untuk akun yang tertaut ke karyawan (izin Saya `me.clock_in`):
  - `GET /consent-texts/biometric`: teks persetujuan yang berlaku (`version`, judul, bagian). `POST /me/consents` `{kind: biometric, text_version, accepted: true}` → 201 consent baru, 200 bila sudah ada consent aktif (tidak mencatat ulang); `text_version` bukan versi berlaku → 422 `invalid` (klien memuat ulang teks). IP dan user agent dicatat sebagai bukti. `POST /me/consents/biometric/revoke` → 200, templat wajah dihapus permanen di transaksi yang sama; tanpa consent aktif → 409.
  - `POST /me/face-enrollments` multipart, part `front`, `left`, `right` (JPEG, PNG, atau WebP, ≤ 2 MiB per foto, sisi pendek ≥ 320 px; body ≤ `x-max-body-bytes` 6.356.992 → selebihnya 413). Tanpa consent aktif → 409. Part hilang → 422 `required`. Foto ditolak → 422 `FaceEnrollmentProblem` dengan `poses[]` per pose (`accepted`, `quality`, `issues[]`): `too_large`, `invalid_format`, `too_small`, `too_dark`, `too_bright`, `blurry`, `no_face`, `multiple_faces`, `face_too_small`, `face_not_centered`, `wrong_pose`, `different_person`, juga di `errors[]` per part. Sukses → 201 status + `poses[]`; daftar ulang mengganti templat lama. 10 percobaan per 60 menit per karyawan, termasuk yang ditolak → 429 + `Retry-After`. Provider tidak dikonfigurasi → 503. Foto tidak pernah disimpan.
  - `GET /me/face-enrollments/status` (`Cache-Control: no-store`): consent aktif, versi teks yang berlaku, terdaftar atau belum, waktu dan kualitas, `attempts_remaining`, `attempts_reset_at`. Templat tidak pernah dikirim.
  - Audit: `consent.grant`, `consent.revoke`, `face_enrollment.create`, `face_enrollment.replace`, `face_enrollment.delete`, tanpa data gambar atau templat.
  - K02: `GET /employees/{id}` memuat peringatan `face_not_enrolled` untuk karyawan aktif tanpa templat aktif bila kebijakan cabangnya mewajibkan wajah (cabang tanpa kebijakan dianggap wajib).
- `POST /me/attendance/clock-in` · `POST /me/attendance/clock-out` (body: foto, lat, lng, accuracy, reason opsional) → hasil verifikasi wajah, jarak ke cabang, status
- `GET /me/attendance?month=2026-12` · `POST /me/attendance/corrections`
- `GET /attendance/summary` (rekap per karyawan per hari; `status` per sel: `present`/`late`/`leave`/`sick`/`business_trip`/`absent`/`holiday`/`day_off`, plus flag `outside_geofence_approved`, `missing_clock_out`, `is_manual`; filter `anomaly=late|missing_clock_out|outside_geofence|absent`) · `GET /attendance/records/{id}`. Pemegang `leave.approved.view` saja (Payroll Admin) membaca rekap yang sama plus cuti disetujui (termasuk tidak dibayar) dan lembur disetujui per karyawan dalam scope untuk rentang cut-off; pengajuan yang belum atau tidak disetujui tidak dikirim (keputusan #20). Bentuk respons ditetapkan HRIS-018

### Cuti, lembur, approval
- `GET/POST /leave-types` (`category`: `leave`/`sick`/`business_trip`) · `GET /me/leave-balances` · `GET /employees/{id}/leave-balances` · `POST /leave-balances/adjustments`
- `POST /me/leave-requests` · `GET /me/leave-requests` · `POST /me/leave-requests/{id}/cancel`
- `POST /leave-requests/preview` (hitung hari kerja, saldo setelahnya, bentrok tim)
- `POST /me/overtime-requests` · `GET /me/overtime-requests`
- `GET /approvals?status=pending&type=` (pengajuan yang langkah aktifnya milik pengguna: sebagai atasan, atau sebagai anggota pool HR sesuai scope; item yang sudah diputuskan anggota pool lain tidak lagi `pending`) · `POST /approvals/{id}/approve` · `POST /approvals/{id}/reject` (alasan wajib) · `POST /approvals/bulk-approve`
- `GET /team-calendar?from=&to=`

### Payroll
- Scope (keputusan #21): operasi tulis run dan komponen gaji, serta total per run, hanya bila entitasnya tercakup (`Filter.CoversEntity`: Super Admin atau scope entitas). Scope cabang/departemen saja: `GET /payroll-runs` memuat run yang punya item karyawan dalam scope, tanpa total; item hanya karyawan dalam scope; aksi run 403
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
