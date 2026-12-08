# 07 — Layar

Spesifikasi detail per layar (tata letak, field, state, aksi): [09-ui-spec.md](09-ui-spec.md), salinan dari [dokumen claude.ai](https://claude.ai/artifact/4BGmAVkMWPbpA8RRo9vgjz).

- Wireframe dan desain P0 (Claude Design): https://claude.ai/artifact/24ZAyXZmn7hELWoouAUvDs. Setiap layar punya file wireframe (`<ID>-<nama>`), file state (`<ID>-state`: loading, kosong, error), dan versi high-fidelity berawalan `HF-`. Versi 375 px berakhiran `-375`.
- Design system: https://claude.ai/artifact/CXVJMhjoVscUymarpUzijV, tokennya disalin ke [design/tokens.json](design/tokens.json). Frontend memakai token ini di atas shadcn/ui + Tailwind; bila ada bagian yang belum tercakup token, pakai default shadcn dulu.

## Inventaris (30 layar, 14 P0)

| ID  | Layar                                                      | Peran                                               | Prioritas | Wireframe                                              |
| --- | ---------------------------------------------------------- | --------------------------------------------------- | --------- | ------------------------------------------------------ |
| A01 | Masuk (+ 2FA)                                              | Semua                                               | P0        | `A01-masuk`, `A01-state`                               |
| A02 | Atur ulang password                                        | Semua                                               | P1        | Belum ada; spesifikasi di 09-ui-spec.md                |
| D01 | Dashboard HR                                               | Super Admin, HR, Payroll                            | P0        | `D01-dashboard-hr`, `D01-state`                        |
| D02 | Beranda karyawan                                           | Semua                                               | P0        | `D02-beranda-karyawan`, `D02-beranda-375`, `D02-state` |
| K01 | Daftar karyawan                                            | HR, Atasan                                          | P0        | `K01-daftar-karyawan`, `K01-state`                     |
| K02 | Detail karyawan (tab)                                      | HR, Atasan                                          | P0        | `K02-detail-karyawan`, `K02-state`                     |
| K03 | Tambah / ubah karyawan (4 langkah; HR Admin 3, tanpa Gaji) | HR                                                  | P0        | `K03-tambah-karyawan`, `K03-state`                     |
| K04 | Impor karyawan                                             | HR                                                  | P1        |                                                        |
| O01 | Struktur organisasi + bagan                                | HR (kelola); bagan untuk semua sesuai jangkauan     | P1        |                                                        |
| T01 | Clock-in / clock-out                                       | Karyawan                                            | P0        | `T01-clock-in`, `T01-375-1`…`8`                        |
| T02 | Kehadiran saya                                             | Karyawan                                            | P1        |                                                        |
| T03 | Rekap kehadiran                                            | HR, Atasan, Payroll (baca, cuti & lembur disetujui) | P0        | `T03-rekap-kehadiran`, `T03-state`                     |
| T04 | Daftarkan wajah (consent + rekam)                          | Karyawan                                            | P0        | `T04-daftarkan-wajah`, `T04-rekam-wajah`, `T04-state`  |
| C01 | Cuti & lembur saya                                         | Karyawan                                            | P1        |                                                        |
| C02 | Ajukan cuti (panel samping)                                | Karyawan                                            | P0        | `C02-ajukan-cuti`, `C02-ajukan-cuti-375`, `C02-state`  |
| C03 | Ajukan lembur (panel samping)                              | Karyawan                                            | P1        |                                                        |
| C04 | Persetujuan                                                | Atasan, HR                                          | P0        | `C04-persetujuan`, `C04-state`                         |
| C05 | Kalender tim                                               | Atasan, HR                                          | P1        |                                                        |
| P01 | Daftar payroll                                             | Payroll                                             | P0        | `P01-daftar-payroll`, `P01-state`                      |
| P02 | Detail payroll run                                         | Payroll                                             | P0        | `P02-detail-payroll-run`, `P02-state`                  |
| P03 | Rincian gaji karyawan (calc trace)                         | Payroll                                             | P1        |                                                        |
| P04 | Slip gaji saya                                             | Karyawan                                            | P0        | `P04-slip-gaji`, `P04-slip-gaji-375`, `P04-state`      |
| P05 | Komponen gaji                                              | Payroll                                             | P1        |                                                        |
| L01 | Laporan                                                    | Sesuai peran                                        | P1        |                                                        |
| S01 | Profil perusahaan                                          | Super Admin                                         | P1        |                                                        |
| S02 | Kebijakan kehadiran & geofence                             | HR                                                  | P1        |                                                        |
| S03 | Kebijakan cuti & hari libur                                | HR                                                  | P1        |                                                        |
| S04 | Pengguna & peran                                           | Super Admin                                         | P1        |                                                        |
| S05 | Log audit                                                  | Super Admin                                         | P1        |                                                        |
| E01 | Profil saya                                                | Karyawan                                            | P1        |                                                        |

## Navigasi

Sidebar dua grup: **Saya** (semua peran: Beranda, Clock-in, Kehadiran saya, Cuti & lembur saya, Slip gaji, Profil saya) dan **Area kerja** (sesuai peran: Dashboard HR, Karyawan, Organisasi, Rekap kehadiran, Persetujuan, Payroll, Laporan, Pengaturan). Header: pemilih entitas/cabang, pencarian, notifikasi, profil. A01/A02 di luar app shell.

Pemilih entitas/cabang hanya mempersempit tampilan dan disimpan di `localStorage` per id pengguna (tidak ikut ke perangkat lain, tanpa endpoint baru). Server tetap menegakkan scope; pilihan tersimpan yang sudah di luar scope kembali ke "Semua entitas".

### Perilaku app shell (HRIS-006)

Kode: `frontend/src/components/app-shell/`, dipasang sebagai layout route `appRoute` (`frontend/src/app/app-layout.tsx`).

- **Sidebar.** Grup dan item dari `useNavigation()` (menu `GET /auth/me`), jadi menu mengikuti peran tanpa daftar kedua di frontend. Menu aktif memakai `aria-current="page"`. Di ≥ 1024 px sidebar tetap di kiri dan bisa diciutkan ke ikon saja ("Ciutkan menu"/"Lebarkan menu"); pilihan disimpan di `localStorage` `hris.sidebar.collapsed`. Di < 1024 px (termasuk 375 px) sidebar menjadi drawer dari tombol "Buka menu" di header; drawer tertutup setelah memilih menu dan fokus kembali ke tombol.
- **Header.** Pemilih entitas/cabang lalu menu akun (nama, email, "Lihat status sistem", "Keluar"). Pencarian global dan notifikasi **belum** dipasang karena belum ada endpointnya; menyusul bersama modul yang menyediakannya.
- **Pemilih entitas/cabang.** Hanya tampil untuk Super Admin, HR Admin, dan Payroll Admin (peran yang melihat data lintas cabang). Kunci penyimpanan `hris.work-context.{userId}`; nilai `{entityId, branchId}`, "Semua entitas" = kunci dihapus. Pilihan dicek terhadap daftar opsi dan `scope` dari `/auth/me`; bila entitas tidak bisa dipilih utuh, tidak ada di daftar, atau di luar scope, kembali ke "Semua entitas" dan kunci dihapus. Entitas induk dari cabang dalam scope tampil sebagai judul grup tanpa opsi "Semua cabang". Zona waktu tampilan jam mengikuti cabang terpilih (default `Asia/Jakarta`). Halaman membaca pilihan lewat `useWorkContext()` dan mengirimnya sebagai `entity_id`/`branch_id` (`selectionQuery`).
- **Sumber daftar entitas/cabang.** `workContextOptionsQuery` (`frontend/src/features/work-context/work-context-source.ts`) memanggil `GET /entities` dan `GET /branches` (keduanya sudah dibatasi scope oleh server). Entitas dari `GET /entities` bisa dipilih utuh; cabang dikelompokkan per `entity_id`, dan entitas induk yang tidak ada di daftar entitas (scope cabang saja) tampil sebagai judul grup dari `entity_name` cabang tanpa opsi "Semua cabang". Daftar dimuat ulang setelah entitas atau cabang diubah di O01.
- **Konten.** Satu `<main id="konten-utama">` dengan tautan lewati "Lewati ke konten utama". Setiap halaman membuka dengan `PageHeader` (h1). Halaman auth (A01/A02, undangan) dan `/status-sistem` tetap di luar shell.
- **Galeri komponen.** `/dev/komponen` (di dalam shell, tidak di menu) menampilkan setiap komponen bersama dengan state siap, loading, kosong, dan error. Route hanya didaftarkan bila `import.meta.env.DEV`, jadi tidak ikut build produksi.

### Daftar karyawan (K01, HRIS-009)

Kode: `frontend/src/features/employee/list/`. Hak akses diturunkan dari peran (`employee-list-access.ts`, mengikuti `backend/internal/rbac/matrix.go`); server tetap membatasi baris sesuai jangkauan dan menolak dengan 403.

- **Per peran.** Super Admin dan HR Admin (`employees.manage`) melihat tombol "Impor CSV" dan "Tambah karyawan" di header halaman. Super Admin dan Payroll Admin (`employees.salary.view`) mendapat filter "Status gaji" dan kolom Gaji. Kolom itu hanya menampilkan status ("Gaji belum diatur" atau "Sudah diatur"), karena daftar tidak memuat nominal. Peran lain tidak melihat filter dan kolom itu, dan `salary_status` tidak pernah dikirim untuk mereka, jadi tidak ada 403. Atasan hanya melihat pencarian, Status kerja, dan Status. Mereka tidak mendapat filter entitas, cabang, atau departemen, karena server hanya mengembalikan tim langsung dan `GET /departments` hanya untuk admin. Keterangan halaman bagi Atasan berbunyi "Anggota tim yang atasan langsungnya Anda."
- **Tanpa lingkup.** HR Admin atau Payroll Admin tanpa lingkup melihat "Lingkup data belum diatur" tanpa tombol tambah, dan daftar tidak dimuat. Bila pengguna itu juga atasan (`is_manager`), pesan tampil di atas daftar tim langsungnya.
- **Filter, pencarian, dan sort di URL.** Nama param sama dengan query `GET /employees`, jadi tautan bisa dibagikan dan layar lain bisa menautkan daftar yang sudah difilter (D01: `/karyawan?salary_status=missing`). Param: `q`, `entity_id`, `branch_id`, `department_id`, `contract_type`, `status`, `salary_status`, `sort`. Nilai tidak valid diabaikan. Sort bawaan `full_name` dan cursor halaman tidak ditulis ke URL. Mengubah filter mengganti entri riwayat (`replace`).
- **Pencarian.** Mencari nama, nomor karyawan, atau email. Pencarian dikirim 300 ms setelah berhenti mengetik, atau langsung saat Enter, dan dipotong 100 karakter.
- **Entitas dan cabang mengikuti pemilih header, dua arah.** URL tanpa `entity_id`/`branch_id` memakai pilihan header, lalu menuliskannya ke URL. Memilih entitas atau cabang di toolbar, atau menghapus chip-nya, mengubah pemilih header juga. Mengubah pemilih header mengubah URL. Tautan yang membawa `entity_id`/`branch_id` memindahkan pemilih header ke sana, setelah dicek terhadap daftar dan scope seperti pilihan tersimpan. Nilai di luar scope diabaikan. "Hapus filter" juga mengembalikan pemilih ke "Semua entitas".
- **Filter lain.** Departemen ditampilkan sebagai pohon menjorok. Status kerja: PKWTT, PKWT, Probation. Status: Aktif, Nonaktif. Bawaan filter Status adalah semua status, sama dengan API. Setiap filter aktif tampil sebagai chip yang bisa dihapus.
- **Kolom.** Foto (atau inisial) + nama + jabatan ("Jabatan belum diatur" bila kosong), No. karyawan, Departemen, Cabang, Status kerja, Tanggal masuk, Status, dan Gaji untuk peran payroll. Semua kolom kecuali Gaji bisa diurutkan di server (`sort`, awalan `-` untuk menurun). Nama menautkan ke `/karyawan/{id}` (K02).
- **Paginasi.** 25 baris per halaman dengan `next_cursor` dan jumlah total ("62 karyawan"). Cursor terikat ke filter dan sort: filter, pencarian, sort, atau pemilih yang berubah langsung kembali ke halaman 1 pada render yang sama, jadi cursor lama tidak pernah dikirim bersama filter baru. Bila server tetap menolak cursor (422 di `cursor`), daftar kembali ke halaman 1 dengan banner info. Data halaman sebelumnya tetap tampil redup selama halaman berikutnya dimuat.
- **State.** Saat memuat pertama, tabel menampilkan kerangka 8 baris. Kosong total untuk Super Admin dan HR Admin menampilkan "Belum ada karyawan" dengan tombol "Tambah karyawan" (`/karyawan/baru`, K03) dan "Impor CSV" (`/karyawan/impor`, K04). Payroll Admin melihat pesan kosong tanpa tombol, dan Atasan melihat "Belum ada anggota tim". Filter tanpa hasil menampilkan "Tidak ada karyawan yang cocok" dengan tombol "Hapus filter". Error menampilkan pesan dengan tombol "Coba lagi".
- **375 px.** Halaman tidak bergulir horizontal. Tabel bergulir di dalam wadahnya sendiri, yang bisa difokus keyboard, dan pencarian serta filter bertumpuk selebar layar.

### Tambah / ubah karyawan (K03, HRIS-011)

Kode: `frontend/src/features/employee/form/`. Route `/karyawan/baru` (`?draf=<id>` melanjutkan draf) hanya untuk Super Admin dan HR Admin; peran lain mendapat "Tidak punya akses". Route `/karyawan/{id}/ubah` (`?langkah=1..4` membuka langkah tertentu) dibuka dari tombol "Ubah" di header K02, yang tampil bila `access.edit`; tanpa `access.edit` halaman menampilkan "Anda tidak bisa mengubah data karyawan ini".

- **Langkah per peran.** Super Admin mengisi 4 langkah: Data pribadi, Pekerjaan & kontrak, Pajak, BPJS & rekening, Gaji. HR Admin mengisi 3 langkah; langkah Gaji tidak dirender, dan toast setelah simpan berbunyi "{nama} disimpan dengan status Gaji belum diatur. Gaji diisi oleh Payroll Admin". Langkah Gaji di form ubah tampil bila `access.manage_salary`.
- **Validasi.** Error per field tampil saat field ditinggalkan. "Lanjut" hanya memeriksa langkah yang tampil; simpan memeriksa semua langkah dan pindah ke langkah pertama yang punya error. Ringkasan error di atas form mendapat fokus. Tombol tidak pernah disabled. NIK dan NPWP 16 digit. Error 409/422 dari server dipetakan ke field-nya (`nik`, `job.branch_id`, dan seterusnya), termasuk field di langkah lain.
- **Urutan simpan (tambah).** `POST /employees` tanpa gaji, lalu `PUT tax-profile`, `PUT bpjs`, `POST bank-accounts` (bila diisi), dan untuk Super Admin `POST salary`. Bila POST karyawan gagal, form tetap terbuka dengan error. Bila panggilan berikutnya gagal, karyawan tetap tersimpan: pengguna dibawa ke K02 dengan banner "Karyawan tersimpan, tetapi {bagian} belum tersimpan", alasannya, dan tautan "Lengkapi data" ke form ubah di langkah yang belum tersimpan. Isian yang gagal disimpan di memori tab (tidak di Web Storage, bukan draf) dan mengisi form ubah itu; isian hilang bila halaman dimuat ulang.
- **Form ubah.** Nilai awal dari endpoint detail (`/employees/{id}`, `tax-profile`, `bpjs`, `bank-accounts`, `salary`). Hanya bagian yang berubah yang dikirim: `PATCH` untuk data pribadi (`null` untuk mengosongkan field opsional), `POST job`/`contracts`/`salary` untuk perubahan bertanggal. Jabatan dan gaji baru wajib punya tanggal berlaku. Kontrak baru hanya dibuat bila "Tambah kontrak baru" dicentang. Bila sebagian bagian gagal, form tetap terbuka: bagian yang berhasil ditandai tersimpan, error tampil di field bagian yang gagal.
- **Data sensitif di form ubah.** NIK, NPWP, dan nomor rekening tidak pernah diisi ke field; nilai ter-mask tampil di keterangan field ("NIK tersimpan 3174********0012 tidak ditampilkan"). Field kosong berarti tidak diubah; mengetik nilai baru menggantinya. Karena `PUT tax-profile` tanpa `npwp` menghapus NPWP, mengubah PTKP pada karyawan yang punya NPWP mewajibkan NPWP diketik ulang atau "Karyawan tidak lagi memakai NPWP" dicentang. Rekening baru ditambahkan sebagai rekening utama; rekening lama tetap ada.
- **Upah minimum.** Gaji di bawah upah minimum wilayah cabang tampil sebagai peringatan kuning ("Di bawah upah minimum DKI Jakarta Rp5.396.761. Gaji tetap bisa disimpan dengan alasan.") dan field "Alasan di bawah upah minimum" menjadi wajib. Angka upah minimum diambil dari `GET /min-wage-regions`, atau dari `min_wage` di 422 `below_min_wage` bila server menolak. Cabang tanpa wilayah atau `min_wage_unavailable` menampilkan info "Upah minimum belum dapat diperiksa", tanpa memblokir simpan.
- **Uang.** Gaji diketik dengan pemisah ribuan ("5.500.000"), disimpan di form sebagai digit, dihitung sebagai `bigint`, dan dikirim sebagai integer rupiah. Tidak ada float.
- **Draf.** "Simpan draf" ada di setiap langkah form tambah dan menyimpan isian serta langkah aktif lewat `/employee-drafts` (POST pertama kali, PUT berikutnya); URL berganti ke `?draf=<id>` tanpa memuat ulang form. Payload = isian form apa adanya, judul = nama lengkap; langkah Gaji (`payload.salary`) hanya dikirim untuk Super Admin. Server menyimpan draf terenkripsi dan menghapusnya 30 hari setelah terakhir disimpan. Penolakan 409 (batas 20 draf) dan 422 (draf terlalu besar) tampil sebagai toast "Draf belum tersimpan. {alasan server}". "Draf tersimpan (n)" ada di header K03 dan, bila ada draf, di header K01; panelnya berisi Lanjutkan, Hapus, dan tanggal hapus otomatis. Draf dihapus (`DELETE`) setelah karyawan berhasil disimpan. Daftar hanya memuat draf tambah (`employee_id` null); form ubah tidak punya draf. Isian form tidak pernah disimpan ke localStorage atau sessionStorage.
- **Keluar dengan isian belum disimpan.** Di form tambah, berpindah halaman membuka dialog "Simpan draf sebelum keluar?" dengan "Simpan draf", "Buang isian", dan "Lanjut mengisi". Di form ubah dialognya "Buang perubahan?". Menutup atau memuat ulang tab memicu peringatan browser.
- **375 px.** Field bertumpuk satu kolom (dua kolom mulai `sm`), tombol footer selebar layar, stepper membungkus; tidak ada gulir horizontal.

### Impor karyawan (K04, HRIS-012)

Kode: `frontend/src/features/employee/import/`. Route `/karyawan/impor` hanya untuk Super Admin dan HR Admin (`employees.manage`, sama dengan K03); peran lain mendapat "Tidak punya akses", admin tanpa lingkup melihat "Lingkup data belum diatur". Dibuka dari tombol "Impor CSV" di K01 dan dari state kosong K01. `?impor=<id>` membuka impor yang sedang berjalan, jadi halaman bisa dimuat ulang selama impor belum kedaluwarsa (24 jam).

- **Langkah.** Stepper 4 tahap: Unggah file, Petakan kolom, Periksa data, Selesai. Setiap ganti tahap, fokus pindah ke judul tahap.
- **Unggah.** Zona tarik-lepas dan tombol "Pilih file CSV". Batas (UTF-8, koma atau titik koma, ukuran dan jumlah baris dari `max_bytes`/`max_rows`) dan kolom wajib tertulis sebelum memilih file. Klien hanya menolak file bukan `.csv`, kosong, atau melebihi `max_bytes`; isi file divalidasi server. Penolakan server (422 `too_large`/`required`/`invalid_format`, 413, 409 batas 5 impor aktif) tampil sebagai banner dengan cara memperbaikinya.
- **Template.** "Unduh template CSV" dibuat di browser dari `GET /employees/imports/template`: satu baris judul kolom (`header`), dipisah titik koma, UTF-8 dengan BOM. "Lihat panduan kolom" menampilkan kolom, wajib/opsional, format, dan contoh dari server. Kolom gaji hanya ada di template Super Admin; HR Admin membaca "Kolom gaji di file diabaikan; gaji diisi oleh Payroll Admin".
- **Petakan kolom.** Pemetaan awal ditebak server. Setiap kolom template punya pilihan kolom file atau "Tidak dipakai", dengan contoh nilai dari file (dibaca di browser, hanya di memori). Contoh NIK, NPWP, rekening, gaji, dan deretan angka 8 digit atau lebih ter-mask (`••••••••0012`). Kolom wajib yang belum dipetakan atau kolom file yang dipilih untuk dua data menahan "Lanjut periksa data" dengan ringkasan error yang menuju pilihannya; tombol tidak pernah disabled. Pemetaan dikirim (`PUT .../mapping`) hanya bila berubah atau status masih `needs_mapping`; error 422 `columns.N.field` tampil di pilihan kolom itu. Kolom file yang tidak dipetakan disebut di banner info.
- **Periksa data.** Ringkasan "{file}: X baris, Y valid, Z bermasalah". Tabel baris (nomor baris file, status, nilai kolom yang dipetakan seperti dari API, ter-mask) dengan filter Semua / Valid / Bermasalah; bila ada baris bermasalah, filter Bermasalah terpilih lebih dulu. Sel bermasalah berlatar merah dengan ikon dan pesannya di sel itu; error kolom yang tidak tampil (mis. atasan, `save_failed`) ditulis di bawah status baris. 14 kode error sel punya pesan Indonesia (`import-messages.ts`); `invalid` dan kode baru memakai pesan server. 50 baris per halaman dengan "Baris 1–50 dari N" di live region. Tabel bergulir di wadahnya sendiri di layar sempit.
- **Perbaiki error.** Tidak ada edit sel di layar: pengguna memperbaiki file lalu "Unggah file perbaikan". Field yang di file sebelumnya dipetakan ke kolom berjudul X dipetakan lagi ke kolom berjudul X di file baru; impor lama dihapus (`DELETE`) agar tidak memakai jatah impor aktif. "Unduh daftar error" memberi laporan CSV yang sama dengan laporan hasil. "Batalkan impor" di header menghapus impor dan kembali ke unggah.
- **Impor.** Tombol "Impor {n} karyawan" menyebut jumlah baris valid dan hanya tampil bila ada baris valid. Dialog konfirmasi menyebut jumlah yang dibuat, baris bermasalah yang dilewati, bahwa gaji diisi Payroll Admin (HR Admin), dan bahwa impor tidak bisa dibatalkan. Klik ganda diabaikan; 409 tampil di dialog. Commit berjalan di server (202); layar menampilkan "Menyimpan karyawan…" dan memanggil ulang `GET` tiap 2 detik sampai `committed`. Pengguna boleh meninggalkan halaman.
- **Selesai.** Banner "{n} karyawan ditambahkan" plus jumlah gagal disimpan dan dilewati. Tabel hasil dengan filter Semua / Ditambahkan / Tidak diimpor; nama karyawan yang dibuat menautkan ke K02. "Unduh laporan", "Lihat daftar karyawan", "Impor file lain". Daftar dan detail karyawan dimuat ulang setelah commit.
- **Laporan CSV.** Dibuat di browser dari respons `GET`: Baris, Status, Keterangan (error per sel dengan nama kolom), lalu nilai kolom yang dipetakan apa adanya dari API (NIK, NPWP, rekening ter-mask; gaji tidak pernah dikirim balik). Pemisah titik koma seperti template (Excel berbahasa Indonesia), UTF-8 dengan BOM, CRLF; sel berisi `;`, kutip, atau baris baru dikutip; sel yang diawali `=`, `+`, `-`, `@`, tab, atau CR diberi awalan `'` agar tidak dijalankan sebagai rumus.
- **Data sensitif.** Isi file, contoh nilai, dan hasil impor hanya di memori tab dan cache query; tidak ada yang ke localStorage atau sessionStorage.
- **375 px.** Pilihan kolom bertumpuk di bawah labelnya, tombol footer selebar layar, filter membungkus; halaman tidak bergulir horizontal, tabel bergulir di wadahnya yang bisa difokus keyboard. Wadah gulir tabel (K04 dan `DataTable`) memakai `position: relative` agar teks `sr-only` di sel ikut terpotong dan tidak melebarkan halaman.

### Organisasi (O01, HRIS-007)

Kode: `frontend/src/features/org/`. Hak akses diturunkan dari peran karena `GET /auth/me` tidak mengirim daftar izin (`org-access.ts`, mengikuti `backend/internal/rbac/matrix.go`); server tetap menegakkan 403.

- **Per peran.** Super Admin, HR Admin, Payroll Admin (`organization.view`) melihat tab Entitas, Cabang, Departemen, Jabatan, Grade, Bagan organisasi. Atasan dan Karyawan hanya melihat bagan, tanpa tab. Tombol tambah, ubah, hapus hanya untuk `organization.manage` (Super Admin, HR Admin); Payroll Admin hanya membaca. HR Admin atau Payroll Admin tanpa lingkup melihat "Lingkup data belum diatur" di tab Entitas dan Cabang; Departemen, Jabatan, Grade tetap tampil karena daftar referensi tenant.
- **Tab di URL.** `/organisasi?tab=entitas|cabang|departemen|jabatan|grade|bagan` (bawaan `entitas`; nilai lain diabaikan). Berpindah tab mengganti entri riwayat (`replace`), tidak menambah. Daftar tab membungkus ke baris berikut di layar sempit, tanpa gulir horizontal.
- **Entitas.** Tambah entitas hanya Super Admin (`settings.company`, menunggu keputusan pemilik produk); ubah untuk `organization.manage`. Tidak ada hapus entitas (tidak ada `DELETE /entities`). NPWP tampil ter-mask (`SensitiveValue`); tombol Tampilkan hanya untuk `organization.manage` dan memanggil `POST /entities/{id}/reveal` (tercatat audit). Saat mengubah, NPWP dikosongkan = tidak diubah, karena nilai lama tidak pernah dikirim ke browser. Entitas lama tanpa tarif JKK (`null`) tampil "Belum diisi" dan form meminta tarifnya saat diubah. Tarif JKK diisi dalam persen (`0,24`, maksimal 2 desimal, di bawah 10%) dan dikirim sebagai pecahan string (`"0.0024"`) tanpa float; keterangan field menyebut tingkat umum 0,24, 0,54, 0,89, 1,27, 1,74.
- **Cabang.** Kolom: cabang + entitas, zona waktu (WIB/WITA/WIT), koordinat (`-6,2088; 106,8456`, atau "Belum diatur"), radius geofence (bawaan 100 m, 10–5.000 m), wilayah upah minimum (nama dari `GET /min-wage-regions`). Koordinat koma atau titik desimal, opsional tetapi diisi atau dikosongkan berdua. Wilayah dipilih dari daftar, boleh "Belum diatur". Entitas cabang hanya dipilih saat menambah (dari entitas dalam scope) dan tidak bisa dipindah.
- **Departemen.** Pohon sebagai daftar bersarang (`ul` di dalam `li`), bukan pola ARIA tree, jadi tidak butuh navigasi panah. Setiap baris: Subdepartemen, Ubah, Hapus. Pilihan induk tidak memuat departemen itu sendiri dan turunannya; induk kosong = tingkat teratas.
- **Jabatan.** Departemen opsional: kosong = "Lintas departemen".
- **Grade.** Rentang gaji pokok hanya tampil bila server mengirimnya (`salary_range_hidden: false`, pemegang `organization.grade_salary.view`); selain itu `••••••`. Pemegang izin rentang gaji grade (Super Admin, Payroll Admin, `organization.grade_salary.view`/`.manage`) melihat dan mengubah rentangnya. Tambah, ganti nama, dan hapus grade untuk `organization.manage` (Super Admin, HR Admin). HR Admin tidak pernah melihat field rentang dan body-nya tidak memuat nominal; Payroll Admin hanya punya tombol Ubah, nama tampil hanya baca, dan body-nya hanya `salary_min`/`salary_max`.
- **Hapus.** `ConfirmDialog` dengan judul "Hapus cabang Bandung?" dan dampaknya. Penolakan 409 (masih ada karyawan aktif, subdepartemen, atau jabatan) tampil di dialog apa adanya dari `detail` server, dan dialog tetap terbuka.
- **Simpan.** Form di `SidePanel` (React Hook Form + Zod, pesan Indonesia). Berhasil: semua query `['org', …]` dan daftar pemilih header dimuat ulang, toast "Cabang Bandung disimpan", panel tertutup. POST tidak mengirim field kosong; PATCH mengirim `null` untuk mengosongkan field opsional.
- **Bagan.** Daftar bersarang dari `manager_id`; orang yang atasannya di luar jangkauan menjadi puncak. Pengguna sendiri ditandai "(Anda)" dan `aria-current`. Untuk admin, bagan ikut pilihan entitas/cabang di header (`entity_id`/`branch_id`) dan menunggu daftar pemilih siap. Sampai HRIS-008 mengisi relasi atasan, bagan menampilkan state kosong "Bagan organisasi belum tersedia".

### Pengaturan (S01 sebagian, HRIS-007)

`/pengaturan` (`frontend/src/features/settings/`). Super Admin melihat bagian Profil perusahaan: nama tampilan, subdomain (hanya baca), zona waktu bawaan, dan tombol "Ubah profil" (`PATCH /tenant`: nama tampilan dan zona waktu bawaan, disimpan di profil perusahaan per tenant; nama terdaftar dan subdomain di data platform tidak berubah). Setelah disimpan, nama di halaman Masuk dan app shell (`GET /auth/tenant`) dibaca ulang. Data legal per PT (NPWP, BPJS, alamat) diarahkan ke Organisasi, tab Entitas; logo menyusul. Sejak HRIS-014 profil ini menjadi tab pertama Pengaturan (lihat di bawah).

### Pengaturan: tab dan hak akses (HRIS-014)

`/pengaturan?tab=profil|jadwal-kerja|kehadiran-cabang|hari-libur` (`frontend/src/features/settings/`). Tab yang tampil diturunkan dari peran (`settings-tabs.ts`, karena `GET /auth/me` tidak mengirim izin): Profil perusahaan untuk Super Admin (`settings.company`), tiga tab kehadiran untuk Super Admin dan HR Admin (`settings.attendance_leave`). Bawaan tab pertama yang boleh dibuka; `tab` di URL yang tidak dikenal atau tidak boleh diabaikan. Payroll Admin (menu Pengaturan untuk komponen gaji) melihat "Pengaturan untuk peran Anda sedang disiapkan" dan tidak memanggil API kehadiran. Berpindah tab mengganti entri riwayat (`replace`). Isi tab tanpa judul sendiri: nama tab sudah menjadi judulnya, baris atas berisi keterangan singkat dan aksi utama.

### Jadwal kerja (S02, HRIS-014)

- **Daftar.** Tabel: Jadwal (nama + "Dipakai 3 cabang" / "Belum dipakai cabang"), Hari kerja ("Sen–Jum", "Sen, Rab, Jum", "Setiap hari"), Jam kerja (`08:00–17:00`), Istirahat ("60 menit" / "Tanpa istirahat"), Toleransi telat ("15 menit" / "Tanpa toleransi"), aksi Ubah dan Hapus. Daftar referensi seluruh tenant (`GET /work-schedules`). Kosong: "Belum ada jadwal kerja" dengan Tambah jadwal.
- **Form (panel samping).** Nama (maks. 80), Hari kerja sebagai tujuh checkbox Senin–Minggu dengan pintasan "Senin–Jumat" dan "Senin–Sabtu", Jam masuk dan Jam pulang sebagai teks 24 jam (bukan `type="time"`, yang bisa tampil AM/PM), Istirahat (0–240 menit), Toleransi telat (0–120 menit). Bawaan form tambah: Senin–Jumat 08:00–17:00, istirahat 60, toleransi 15. Jam diketik toleran ("8", "7.30", "0830") dan dirapikan ke `HH:MM` saat keluar dari field. Ringkasan "Sen–Jum, 08:00–17:00, istirahat 60 menit" diperbarui saat mengisi. Validasi: minimal satu hari; jam pulang setelah jam masuk di hari yang sama (shift lewat tengah malam belum didukung, sama dengan kontrak v1); istirahat lebih singkat dari jam kerja. Simpan: `POST` / `PUT` (isi lengkap). Mengubah jadwal yang dipakai cabang menyebut di panel bahwa perubahan berlaku untuk perhitungan berikutnya dan kehadiran yang sudah tercatat tidak dihitung ulang.
- **Hapus.** Dialog "Hapus jadwal Kantor pusat?". Bila `branch_count` > 0 isi dialog sudah memperingatkan bahwa jadwal masih dipakai dan harus diganti di Kehadiran cabang; tombol tetap bisa ditekan karena hitungan server mencakup cabang di luar lingkup. 409 tampil di dialog apa adanya dari `detail`, dialog tetap terbuka.

### Kehadiran cabang dan geofence (S02, HRIS-014)

- **Daftar.** Satu baris per cabang dalam lingkup (`GET /attendance-policies`): Cabang (+ entitas dan WIB/WITA/WIT), Jadwal kerja (nama + ringkasan, atau badge kuning "Belum diatur"), Aturan clock-in (badge "Wajib wajah", "Wajib di lokasi", "Di luar lokasi dengan alasan", atau "Tanpa wajah dan lokasi"), Titik geofence (koordinat + "Radius 100 m", atau "Belum diatur"), tombol "Atur". Keterangan atas menyebut jumlah cabang yang belum diatur dan akibatnya (belum bisa clock-in). Tanpa cabang: tautan ke Organisasi, tab Cabang. HR Admin tanpa lingkup melihat "Lingkup data belum diatur" tanpa memanggil API.
- **Panel "Atur kehadiran {cabang}".** Satu form untuk jadwal, aturan clock-in, dan lokasi, agar aturan yang bergantung pada titik bisa dibetulkan di tempat yang sama. Jadwal kerja dari daftar (tanpa jadwal: tautan ke tab Jadwal kerja). Checkbox (bukan toggle, karena baru berlaku setelah simpan): "Wajib verifikasi wajah", "Wajib clock-in di lokasi cabang", dan di bawahnya, hanya bila lokasi diwajibkan, "Izinkan clock-in di luar lokasi dengan alasan". Bawaan cabang yang belum punya kebijakan: wajib wajah aktif, wajib lokasi aktif hanya bila titik sudah ada.
- **Wajib lokasi tanpa titik.** Saat dicentang tanpa titik yang sah, di bawahnya tampil "Cabang ini belum punya titik lokasi. Tanpa titik, semua clock-in di cabang ini akan ditolak." dengan tombol "Tentukan titik lokasi" yang memindahkan fokus ke field Latitude. Simpan ditolak di form dengan arahan yang sama (server juga menolak dengan 422).
- **Peta.** Leaflet 1.9.4, dimuat malas (`React.lazy`) hanya saat panel dibuka; chunk sendiri ±151 kB (44 kB gzip) + CSS 15 kB. Klik peta atau seret penanda memindahkan titik; lingkaran menunjukkan radius. Tanpa titik, peta menampilkan Indonesia (zoom 5); titik pertama mendekatkan peta (zoom 17). Gulir mouse tidak menahan gulir panel (zoom lewat tombol). Penanda tanpa gambar (`divIcon`) dan tidak bisa difokus: keyboard dan pembaca layar memakai field.
- **Field fallback.** Latitude, Longitude (koma atau titik desimal), Radius geofence (10–5.000 m, bawaan 100) selalu tampil dan sinkron dua arah dengan peta: klik peta mengisi field (diumumkan lewat live region "Titik dipindah ke …"), field yang sah menggeser penanda dan lingkaran. Bila chunk peta gagal dimuat atau ubin gagal, pesan kuning menjelaskan dan field tetap jalur penuh. "Hapus titik" mengosongkan keduanya.
- **Simpan.** Bagian yang berubah saja: titik lewat `PATCH /branches/{id}` (hanya `latitude`, `longitude`, `geofence_radius_m`), kebijakan lewat `PUT /branches/{id}/attendance-policy`. Urutan mengikuti aturan server: bila lokasi diwajibkan, titik dulu lalu kebijakan; bila tidak, kebijakan dulu lalu titik (titik boleh dihapus setelah tidak diwajibkan). "Di luar lokasi dengan alasan" dikirim `false` bila lokasi tidak diwajibkan. Setelah simpan (juga bila gagal sebagian) daftar kehadiran, daftar cabang Organisasi, dan pemilih header dimuat ulang; 422 tampil di field.
- **Ubin peta.** URL dan atribusi dari `VITE_MAP_TILE_URL` dan `VITE_MAP_ATTRIBUTION` saat build; bawaan pengembangan ubin OpenStreetMap. Hanya permintaan ubin `{z}/{x}/{y}` yang pergi ke server ubin (berarti server ubin tahu area yang dilihat admin); data karyawan tidak pernah. Penyedia produksi belum diputuskan.

### Hari libur (S03 sebagian, HRIS-014)

- **Tahun.** `?tahun=2027` (bawaan tahun berjalan WIB, 2000–2100). Tombol tahun sebelumnya dan berikutnya di kiri-kanan angka tahun, plus "Kembali ke {tahun ini}" bila sedang melihat tahun lain.
- **Daftar.** Satu sumber, `GET /holidays?year=` (gabungan platform dan perusahaan). Ringkasan "15 libur nasional · 8 cuti bersama · 2 libur perusahaan", lalu daftar per bulan (judul "Desember 2026"), urut tanggal lalu jenis lalu nama. Setiap baris: tanggal "Jum, 25 Des 2026" (`<time>` dengan nama panjang "Jumat, 25 Desember 2026" untuk pembaca layar), nama, badge jenis (merah Libur nasional, ungu Cuti bersama, biru Libur perusahaan), lalu "Dasar: SKB 3 Menteri …" untuk libur platform atau entitas ("Semua entitas") untuk libur perusahaan. Libur platform hanya baca, tanpa tombol. Daftar, bukan tabel, agar terbaca di 375 px.
- **Tahun tanpa data platform.** Bila tidak ada libur nasional dan cuti bersama, peringatan kuning menjelaskan bahwa data diisi pengelola platform setelah keputusan pemerintah terbit. Tahun yang benar-benar kosong: "Belum ada hari libur 2027" dengan Tambah libur perusahaan.
- **Tambah libur perusahaan.** Panel: Tanggal (`type="date"` seperti form lain, dibatasi tahun yang dibuka; keterangan berubah menjadi nama hari lengkap sebagai konfirmasi), Nama libur (maks. 120), Berlaku untuk. Super Admin boleh mengosongkan entitas (= semua entitas); HR Admin wajib memilih entitas dan keterangan field menjelaskan alasannya. Peringatan (tidak menghalangi) bila tanggal sudah libur lain ("Tanggal ini sudah libur nasional (Hari Raya Natal).") atau jatuh di akhir pekan. Duplikat per tanggal dan entitas ditolak server (422 di field).
- **Hapus.** Tombol Hapus hanya di libur perusahaan yang boleh dihapus pengguna (libur semua entitas hanya Super Admin). Dialog "Hapus Libur akhir tahun?" menyebut tanggal panjang dan entitas yang kembali bekerja, dan bahwa kehadiran yang sudah tercatat tidak dihitung ulang.

### Route

Sumber di kode: `MENU_ROUTES` di `frontend/src/features/access/menu.ts`. Route menu dijaga oleh kode menu dari `GET /auth/me`; tanpa akses tampil "Tidak punya akses". `/` terbuka untuk semua pengguna yang sudah masuk, termasuk yang belum tertaut ke karyawan.

| Kode menu          | Path                               | Label              |
| ------------------ | ---------------------------------- | ------------------ |
| `home`             | `/`                                | Beranda            |
| `clock_in`         | `/clock-in`                        | Clock-in           |
| `my_attendance`    | `/saya/kehadiran`                  | Kehadiran saya     |
| `my_leave`         | `/saya/cuti-lembur`                | Cuti & lembur saya |
| `my_payslips`      | `/saya/slip-gaji`                  | Slip gaji          |
| `my_profile`       | `/saya/profil`                     | Profil saya        |
| `hr_dashboard`     | `/dashboard-hr`                    | Dashboard HR       |
| `employees`        | `/karyawan`                        | Karyawan           |
| `organization`     | `/organisasi` (`?tab=`)            | Organisasi         |
| `attendance_recap` | `/rekap-kehadiran`                 | Rekap kehadiran    |
| `approvals`        | `/persetujuan`                     | Persetujuan        |
| `payroll`          | `/payroll`                         | Payroll            |
| `reports`          | `/laporan`                         | Laporan            |
| `settings`         | `/pengaturan` (`?tab=`, `?tahun=`) | Pengaturan         |
| `audit_log`        | `/log-audit`                       | Log audit          |

Route di luar app shell (tanpa kode menu):

| Path                   | Layar                                            |
| ---------------------- | ------------------------------------------------ |
| `/masuk`               | A01 Masuk (`?next=` alamat tujuan setelah masuk) |
| `/masuk/verifikasi`    | A01 langkah 2FA                                  |
| `/masuk/aktifkan-2fa`  | A01 setup 2FA wajib                              |
| `/lupa-password`       | A02 langkah 1                                    |
| `/atur-ulang-password` | A02 langkah 2 (`#token=...`)                     |
| `/undangan`            | Buat password dari undangan (`#token=...`)       |
| `/status-sistem`       | Status sistem                                    |

## Komponen bersama

| Komponen       | Ketentuan                                                                                                                             |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| AppShell       | Sidebar per peran (bisa diciutkan; drawer di 375 px), header tetap                                                                    |
| DataTable      | Toolbar cari + filter + aksi; chip filter aktif; sort; pilih banyak + aksi massal; paginasi; skeleton; state kosong & tidak ada hasil |
| SidePanel      | Form/detail tanpa pindah halaman; fokus kembali ke pemicu; Esc menutup dengan tawaran simpan                                          |
| Form           | Label di atas, contoh format di bawah field, error di bawah field + ringkasan saat submit; tombol submit tidak pernah disabled        |
| StatusBadge    | Teks + warna: Menunggu, Disetujui, Ditolak, Draf, Dikunci                                                                             |
| StatCard       | Label, angka, pembanding kecil, klik ke daftar terfilter                                                                              |
| Stepper        | Tahap selesai / aktif / berikut                                                                                                       |
| ConfirmDialog  | Judul = aksi, isi = dampak, tombol = kata kerja (bukan Ya/Tidak)                                                                      |
| Toast & Banner | Toast hasil aksi (+ Urungkan bila bisa); banner untuk kondisi menetap                                                                 |
| SensitiveValue | Masking + tombol Tampilkan sesuai hak akses                                                                                           |

Implementasi di `frontend/src/components/` (lihat `docs/design/README.md` bagian _Komponen di kode_). Contoh semua state ada di galeri `/dev/komponen` (hanya mode pengembangan).

## State wajib

Setiap halaman, tabel, form, dan dialog: `loading` (skeleton), `empty` (dengan aksi berikutnya), `ready`, `error` (pesan + coba lagi, input tidak hilang), plus `warning` bila ada risiko (payroll, kontrak, saldo).

## Data contoh (seed dev)

PT Nusantara Teknologi dan PT Nusantara Digital; cabang Jakarta (Kantor Pusat), Bandung, Surabaya; 240 karyawan bernama Indonesia; gaji pokok Rp6–35 juta; periode Desember 2026 termasuk libur Natal dan cuti bersama.
