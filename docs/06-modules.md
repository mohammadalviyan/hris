# 06 — Requirement per modul

Setiap modul: tujuan, aturan bisnis, dan acceptance criteria (AC) tingkat modul. AC rinci per tugas ada di [tasks.md](tasks.md).

## RBAC

| Menu | Super Admin | HR Admin | Payroll Admin | Atasan | Karyawan |
| --- | --- | --- | --- | --- | --- |
| Beranda | Dashboard HR | Dashboard HR | Dashboard HR | Beranda + ringkasan tim | Beranda karyawan |
| Karyawan | Penuh | Penuh | Lihat + gaji (tanpa dokumen pribadi, NIK/NPWP/rekening ter-mask) | Lihat tim langsung (tanpa dokumen, data sensitif ter-mask, tanpa gaji) | — |
| Organisasi | Penuh | Penuh | Lihat | Lihat bagan tim | Lihat bagan tim |
| Absensi | Penuh | Penuh | Lihat rekap | Rekap tim | Clock-in + riwayat sendiri |
| Cuti & lembur | Penuh | Penuh | Lihat cuti & lembur disetujui (di Rekap kehadiran) | Setujui tim | Ajukan + riwayat sendiri |
| Payroll | Penuh | — | Penuh (aksi run butuh scope entitas) | — | Slip sendiri |
| Laporan | Semua | HR (tanpa gaji) | Payroll & pajak | Tim | — |
| Pengaturan | Penuh + pengguna & peran | Kebijakan kehadiran & cuti | Komponen gaji | — | — |
| Log audit | Lihat | — | — | — | — |

