# 09 — Spesifikasi UI

Salinan dokumen [HRIS MVP — Spesifikasi UI untuk Wireframe & Frontend](https://claude.ai/artifact/4BGmAVkMWPbpA8RRo9vgjz) per 4 Des 2026, ditambah keputusan 5 Des 2026 (A01, A02, pemilih entitas/cabang). File ini yang berlaku bila berbeda dengan dokumen di claude.ai. Bagian "Prompt untuk Claude Design" tidak disalin.

Token visual ada di [design/tokens.json](design/tokens.json), ringkasan design system di [design/README.md](design/README.md), wireframe per layar di [07-ui-screens.md](07-ui-screens.md).

## Konteks produk dan prinsip desain

Dokumen ini adalah brief untuk membuat wireframe dan frontend **web** HRIS MVP: 30 layar untuk 5 peran, dalam Bahasa Indonesia, desktop-first. Dasar keputusan produk ada di dokumen [HRIS — Riset & Breakdown Kebutuhan](https://claude.ai/artifact/T6KLut2JcXawfbJrpBLzAD).

| Aspek | Ketentuan |
| --- | --- |
| Produk | SaaS HRIS untuk perusahaan perkantoran di Indonesia, > 200 karyawan, multi-entitas (PT) dan multi-cabang |
| Cakupan MVP | Core HR, struktur organisasi, absensi wajah + lokasi, cuti & izin, lembur, payroll (hitung & slip), ESS, laporan dasar, pengaturan |
| Di luar MVP | Disbursement & integrasi bank, reimbursement, rekrutmen, kinerja, aplikasi mobile native — jangan digambar, tetapi sisakan tempat menu yang wajar |
| Perangkat | Desktop-first: 1280 px penuh, 1024 px tetap baik. 375 px (HP) wajib untuk alur karyawan: clock-in, ajukan cuti, lihat slip |
| Bahasa | Bahasa Indonesia, sentence case, tanpa titik di label/tombol. Tombol = kata kerja + objek ("Ajukan cuti", "Kunci payroll"), tidak pernah "OK" |
| Format | Rupiah Rp12.500.000, tanggal 4 Des 2026, jam 24-jam 08:05, zona waktu WIB/WITA/WIT mengikuti cabang |
| Aksesibilitas | Target WCAG 2.2 AA: fokus terlihat, tidak mengandalkan warna saja, semua kontrol bisa dipakai dengan keyboard |

Prinsip desain:

1. **Tenang dan padat informasi.** Pengguna HR membuka aplikasi seharian; utamakan tabel yang mudah dipindai daripada kartu dekoratif.
2. **Bingkai stabil.** Sidebar, header, dan pemilih entitas/cabang selalu di tempat yang sama di semua halaman.
3. **Setiap angka bisa ditelusuri.** Nilai payroll, saldo cuti, dan jam lembur bisa diklik untuk melihat asal hitungannya.
4. **Aksi berisiko jelas dan bisa dibatalkan.** Mengunci payroll dan menghapus data memakai konfirmasi yang menyebut dampaknya, bukan "Apakah Anda yakin?".
5. **Empat state di setiap container.** Setiap halaman, tabel, form, dan dialog punya tampilan loading, kosong, siap, dan error, plus peringatan bila ada risiko.

## Peran dan hak akses

Ada 5 peran. Setiap orang selalu juga **Karyawan** (punya menu "Saya"); peran lain menambah menu. Menu yang tidak boleh diakses disembunyikan, bukan dinonaktifkan.

| Menu | Super Admin | HR Admin | Payroll Admin | Atasan | Karyawan |
| --- | --- | --- | --- | --- | --- |
| Beranda | Dashboard HR | Dashboard HR | Dashboard HR | Beranda karyawan + ringkasan tim | Beranda karyawan |
| Karyawan | Penuh | Penuh | Lihat + gaji (tanpa dokumen pribadi, NIK/NPWP/rekening ter-mask) | Lihat tim langsung (tanpa dokumen, data sensitif ter-mask, tanpa gaji) | — |
| Organisasi | Penuh | Penuh | Lihat | Lihat bagan tim | Lihat bagan tim |
| Absensi | Penuh | Penuh | Lihat rekap | Rekap tim | Clock-in + riwayat sendiri |
| Cuti & lembur | Penuh | Penuh | Lihat cuti & lembur disetujui (di Rekap kehadiran) | Setujui tim | Ajukan + riwayat sendiri |
| Payroll | Penuh | — | Penuh (aksi run butuh scope entitas) | — | Slip sendiri |
| Laporan | Semua | HR (tanpa gaji) | Payroll & pajak | Tim | — |
| Pengaturan | Penuh, termasuk pengguna & peran | Kebijakan kehadiran & cuti | Komponen gaji | — | — |
| Log audit | Lihat | — | — | — | — |

Aturan tampilan data sensitif:

- Nominal gaji hanya tampil untuk Super Admin dan Payroll Admin; peran lain melihat •••••• tanpa tombol untuk membuka. Hanya dua peran itu yang mengisi gaji.
- NIK, NPWP, dan nomor rekening tampil ter-masking (3174••••••••0012). Tombol "Tampilkan" (tercatat di log audit) dan tab Dokumen hanya untuk Super Admin dan HR Admin; Payroll Admin dan Atasan melihat nilai ter-mask tanpa tombol.
- Semua data area kerja dibatasi lingkup entitas/cabang/departemen pengguna; Atasan melihat tim langsung. Bagan organisasi menampilkan tim sendiri bagi Karyawan (atasan, rekan seatasan, bawahan langsung).
- Payroll run dikerjakan per entitas: tombol aksi run dan total run hanya tampil bila entitas run ada di lingkup entitas pengguna (atau Super Admin).

## Arsitektur informasi

Diagram peta navigasi (2 grup menu, 14 menu) ada di dokumen claude.ai. Isi menunya: [07-ui-screens.md](07-ui-screens.md#navigasi).

Sidebar punya dua grup: "Saya" selalu tampil untuk semua orang, sedangkan grup area kerja hanya menampilkan menu yang diizinkan peran (lihat matriks di atas). A01 Masuk dan A02 Atur ulang password berada di luar app shell.

Pemilih entitas/cabang di header menentukan data mana yang tampil di area kerja (mis. hanya PT Nusantara Digital cabang Bandung). Pilihan terakhir disimpan di browser (`localStorage`, kunci per id pengguna), jadi tetap terpilih saat halaman dimuat ulang, tetapi tidak ikut ke perangkat lain. Pilihan hanya mempersempit tampilan; server tetap menegakkan lingkup pengguna. Bila pilihan tersimpan sudah tidak ada di lingkup pengguna, pemilih kembali ke "Semua entitas".

## Inventaris layar

MVP terdiri dari 30 layar. Kerjakan **P0 (14 layar)** dulu: itu sudah mencakup alur inti karyawan, atasan, HR, dan payroll dari ujung ke ujung.

| ID | Layar | Peran | Tujuan | Prioritas |
| --- | --- | --- | --- | --- |
| A01 | Masuk | Semua | Login email + password, 2FA untuk admin | P0 |
| A02 | Atur ulang password | Semua | Minta tautan reset, buat password baru | P1 |
| D01 | Dashboard HR | Super Admin, HR, Payroll | Ringkasan hari ini dan hal yang butuh tindakan | P0 |
| D02 | Beranda karyawan | Semua | Clock-in, saldo cuti, slip terakhir, status pengajuan | P0 |
| K01 | Daftar karyawan | HR, Atasan | Cari, filter, dan buka karyawan | P0 |
| K02 | Detail karyawan | HR, Atasan | Semua data satu karyawan dalam tab | P0 |
| K03 | Tambah / ubah karyawan | HR | Form bertahap data pribadi, pekerjaan, kontrak, gaji | P0 |
| K04 | Impor karyawan | HR | Unggah CSV, petakan kolom, perbaiki error baris | P1 |
| O01 | Struktur organisasi | HR (kelola), semua (bagan sesuai jangkauan) | Kelola entitas, cabang, departemen, jabatan & grade; bagan organisasi | P1 |
| T01 | Clock-in / clock-out | Karyawan | Verifikasi wajah + lokasi lalu catat kehadiran | P0 |
| T02 | Kehadiran saya | Karyawan | Riwayat per bulan, ajukan koreksi absen | P1 |
| T03 | Rekap kehadiran | HR, Atasan, Payroll (baca) | Tabel kehadiran per orang per hari, anomali; cuti & lembur disetujui sebagai input payroll | P0 |
| T04 | Daftarkan wajah | Karyawan | Consent data biometrik + rekam wajah pertama | P0 |
| C01 | Cuti & lembur saya | Karyawan | Saldo cuti, daftar pengajuan dan statusnya | P1 |
| C02 | Ajukan cuti | Karyawan | Panel samping: jenis, tanggal, alasan, lampiran | P0 |
| C03 | Ajukan lembur | Karyawan | Panel samping: tanggal, jam mulai–selesai, alasan | P1 |
| C04 | Persetujuan | Atasan, HR | Kotak masuk pengajuan cuti, lembur, koreksi absen | P0 |
| C05 | Kalender tim | Atasan, HR | Siapa cuti kapan, hari libur nasional | P1 |
| P01 | Daftar payroll | Payroll | Periode payroll dan statusnya, buat run baru | P0 |
| P02 | Detail payroll run | Payroll | Tinjau hasil hitung, peringatan, setujui, kunci, terbitkan slip | P0 |
| P03 | Rincian gaji karyawan | Payroll | Jejak hitung satu orang: komponen, BPJS, PPh 21 | P1 |
| P04 | Slip gaji saya | Karyawan | Daftar slip per bulan, lihat & unduh PDF | P0 |
| P05 | Komponen gaji | Payroll | Kelola tunjangan/potongan dan sifat pajaknya | P1 |
| L01 | Laporan | Sesuai peran | Pilih laporan, filter, ekspor Excel/PDF | P1 |
| S01 | Profil perusahaan | Super Admin | Data entitas: NPWP, nomor BPJS, alamat, logo | P1 |
| S02 | Kebijakan kehadiran | HR | Jam kerja, toleransi telat, geofence per cabang | P1 |
| S03 | Kebijakan cuti & hari libur | HR | Jenis cuti, kuota, akrual, kalender libur | P1 |
| S04 | Pengguna & peran | Super Admin | Undang pengguna, tetapkan peran dan lingkup data | P1 |
| S05 | Log audit | Super Admin | Siapa mengubah apa dan kapan | P1 |
| E01 | Profil saya | Karyawan | Lihat data diri, ajukan perubahan (disetujui HR) | P1 |

## Spesifikasi layar P0

Setiap layar P0 dirinci di bawah. Layar P1 cukup mengikuti pola yang sama (tabel + filter, form di panel samping) dan tujuan di Inventaris layar.

### A01 Masuk

- **Alamat:** halaman dibuka di subdomain perusahaan (`{slug}.<domain>`, dev: `{slug}.localhost`). Subdomain yang tidak dikenal menampilkan "Perusahaan tidak ditemukan" dengan tautan ke halaman utama produk.
- **Tata letak:** kartu login di tengah, logo produk, nama perusahaan (dari tenant), tanpa sidebar.
- **Field:** Email kerja, Password (tombol tampilkan), Ingat saya. Tanpa "Ingat saya" cookie sesi hilang saat browser ditutup; dengan "Ingat saya" cookie bertahan sampai sesi berakhir (idle 8 jam, maksimal 7 hari).
- **Langkah 2FA (Super Admin, HR Admin, Payroll Admin):**
  - Sudah aktif → field kode 6 digit dari aplikasi authenticator, tautan "Pakai kode pemulihan" (field berganti ke kode pemulihan).
  - Belum aktif → wajib setup sebelum masuk app shell: QR + kunci teks untuk disalin, field kode 6 digit untuk verifikasi, lalu tampilkan 10 kode pemulihan sekali saja dengan tombol Unduh dan Salin, dan kotak centang "Saya sudah menyimpan kode pemulihan" sebelum lanjut.
- **Aksi:** Masuk · Lupa password.
- **State:** salah email atau password → pesan di atas form tanpa menyebut mana yang salah, email tetap terisi · kode 2FA salah → pesan di bawah field, kode dikosongkan · akun terkunci setelah 5 kali gagal → jelaskan bahwa akun terbuka otomatis 15 menit lagi (sebut jamnya) atau lewat Lupa password · loading pada tombol (tombol tidak dinonaktifkan) · error jaringan → banner dengan Coba lagi, isian tidak hilang.

### A02 Atur ulang password

- **Langkah 1 (minta tautan):** field Email kerja, aksi Kirim tautan. Hasil selalu sama, ada atau tidak akunnya: "Bila email terdaftar, tautan dikirim. Tautan berlaku 30 menit."
- **Langkah 2 (dari tautan email):** Password baru dan Ulangi password, dengan aturan tampil di bawah field: minimal 12 karakter, maksimal 128, tidak sama dengan email. Aksi Simpan password.
- **Setelah berhasil:** semua sesi lain pengguna itu diakhiri; arahkan ke A01 dengan toast "Password diperbarui. Silakan masuk."
- **State:** tautan kedaluwarsa atau sudah dipakai → pesan + tombol Minta tautan baru · password tidak memenuhi aturan → error di bawah field + ringkasan saat simpan · loading pada tombol.

### D01 Dashboard HR

- **Atas:** pemilih entitas/cabang + tanggal hari ini.
- **Baris angka (4 kartu kecil):** Hadir hari ini (mis. 212/240), Terlambat, Cuti hari ini, Belum clock-in. Setiap kartu bisa diklik ke T03 dengan filter terpasang.
- **Perlu tindakan:** daftar pengajuan menunggu (cuti, lembur, koreksi absen), kontrak PKWT habis ≤ 30 hari, karyawan belum daftar wajah, payroll bulan ini belum dikunci, karyawan aktif dengan gaji belum diatur (hanya Super Admin dan Payroll Admin; klik ke K01 dengan filter itu).
- **Bawah:** ulang tahun & ulang tahun kerja minggu ini; karyawan baru bulan ini.
- **State:** kosong (perusahaan baru) → checklist setup: tambah cabang, impor karyawan, atur kebijakan, undang pengguna.

### D02 Beranda karyawan

- **Kartu kehadiran (utama):** jam sekarang, jadwal hari ini (08:00–17:00), status (Belum clock-in / Masuk 08:05 / Selesai), tombol besar "Clock-in" atau "Clock-out".
- **Kartu lain:** saldo cuti tahunan (mis. 9 dari 12 hari) + tombol Ajukan cuti · slip gaji terakhir (bulan, tanpa nominal di beranda, tombol Lihat slip) · pengajuan saya terbaru dengan status.
- **Atasan:** tambahan kartu "Menunggu persetujuan Anda (3)" dan "Tim hari ini".
- **375 px:** kartu kehadiran paling atas dan memenuhi lebar.

### K01 Daftar karyawan

- **Toolbar:** pencarian (nama, NIK karyawan, email) · filter: entitas, cabang, departemen, status kerja (PKWTT/PKWT/Probation), status (Aktif/Nonaktif) · tombol Tambah karyawan, Impor.
- **Kolom:** foto + nama + jabatan, No. karyawan, Departemen, Cabang, Status kerja, Tanggal masuk, Status. Bisa diurutkan, 25 baris per halaman.
- **State:** kosong total → ajakan Tambah karyawan / Impor CSV · tidak ada hasil filter → "Tidak ada karyawan yang cocok" + Hapus filter · loading → kerangka baris.

### K02 Detail karyawan

- **Header:** foto, nama, jabatan, departemen, cabang, status, tombol Ubah dan menu Lainnya (Nonaktifkan, Cetak).
- **Tab:** Ringkasan · Data pribadi (NIK, TTL, agama, status nikah, alamat) · Pekerjaan (jabatan, grade, atasan, tanggal masuk, riwayat mutasi) · Kontrak (jenis, mulai–berakhir, sisa hari, riwayat) · Keluarga & pajak (tanggungan, status PTKP, NPWP) · BPJS & rekening · Gaji (gaji pokok, tunjangan tetap, riwayat; hanya Super Admin dan Payroll Admin, keduanya bisa menambah gaji baru dengan tanggal berlaku; peringatan kuning bila di bawah UMK cabang, tetap bisa disimpan dengan alasan) · Dokumen (hanya Super Admin dan HR Admin) · Riwayat perubahan.
- **Peringatan di header:** kontrak habis dalam 30 hari · wajah belum didaftarkan · data wajib belum lengkap · gaji belum diatur (hanya Super Admin dan Payroll Admin, dengan tombol Atur gaji ke tab Gaji).

### K03 Tambah / ubah karyawan

- **Form bertahap:** 1 Data pribadi · 2 Pekerjaan & kontrak · 3 Pajak, BPJS & rekening · 4 Gaji. Langkah 4 hanya tampil untuk Super Admin; HR Admin melihat 3 langkah dan karyawan tersimpan dengan status "Gaji belum diatur" (pesan setelah simpan: "Gaji diisi oleh Payroll Admin"). Langkah bisa disimpan sebagai draf.
- **Validasi:** NIK 16 digit, NPWP 16 digit, email unik; error ditampilkan di bawah field saat keluar dari field dan diringkas di atas saat simpan.
- **Peringatan (langkah 4):** gaji pokok di bawah UMK cabang → peringatan kuning, masih bisa disimpan dengan alasan.
- **Keluar tanpa simpan:** tawarkan simpan draf.

### T01 Clock-in / clock-out

- **Alur dalam satu layar:** 1 izin kamera & lokasi → 2 pratinjau kamera dengan bingkai wajah + instruksi liveness ("Kedipkan mata") → 3 cek lokasi (peta kecil, radius kantor, jarak Anda: 45 m) → 4 hasil.
- **Hasil sukses:** "Clock-in tercatat 08:05 · Kantor Pusat Jakarta".
- **Gagal & pemulihan:** wajah tidak cocok → coba lagi (maks. 3) lalu ajukan absen manual ke atasan · di luar radius → tampilkan jarak, pilihan "Ajukan sebagai kerja di luar kantor" dengan alasan · izin kamera/lokasi ditolak → langkah membuka izin di browser.
- **375 px:** wajib berfungsi penuh.

### T03 Rekap kehadiran

- **Toolbar:** rentang tanggal (default minggu ini), entitas/cabang/departemen, filter anomali (terlambat, tidak clock-out, di luar lokasi, alpa) · Ekspor.
- **Tabel:** baris per karyawan, kolom per hari berisi kode berwarna + teks (H hadir, T terlambat, C cuti, S sakit, D dinas luar, A alpa, L libur atau hari istirahat), kolom total per kode di kanan. Flag tampil sebagai penanda kecil di sel dengan teks di tooltip dan panel: di luar lokasi, tidak clock-out, absen manual. Legenda kode dan penanda di bawah toolbar.
- **Klik sel:** panel samping detail hari itu: jam masuk/keluar, foto verifikasi, lokasi pada peta, catatan koreksi.
- **Payroll Admin (hanya baca):** tabel yang sama untuk karyawan dalam lingkupnya, ditambah kolom total lembur disetujui (jam) dan cuti tidak dibayar (hari) untuk rentang cut-off; hanya pengajuan yang sudah disetujui yang dihitung. Tanpa aksi koreksi; ekspor tetap ada.

### T04 Daftarkan wajah

- **Langkah 1 consent:** penjelasan singkat data biometrik dipakai untuk apa, disimpan di mana (Indonesia), berapa lama, dan cara menghapus; kotak centang persetujuan wajib.
- **Langkah 2 rekam:** 3 pose (depan, sedikit kiri, sedikit kanan) dengan indikator kualitas (cahaya, posisi).
- **Selesai:** status "Wajah terdaftar" + tombol Clock-in sekarang.

### C02 Ajukan cuti

- **Panel samping kanan.** Field: Jenis cuti (menampilkan sisa saldo; termasuk Sakit dan Dinas luar, yang dinas luar tanpa saldo), Tanggal mulai–selesai (kalender menandai hari libur dan akhir pekan), Setengah hari (opsional), Alasan, Lampiran (wajib untuk cuti sakit > 1 hari), Pengganti selama cuti.
- **Ringkasan langsung:** "3 hari kerja · sisa saldo setelah ini 6 hari" · peringatan bila saldo kurang atau bentrok dengan cuti rekan satu tim.
- **Aksi:** Ajukan cuti · Batal.

### C04 Persetujuan

- **Tab:** Menunggu (angka) · Disetujui · Ditolak; filter jenis (cuti, lembur, koreksi absen).
- **Baris:** pemohon, jenis, tanggal/jam, durasi, diajukan kapan. Pilih banyak → Setujui sekaligus.
- **Panel detail:** info pengajuan, saldo pemohon, siapa lagi di tim yang cuti pada tanggal itu, riwayat approval berjenjang · Setujui / Tolak (alasan wajib saat menolak).
- **Tingkat HR:** pengajuan di tahap HR tampil di tab Menunggu semua HR Admin yang lingkupnya mencakup pemohon, dengan label "Tahap HR". Setelah satu orang memutuskan, item pindah ke Disetujui/Ditolak dengan nama yang memutuskan. Bila orang lain sudah memutuskan saat panel terbuka, keputusan ditolak dengan pesan "Sudah diputuskan oleh {nama}" dan panel diperbarui.

### P01 Daftar payroll

- **Tabel periode:** Periode (Des 2026), Entitas, Jenis (Reguler / Susulan #n / THR + hari raya), Jumlah karyawan, Total bruto, Total neto, Status (Draf / Ditinjau / Disetujui / Dikunci / Slip terbit), Terakhir diubah.
- **Lingkup:** daftar entitas di form Buat payroll run hanya entitas dalam lingkup entitas pengguna. Payroll Admin yang lingkupnya hanya cabang/departemen melihat run yang memuat karyawannya dengan total "—" dan tanpa tombol Buat; info: "Run dikelola per entitas. Minta lingkup entitas ke Super Admin untuk menjalankan payroll."
- **Aksi:** Buat payroll run (pilih entitas, periode, jenis, tanggal cut-off absensi & lembur; THR wajib memilih hari raya; Susulan wajib memilih run terkunci yang dikoreksi). Reguler kedua atau THR kedua untuk hari raya yang sama di periode itu ditolak dengan pesan yang menunjuk run yang sudah ada.

### P02 Detail payroll run

- **Header:** periode, entitas, status sebagai stepper (Draf → Ditinjau → Disetujui → Dikunci → Slip terbit), tombol aksi sesuai status (hanya bila entitas run dalam lingkup entitas pengguna; selain itu ringkasan total disembunyikan dan tabel hanya memuat karyawan dalam lingkup).
- **Ringkasan:** total bruto, total potongan, BPJS perusahaan, PPh 21, total neto, selisih vs bulan lalu (%).
- **Peringatan:** karyawan tanpa rekening/NPWP, karyawan aktif tanpa gaji (tidak dihitung), gaji naik/turun > 20% vs bulan lalu, karyawan baru/keluar (prorata) — masing-masing bisa diklik ke barisnya.
- **Tabel:** baris per karyawan, kolom gaji pokok, tunjangan, lembur, potongan, BPJS karyawan, PPh 21, neto; klik baris → P03.
- **Aksi berisiko:** Kunci payroll → dialog menyebut dampak ("240 slip akan final dan tidak bisa diubah; koreksi lewat run susulan") dan meminta ketik periode untuk konfirmasi. Bila ada run lain di periode itu yang dikunci setelah run ini dihitung, kunci ditolak dengan banner "Run lain di periode ini sudah dikunci. Hitung ulang sebelum mengunci." dan tombol Hitung ulang.

### P04 Slip gaji saya

- **Daftar bulan** di kiri (atau atas pada 375 px), slip terpilih di kanan: penerimaan, potongan, neto, info BPJS & PPh 21, tombol Unduh PDF.
- Nominal disembunyikan secara default dengan tombol "Tampilkan nominal" (privasi saat layar terlihat orang lain).

## Alur utama

Diagram alur clock-in, cuti, dan payroll (5 langkah masing-masing) ada di dokumen claude.ai dan di wireframe P0.

Tiga alur ini dipakai paling sering dan paling berisiko salah; wireframe-nya perlu menunjukkan tiap langkah, termasuk jalur gagal yang ditandai kuning.

## Komponen bersama dan data contoh

Komponen di bawah dipakai ulang di banyak layar; buat sekali sebagai komponen, lalu pakai konsisten.

| Komponen | Dipakai di | Ketentuan |
| --- | --- | --- |
| App shell | Semua layar setelah login | Sidebar kiri (bisa diciutkan) dengan grup menu sesuai peran; header berisi pemilih entitas/cabang, pencarian global, notifikasi, menu profil. Pada 375 px sidebar jadi drawer. |
| Tabel data | K01, T03, C04, P01, P02, L01 | Toolbar (cari + filter + aksi utama), filter aktif tampil sebagai chip yang bisa dihapus, kolom bisa diurutkan, pilih banyak + aksi massal, paginasi, kerangka loading, state kosong & tidak ada hasil. |
| Panel samping | C02, C03, C04, T03 | Form atau detail tanpa meninggalkan halaman; fokus kembali ke pemicu saat ditutup; Esc menutup dan menawarkan simpan bila ada perubahan. |
| Form | K03, C02, S0x | Label di atas field, contoh format di bawah field, error di bawah field + ringkasan di atas saat simpan, tombol simpan tidak pernah dinonaktifkan. |
| Badge status | Pengajuan, kontrak, payroll | Selalu teks + warna: Menunggu (kuning), Disetujui (hijau), Ditolak (merah), Draf (abu), Dikunci (biru). |
| Kartu angka | D01, P02 | Label, angka besar, perbandingan kecil ("+3 vs kemarin"), bisa diklik ke daftar yang difilter. |
| Stepper status | P02, K03, T04 | Tahap selesai, tahap aktif, tahap berikut; tahap aktif dijelaskan dalam satu baris. |
| Dialog konfirmasi | Kunci payroll, nonaktifkan karyawan, hapus | Judul = aksi ("Kunci payroll Desember 2026?"), isi = dampaknya, tombol = kata kerja ("Kunci payroll"), bukan Ya/Tidak. |
| Toast & banner | Semua | Toast untuk hasil aksi singkat ("Cuti diajukan") dengan Urungkan bila memungkinkan; banner di atas halaman untuk kondisi yang menetap ("Payroll Desember belum dikunci"). |
| Nilai sensitif | Gaji, NIK, NPWP, rekening | Tersembunyi/masking dengan tombol Tampilkan sesuai hak akses. |

Data contoh untuk wireframe:

- **Perusahaan:** PT Nusantara Teknologi (entitas utama) dan PT Nusantara Digital; cabang Jakarta (Kantor Pusat), Bandung, Surabaya.
- **Nama karyawan:** nama Indonesia yang beragam (mis. Rizky Pratama, Siti Nurhaliza, I Made Wirawan, Theresia Simanjuntak, Andi Saputra), jabatan kantor (Staf Keuangan, Software Engineer, HR Generalist, Sales Manager).
- **Angka:** gaji pokok Rp6.000.000–Rp35.000.000; total karyawan 240; periode Desember 2026.
- **Tanggal:** di sekitar Desember 2026, termasuk libur Natal 25 Des dan cuti bersama.
