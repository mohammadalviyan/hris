# 07 — Layar

Spesifikasi detail per layar (tata letak, field, state, aksi): [09-ui-spec.md](09-ui-spec.md), salinan dari [dokumen claude.ai](https://claude.ai/artifact/4BGmAVkMWPbpA8RRo9vgjz).

- Wireframe dan desain P0 (Claude Design): https://claude.ai/artifact/24ZAyXZmn7hELWoouAUvDs. Setiap layar punya file wireframe (`<ID>-<nama>`), file state (`<ID>-state`: loading, kosong, error), dan versi high-fidelity berawalan `HF-`. Versi 375 px berakhiran `-375`.
- Design system: https://claude.ai/artifact/CXVJMhjoVscUymarpUzijV, tokennya disalin ke [design/tokens.json](design/tokens.json). Frontend memakai token ini di atas shadcn/ui + Tailwind; bila ada bagian yang belum tercakup token, pakai default shadcn dulu.

## Inventaris (30 layar, 14 P0)

| ID | Layar | Peran | Prioritas | Wireframe |
| --- | --- | --- | --- | --- |
| A01 | Masuk (+ 2FA) | Semua | P0 | `A01-masuk`, `A01-state` |
| A02 | Atur ulang password | Semua | P1 | Belum ada; spesifikasi di 09-ui-spec.md |
| D01 | Dashboard HR | Super Admin, HR, Payroll | P0 | `D01-dashboard-hr`, `D01-state` |
| D02 | Beranda karyawan | Semua | P0 | `D02-beranda-karyawan`, `D02-beranda-375`, `D02-state` |
| K01 | Daftar karyawan | HR, Atasan | P0 | `K01-daftar-karyawan`, `K01-state` |
| K02 | Detail karyawan (tab) | HR, Atasan | P0 | `K02-detail-karyawan`, `K02-state` |
| K03 | Tambah / ubah karyawan (4 langkah; HR Admin 3, tanpa Gaji) | HR | P0 | `K03-tambah-karyawan`, `K03-state` |
| K04 | Impor karyawan | HR | P1 | |
| O01 | Struktur organisasi + bagan | HR (kelola); bagan untuk semua sesuai jangkauan | P1 | |
| T01 | Clock-in / clock-out | Karyawan | P0 | `T01-clock-in`, `T01-375-1`…`8` |
| T02 | Kehadiran saya | Karyawan | P1 | |
| T03 | Rekap kehadiran | HR, Atasan, Payroll (baca, cuti & lembur disetujui) | P0 | `T03-rekap-kehadiran`, `T03-state` |
| T04 | Daftarkan wajah (consent + rekam) | Karyawan | P0 | `T04-daftarkan-wajah`, `T04-rekam-wajah`, `T04-state` |
| C01 | Cuti & lembur saya | Karyawan | P1 | |
| C02 | Ajukan cuti (panel samping) | Karyawan | P0 | `C02-ajukan-cuti`, `C02-ajukan-cuti-375`, `C02-state` |
| C03 | Ajukan lembur (panel samping) | Karyawan | P1 | |
| C04 | Persetujuan | Atasan, HR | P0 | `C04-persetujuan`, `C04-state` |
| C05 | Kalender tim | Atasan, HR | P1 | |
| P01 | Daftar payroll | Payroll | P0 | `P01-daftar-payroll`, `P01-state` |
| P02 | Detail payroll run | Payroll | P0 | `P02-detail-payroll-run`, `P02-state` |
| P03 | Rincian gaji karyawan (calc trace) | Payroll | P1 | |
| P04 | Slip gaji saya | Karyawan | P0 | `P04-slip-gaji`, `P04-slip-gaji-375`, `P04-state` |
| P05 | Komponen gaji | Payroll | P1 | |
| L01 | Laporan | Sesuai peran | P1 | |
| S01 | Profil perusahaan | Super Admin | P1 | |
| S02 | Kebijakan kehadiran & geofence | HR | P1 | |
| S03 | Kebijakan cuti & hari libur | HR | P1 | |
| S04 | Pengguna & peran | Super Admin | P1 | |
| S05 | Log audit | Super Admin | P1 | |
| E01 | Profil saya | Karyawan | P1 | |

## Navigasi

Sidebar dua grup: **Saya** (semua peran: Beranda, Clock-in, Kehadiran saya, Cuti & lembur saya, Slip gaji, Profil saya) dan **Area kerja** (sesuai peran: Dashboard HR, Karyawan, Organisasi, Rekap kehadiran, Persetujuan, Payroll, Laporan, Pengaturan). Header: pemilih entitas/cabang, pencarian, notifikasi, profil. A01/A02 di luar app shell.

Pemilih entitas/cabang hanya mempersempit tampilan dan disimpan di `localStorage` per id pengguna (tidak ikut ke perangkat lain, tanpa endpoint baru). Server tetap menegakkan scope; pilihan tersimpan yang sudah di luar scope kembali ke "Semua entitas".

### Perilaku app shell (HRIS-006)

Kode: `frontend/src/components/app-shell/`, dipasang sebagai layout route `appRoute` (`frontend/src/app/app-layout.tsx`).

- **Sidebar.** Grup dan item dari `useNavigation()` (menu `GET /auth/me`), jadi menu mengikuti peran tanpa daftar kedua di frontend. Menu aktif memakai `aria-current="page"`. Di ≥ 1024 px sidebar tetap di kiri dan bisa diciutkan ke ikon saja ("Ciutkan menu"/"Lebarkan menu"); pilihan disimpan di `localStorage` `hris.sidebar.collapsed`. Di < 1024 px (termasuk 375 px) sidebar menjadi drawer dari tombol "Buka menu" di header; drawer tertutup setelah memilih menu dan fokus kembali ke tombol.
- **Header.** Pemilih entitas/cabang lalu menu akun (nama, email, "Lihat status sistem", "Keluar"). Pencarian global dan notifikasi **belum** dipasang karena belum ada endpointnya; menyusul bersama modul yang menyediakannya.
- **Pemilih entitas/cabang.** Hanya tampil untuk Super Admin, HR Admin, dan Payroll Admin (peran yang melihat data lintas cabang). Kunci penyimpanan `hris.work-context.{userId}`; nilai `{entityId, branchId}`, "Semua entitas" = kunci dihapus. Pilihan dicek terhadap daftar opsi dan `scope` dari `/auth/me`; bila entitas tidak bisa dipilih utuh, tidak ada di daftar, atau di luar scope, kembali ke "Semua entitas" dan kunci dihapus. Entitas induk dari cabang dalam scope tampil sebagai judul grup tanpa opsi "Semua cabang". Zona waktu tampilan jam mengikuti cabang terpilih (default `Asia/Jakarta`). Halaman membaca pilihan lewat `useWorkContext()` dan mengirimnya sebagai `entity_id`/`branch_id` (`selectionQuery`).
- **Sumber daftar entitas/cabang.** Sampai HRIS-007 menyediakan endpoint, `workContextOptionsQuery` (`frontend/src/features/work-context/work-context-source.ts`) mengembalikan daftar kosong sehingga pemilih hanya berisi "Semua entitas". HRIS-007 perlu menyediakan: `GET /entities` (id, nama; terfilter scope) dan `GET /branches` (id, nama, `entity_id`, zona waktu IANA `time_zone`; terfilter scope, termasuk cabang yang entitasnya di luar scope entitas), keduanya daftar ringan tanpa paginasi untuk pemilih, lalu ganti `queryFn` tersebut. Endpoint daftar lain menerima `entity_id`/`branch_id` (sudah di `04-api.md`).
- **Konten.** Satu `<main id="konten-utama">` dengan tautan lewati "Lewati ke konten utama". Setiap halaman membuka dengan `PageHeader` (h1). Halaman auth (A01/A02, undangan) dan `/status-sistem` tetap di luar shell.
- **Galeri komponen.** `/dev/komponen` (di dalam shell, tidak di menu) menampilkan setiap komponen bersama dengan state siap, loading, kosong, dan error. Route hanya didaftarkan bila `import.meta.env.DEV`, jadi tidak ikut build produksi.

### Route

Sumber di kode: `MENU_ROUTES` di `frontend/src/features/access/menu.ts`. Route menu dijaga oleh kode menu dari `GET /auth/me`; tanpa akses tampil "Tidak punya akses". `/` terbuka untuk semua pengguna yang sudah masuk, termasuk yang belum tertaut ke karyawan.

| Kode menu | Path | Label |
| --- | --- | --- |
| `home` | `/` | Beranda |
| `clock_in` | `/clock-in` | Clock-in |
| `my_attendance` | `/saya/kehadiran` | Kehadiran saya |
| `my_leave` | `/saya/cuti-lembur` | Cuti & lembur saya |
| `my_payslips` | `/saya/slip-gaji` | Slip gaji |
| `my_profile` | `/saya/profil` | Profil saya |
| `hr_dashboard` | `/dashboard-hr` | Dashboard HR |
| `employees` | `/karyawan` | Karyawan |
| `organization` | `/organisasi` | Organisasi |
| `attendance_recap` | `/rekap-kehadiran` | Rekap kehadiran |
| `approvals` | `/persetujuan` | Persetujuan |
| `payroll` | `/payroll` | Payroll |
| `reports` | `/laporan` | Laporan |
| `settings` | `/pengaturan` | Pengaturan |
| `audit_log` | `/log-audit` | Log audit |

Route di luar app shell (tanpa kode menu):

| Path | Layar |
| --- | --- |
| `/masuk` | A01 Masuk (`?next=` alamat tujuan setelah masuk) |
| `/masuk/verifikasi` | A01 langkah 2FA |
| `/masuk/aktifkan-2fa` | A01 setup 2FA wajib |
| `/lupa-password` | A02 langkah 1 |
| `/atur-ulang-password` | A02 langkah 2 (`#token=...`) |
| `/undangan` | Buat password dari undangan (`#token=...`) |
| `/status-sistem` | Status sistem |

## Komponen bersama

| Komponen | Ketentuan |
| --- | --- |
| AppShell | Sidebar per peran (bisa diciutkan; drawer di 375 px), header tetap |
| DataTable | Toolbar cari + filter + aksi; chip filter aktif; sort; pilih banyak + aksi massal; paginasi; skeleton; state kosong & tidak ada hasil |
| SidePanel | Form/detail tanpa pindah halaman; fokus kembali ke pemicu; Esc menutup dengan tawaran simpan |
| Form | Label di atas, contoh format di bawah field, error di bawah field + ringkasan saat submit; tombol submit tidak pernah disabled |
| StatusBadge | Teks + warna: Menunggu, Disetujui, Ditolak, Draf, Dikunci |
| StatCard | Label, angka, pembanding kecil, klik ke daftar terfilter |
| Stepper | Tahap selesai / aktif / berikut |
| ConfirmDialog | Judul = aksi, isi = dampak, tombol = kata kerja (bukan Ya/Tidak) |
| Toast & Banner | Toast hasil aksi (+ Urungkan bila bisa); banner untuk kondisi menetap |
| SensitiveValue | Masking + tombol Tampilkan sesuai hak akses |

Implementasi di `frontend/src/components/` (lihat `docs/design/README.md` bagian *Komponen di kode*). Contoh semua state ada di galeri `/dev/komponen` (hanya mode pengembangan).

## State wajib

Setiap halaman, tabel, form, dan dialog: `loading` (skeleton), `empty` (dengan aksi berikutnya), `ready`, `error` (pesan + coba lagi, input tidak hilang), plus `warning` bila ada risiko (payroll, kontrak, saldo).

## Data contoh (seed dev)

PT Nusantara Teknologi dan PT Nusantara Digital; cabang Jakarta (Kantor Pusat), Bandung, Surabaya; 240 karyawan bernama Indonesia; gaji pokok Rp6–35 juta; periode Desember 2026 termasuk libur Natal dan cuti bersama.