Aturan:
- Menu tanpa akses disembunyikan; endpoint tetap menolak dengan 403.
- Nominal gaji hanya untuk Super Admin dan Payroll Admin, termasuk mengisinya, karena payroll butuh nominal untuk menghitung. HR Admin membuat karyawan tanpa gaji; Payroll Admin mengisi gaji lewat tab Gaji di detail karyawan walau menu Karyawan baginya hanya Lihat. HR Admin dan Atasan tidak melihat gaji.
- Dokumen pribadi karyawan dan `reveal` NIK, NPWP, serta nomor rekening hanya untuk Super Admin dan HR Admin (keputusan #19); setiap `reveal` tercatat di log audit. Payroll Admin dan Atasan melihat field itu ter-mask tanpa tombol Tampilkan dan tidak melihat tab Dokumen. Dokumen yang dibuat sistem dan wajib memuat identitas (slip, 1721-A1) diisi server tanpa `reveal`; peringatan payroll hanya menyebut ada/tidaknya NPWP atau rekening.
- Organisasi (keputusan #18): setiap orang hanya melihat bagian dalam jangkauannya. Bagan: Super Admin seluruh tenant; HR Admin dan Payroll Admin scope-nya ditambah tim sendiri; Atasan tim langsung; Karyawan tim sendiri, yaitu atasannya, rekan dengan atasan yang sama, bawahan langsungnya, dan dirinya. Struktur (entitas, cabang) hanya untuk admin dan dibatasi scope: entitas dalam scope entitas, cabang dalam scope cabang atau di bawah entitas dalam scope. Departemen, jabatan, dan grade adalah daftar referensi tenant tanpa data karyawan, tampil bagi pemegang `organization.view`; rentang gaji grade adalah nominal gaji, jadi hanya Super Admin dan Payroll Admin yang melihat dan mengubahnya (`organization.grade_salary.view`/`.manage`), sedangkan HR Admin mengelola nama grade tanpa pernah melihat atau mengirim rentangnya (POST/PATCH dengan field rentang tanpa izin → 403). Entitas baru sementara hanya dibuat Super Admin (`settings.company`), menunggu keputusan apakah HR Admin ber-scope entitas boleh (lihat [08](08-open-questions.md)).
- Cuti & lembur bagi Payroll Admin (keputusan #20): tidak menyetujui dan tidak mendapat menu Persetujuan. Payroll Admin membaca cuti yang disetujui (termasuk cuti tidak dibayar) dan lembur yang disetujui milik karyawan dalam scope-nya di Rekap kehadiran (T03) sebagai data input payroll, hanya baca, termasuk ekspor. Pengajuan yang menunggu, ditolak, atau dibatalkan tidak tampil baginya.
- Payroll run milik satu entitas (keputusan #21). Membuat, menghitung, mengajukan tinjau, menyetujui, mengunci, dan menerbitkan slip run, serta melihat run utuh (total per run), butuh entitas run ada di scope entitas pengguna, atau Super Admin. Payroll Admin yang hanya punya scope cabang atau departemen melihat hasil payroll dan slip karyawan dalam scope-nya di run mana pun, tanpa total run dan tanpa aksi run. Aturan yang sama berlaku untuk objek lain milik entitas: komponen gaji (`salary_components.entity_id`) dan laporan tingkat entitas (PPh 21 masa, iuran BPJS, pembuatan 1721-A1). Gaji per karyawan (tab Gaji) tetap mengikuti scope karyawan.
- Semua data area kerja dibatasi `user_scopes`. Tanpa scope = tanpa akses data area kerja (menu tetap mengikuti peran, isinya kosong dengan pesan "Lingkup data belum diatur"). Super Admin selalu semua data.
- Atasan bukan peran yang ditetapkan: siapa pun yang menjadi `manager_employee_id` di `employee_jobs` aktif otomatis mendapat menu Atasan untuk tim langsungnya, tanpa perlu scope.
- Menu Saya (data diri sendiri) selalu tersedia untuk pengguna yang tertaut ke data karyawan.

Penegakan (HRIS-005):
- Matriks di atas ditulis sekali di kode, `backend/internal/rbac/matrix.go`: setiap izin (mis. `employees.view`, `employees.salary.manage`, `settings.users`) punya daftar penerima dan menu yang dibukanya. Menu `GET /auth/me` dan penolakan endpoint memakai tabel yang sama, jadi tidak bisa berbeda. Mengubah matriks berarti mengubah dokumen ini dan `matrix.go` bersamaan.
- Penerima izin: peran tersimpan (`super_admin`, `hr_admin`, `payroll_admin`, `employee`) ditambah dua turunan: Atasan (dari relasi atasan aktif) dan Saya (pengguna yang tertaut ke data karyawan; semua izin grup Saya). Kolom Karyawan = izin Saya ditambah peran `employee` untuk bagan organisasi.
- Jangkauan baris mengikuti penerima yang memberi izin: Super Admin semua data; HR Admin dan Payroll Admin gabungan entitas, cabang, dan departemen di `user_scopes` (tanpa scope = kosong); Atasan tim langsung (`manager_employee_id` = karyawan pengguna, tanpa scope); Saya hanya data diri sendiri. Satu baris matriks boleh memperluas jangkauan satu penerima: peran `employee` pada bagan (`organization.chart`) menjangkau tim sendiri (atasan dari jabatan aktif pengguna, rekan dengan atasan itu, bawahan langsung, diri sendiri). Pengguna dengan beberapa penerima mendapat gabungannya (mis. HR Admin yang juga atasan melihat scope + tim langsung).
- Izin terkait keputusan #18–21: `organization.chart` (bagan, semua peran), `organization.view` (struktur, hanya admin), `organization.grade_salary.view`/`.manage` (rentang gaji grade: Super Admin, Payroll Admin), `employees.documents.view` dan `employees.identity.reveal` (Super Admin, HR Admin), `employees.salary.view`/`.manage` (Super Admin, Payroll Admin), `leave.view` (semua status: Super Admin, HR Admin, Atasan), `leave.approved.view` (hanya yang disetujui: Super Admin, Payroll Admin; membuka menu Rekap kehadiran), `payroll.view`/`payroll.manage` (Super Admin, Payroll Admin). Menu Persetujuan hanya dibuka oleh `approvals.decide`.
- Objek milik entitas (payroll run, komponen gaji, laporan tingkat entitas) memakai `Filter.CoversEntity` (atau `Filter.EntitySQL` untuk daftar): benar hanya untuk Super Admin atau entitas di scope entitas. Scope cabang atau departemen tidak pernah mencakup entitas, walau semua karyawan entitas ada di dalamnya.
- Operasi tanpa aturan ditolak (deny by default). 403 tidak dicatat di log audit (bukan bagian daftar di [Log audit](#log-audit)).

## Auth

- Login di subdomain perusahaan dengan email + password; Super Admin/HR/Payroll wajib 2FA TOTP.
- 2FA belum aktif pada peran admin → wajib setup saat login (QR, verifikasi kode) sebelum masuk app shell. Setelah aktif, sistem memberi 10 kode pemulihan sekali pakai (disimpan sebagai hash, tampil sekali).
- Password: 12–128 karakter, tidak sama dengan email, tanpa aturan komposisi; disimpan dengan argon2id.
- Kunci akun 15 menit setelah 5 gagal berturut-turut; terbuka otomatis atau lewat reset password. Kode 2FA atau kode pemulihan yang salah dihitung sebagai gagal login. Selama terkunci, password benar pun ditolak (423 dengan `locked_until`).
- Setelah password benar, pengguna yang butuh 2FA mendapat sesi "menunggu 2FA" yang hanya berlaku untuk langkah 2FA dan berakhir 15 menit setelah login; token sesi diganti begitu 2FA selesai.
- Sesi idle 8 jam, maksimal absolut 7 hari. "Ingat saya" hanya membuat cookie bertahan setelah browser ditutup; batas sesi tetap sama. Logout menghapus sesi di server.
- Reset password lewat tautan email berlaku 30 menit, sekali pakai; berhasil reset mengakhiri semua sesi lain. Respons permintaan reset sama untuk email terdaftar maupun tidak (email dikirim di latar belakang agar waktu respons juga sama). Tautan baru membatalkan tautan reset lama. Tautan undangan memakai endpoint yang sama untuk mengatur password pertama.
- Menu di `GET /auth/me` mengikuti matriks RBAC: menu masuk daftar bila peran punya akses apa pun (termasuk Lihat); grup Saya hanya untuk pengguna yang tertaut ke karyawan. Menu dan penegakan per endpoint dibangun dari matriks yang sama (lihat [RBAC](#rbac)).
- Tenant dan Super Admin pertama dibuat dengan `hrisctl tenant create` (lihat [02-architecture.md](02-architecture.md#operator-platform)).

## Organisasi

- Entitas (PT) punya NPWP, nomor BPJS, tingkat risiko JKK.
- Cabang punya zona waktu, koordinat, radius geofence (default 100 m), kode wilayah upah minimum.
- Departemen bertingkat; jabatan terkait departemen; grade punya rentang gaji.
- Tidak bisa menghapus cabang/departemen yang masih punya karyawan aktif.

## Data karyawan

- Nomor karyawan unik per tenant; bila kosong dibuat otomatis 5 digit berurutan (`00001`). NIK unik per tenant: karyawan yang masuk lagi diaktifkan kembali.
- Validasi: NIK 16 digit, NPWP 16 digit (NIK sebagai NPWP diperbolehkan), email unik.
- Perubahan jabatan/cabang/atasan/gaji disimpan sebagai riwayat effective-dated.
- Karyawan baru tanpa gaji berstatus "Gaji belum diatur": tampil di daftar perlu tindakan peran payroll dan sebagai peringatan payroll run. Peringatan gaji di bawah upah minimum cabang muncul di form gaji; tetap bisa disimpan dengan alasan.
- Kontrak PKWT: peringatan 30 hari sebelum berakhir (juga masa percobaan; hilang bila perpanjangan atau kontrak baru sudah dicatat); PKWT total maksimal 5 tahun termasuk perpanjangan (peringatan bila dilampaui; periode yang tumpang tindih dihitung sekali, batas 5 tahun kalender dari PKWT pertama).
- Karyawan nonaktif tetap tersimpan (tidak dihapus) demi payroll dan pajak.
- Karyawan dapat mengajukan perubahan data pribadi; HR menyetujui.
- Impor CSV (K04, HRIS-012): hanya Super Admin dan HR Admin; unggah CSV (≤ 2 MB, 2.000 baris), petakan kolom (server menebak dari judul template), validasi per baris dengan error per sel memakai aturan yang sama dengan form tambah karyawan, commit hanya baris valid, laporan hasil per baris bisa diunduh. Baris di luar scope pengguna menjadi baris tidak valid. Kolom gaji hanya untuk Super Admin (HR Admin tidak bisa memetakannya). Impor pribadi bagi pengunggahnya dan dihapus 24 jam setelah diunggah.

## Kehadiran

- Pengaturan (S02, S03 sebagian; HRIS-014) untuk Super Admin dan HR Admin (`settings.attendance_leave`). Jadwal kerja berlaku untuk seluruh tenant: hari kerja, jam masuk dan pulang (jam lokal zona waktu cabang, tanpa shift lintas tengah malam), istirahat, toleransi telat. Mengubah jadwal hanya berlaku ke depan. Kebijakan kehadiran satu per cabang dalam scope: jadwal, wajib wajah, wajib geofence (butuh titik lokasi cabang), izinkan di luar lokasi dengan alasan (hanya bila geofence wajib). Cabang tanpa kebijakan tampil "belum diatur"; perilaku clock-in di cabang itu ditetapkan HRIS-016.
- Kalender libur: libur nasional dan cuti bersama dari tabel platform (operator mengisinya per tahun dari SKB 3 Menteri, `hrisctl holidays import`), ditambah libur perusahaan per entitas atau untuk semua entitas (yang terakhir hanya Super Admin). Semua pengguna yang login membaca kalender yang berlaku baginya.
- Wajib consent biometrik sebelum daftar wajah; consent dapat dicabut (wajah dihapus, clock-in kembali butuh mode manual dengan approval).
- Consent dan pendaftaran wajah (T04, HRIS-015) hanya untuk diri sendiri; akun yang belum tertaut ke karyawan mendapat pesan untuk menghubungi admin. Teks persetujuan berversi (sekarang `biometric-v1`) menjelaskan tujuan (hanya verifikasi kehadiran), data yang diproses, lokasi penyimpanan (Indonesia), masa penyimpanan, cara mencabut, dan hak karyawan menurut UU PDP. Pendaftaran tiga pose (depan, kiri, kanan); setiap pose dinilai kualitasnya dan alasan penolakan per pose dikembalikan; ketiganya harus wajah orang yang sama. Satu templat per karyawan, daftar ulang menggantinya. Batas 10 percobaan per jam. Mencabut consent langsung menghapus templat permanen; catatan consent tetap sebagai bukti. HR melihat "Wajah belum didaftarkan" di header K02 untuk karyawan aktif yang cabangnya mewajibkan wajah.
- Clock-in: verifikasi wajah (liveness + skor kecocokan di atas ambang yang dapat dikonfigurasi) dan lokasi di dalam geofence cabang.
- Gagal wajah 3 kali → karyawan bisa mengajukan absen manual (approval atasan).
- Di luar geofence → ditolak, atau diterima sebagai `outside` dengan alasan bila kebijakan cabang mengizinkan (approval atasan).
- Simpan akurasi GPS, IP, user agent; tandai akurasi > 100 m sebagai mencurigakan.
- Status harian (satu per hari): hadir, terlambat (melebihi toleransi), cuti, sakit, dinas luar, alpa, libur, hari istirahat. Sakit dan dinas luar diajukan lewat jenis cuti berkategori `sick`/`business_trip`. Flag tambahan yang bisa muncul bersama status mana pun: di luar lokasi (disetujui), tidak clock-out, absen manual. Enum dan kode T03: [03-data-model.md](03-data-model.md#kehadiran).
- Job harian setelah akhir hari kerja (zona waktu cabang) menandai alpa dan tidak clock-out; idempoten.
- Waktu dicatat UTC; ditampilkan dalam zona waktu cabang.

## Cuti & lembur

- Setiap jenis cuti punya kategori: `leave` (cuti), `sick` (sakit), atau `business_trip` (dinas luar, tanpa kuota). Kategori menentukan status kehadiran.
- Jenis cuti default (dapat diubah tenant): dinas luar, tahunan 12 hari setelah 12 bulan kerja, sakit (lampiran surat dokter > 1 hari), melahirkan, keguguran, haid, menikah, menikahkan anak, khitanan/baptis anak, istri melahirkan/keguguran, duka keluarga, ibadah. ⚠ Durasi per jenis mengikuti UU Ketenagakerjaan/Cipta Kerja — verifikasi sebelum seed.
- Hari cuti dihitung hari kerja (tidak termasuk akhir pekan dan libur nasional/cuti bersama).
- Cuti bersama dapat dikonfigurasi memotong saldo cuti tahunan.
- Saldo dikelola lewat ledger (setiap perubahan tercatat); saldo tidak boleh negatif kecuali kebijakan mengizinkan.
- Approval berjenjang: default 1 tingkat (atasan langsung); bisa 2 tingkat (atasan → HR) per jenis.
- Tingkat HR: semua HR Admin yang lingkupnya mencakup pemohon bisa memutuskan; keputusan pertama berlaku dan tercatat siapa yang memutuskan. Tidak ada HR Admin dalam lingkup → Super Admin. Pemohon tidak bisa menyetujui pengajuannya sendiri. Pemohon tanpa atasan aktif → langsung ke tingkat HR.
- Pembatalan: sebelum disetujui bebas; sesudah disetujui butuh approval, saldo dikembalikan.
- Lembur diajukan per hari dengan jam mulai–selesai; hanya lembur disetujui yang masuk payroll (sesuai cut-off).

## Payroll

- Per entitas per periode: satu run `regular`; run `supplementary` boleh beberapa (bernomor urut, menunjuk run terkunci yang dikoreksi); satu run `thr` per hari raya.
- PPh 21 dihitung kumulatif atas semua run terkunci di periode yang sama ([05-payroll-rules.md](05-payroll-rules.md#beberapa-run-dalam-satu-periode--konfirmasi-konsultan)). Kunci ditolak bila ada run lain di periode itu yang dikunci setelah run ini dihitung.
- Status: draft → calculating → review → approved → locked → published. Hanya Payroll Admin/Super Admin; Payroll Admin hanya pada entitas di scope entitasnya ([RBAC](#rbac), keputusan #21).
- Hitung ulang hanya saat draft/review. Setelah locked, tidak ada perubahan; koreksi lewat run `supplementary`.
- Kunci butuh konfirmasi mengetik periode; tercatat audit.
- Publish menghasilkan PDF slip dan notifikasi di aplikasi; email ke karyawan hanya bila `EMAIL_ENABLED` aktif, berisi tautan ke aplikasi tanpa nominal dan tanpa lampiran.
- Aturan hitung: [05-payroll-rules.md](05-payroll-rules.md). Run menyimpan `rule_snapshot` agar dapat diaudit.
- 1721-A1 dihasilkan per tahun pajak (atau saat karyawan keluar).

## ESS

- Beranda karyawan: clock-in, saldo cuti, slip terakhir, status pengajuan.
- Slip gaji: nominal tersembunyi default, tombol tampilkan; unduh PDF.

## Laporan

- MVP: headcount, kehadiran, cuti, lembur, ringkasan payroll, BPJS, PPh 21. Ekspor xlsx dan PDF.
- Laporan dengan gaji hanya untuk peran payroll.

## Log audit

- Mencatat: login, perubahan data karyawan, gaji, rekening, peran & scope, reveal data sensitif, aksi payroll, perubahan kebijakan (termasuk `work_schedule.create/update/delete`, `attendance_policy.create/update`, `company_holiday.create/delete`).
- Tidak dapat diubah/dihapus dari aplikasi.

## Non-fungsional (AC modul)

- Desktop-first 1280 px; 1024 px baik; 375 px wajib untuk D02, T01, C02, P04.
- WCAG 2.2 AA: navigasi keyboard, fokus terlihat, tidak bergantung warna saja; uji axe di e2e tanpa temuan serious/critical.
- Bahasa Indonesia, format Rupiah `Rp12.500.000`, tanggal `4 Des 2026`, jam 24 jam.
- Email (semua jenis) tidak memuat data sensitif: tanpa nominal gaji, NIK, NPWP, rekening, atau lampiran slip. Pengiriman lewat interface `mailer.Sender`.
- Email di belakang flag konfigurasi `EMAIL_ENABLED` (env), default `false` sampai ada provider. Saat nonaktif: adapter `log` tidak mengirim apa pun; di `development` penerima, subjek, dan tautan (undangan, reset password) ditulis ke log server, di lingkungan lain hanya dicatat bahwa email dilewati, tanpa isi. `hrisctl tenant create` mencetak tautan undangan Super Admin pertama ke terminal. Unit test memakai fake mailer in-memory; test integrasi ke provider ditunda sampai provider dipilih.
- OpenTelemetry di belakang flag `OTEL_ENABLED`, default `false`: tanpa exporter dan tanpa collector atau backend di docker compose. Log `slog` JSON ke stdout tetap aktif. Instrumentasi boleh dipasang sejak awal selama tidak membutuhkan layanan tambahan saat flag nonaktif.
- Log dan telemetri tidak memuat PII: hanya id (`tenant_id`, `user_id`, `employee_id`, id entitas lain). Layanan telemetri atau email yang menyimpan data di luar Indonesia tidak dipakai.
