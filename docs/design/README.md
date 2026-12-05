# Design system HRIS MVP

Salinan design system [HRIS MVP](https://claude.ai/artifact/CXVJMhjoVscUymarpUzijV) dari Claude Design per 4 Des 2026. File di repo yang berlaku bila berbeda.

- `tokens.json`: token warna, tipografi, spasi, radius, bayangan, ukuran. HRIS-006 memetakannya ke variabel CSS + tema Tailwind/shadcn.
- `components-reference.css`: gaya komponen versi Claude Design (kelas `hr-*`). Hanya acuan visual; komponen asli dibangun dengan shadcn/ui + Tailwind.
- Wireframe dan desain high-fidelity per layar: [07-ui-screens.md](../07-ui-screens.md).

---

Design system ringkas untuk HRIS SaaS pasar Indonesia (perusahaan perkantoran > 200 karyawan, multi-entitas dan multi-cabang). Disusun dari dokumen *HRIS MVP — Spesifikasi UI* dan wireframe P0 yang sudah disetujui (4 Des 2026). Nama produk belum ditetapkan, jadi logo tampil sebagai kotak merek + teks "[Nama produk]".

## Prinsip

1. **Tenang dan padat informasi.** Pengguna HR membuka aplikasi seharian. Utamakan tabel yang mudah dipindai daripada kartu dekoratif. Satu warna merek (toska), sisanya netral.
2. **Bingkai stabil.** Sidebar, header, dan pemilih entitas/cabang selalu di tempat yang sama.
3. **Setiap angka bisa ditelusuri.** Kartu angka, saldo cuti, nominal payroll adalah tautan ke asal hitungannya.
4. **Aksi berisiko jelas dan bisa dibatalkan.** Dialog menyebut dampak; toast menawarkan Urungkan.
5. **Empat state di setiap container**: loading, kosong, siap, error — plus peringatan bila ada risiko.

## Bahasa dan konten

- Bahasa Indonesia, *sentence case*, tanpa titik di label dan tombol.
- Tombol = kata kerja + objek: "Ajukan cuti", "Kunci payroll", "Tambah karyawan". Tidak pernah "OK", "Ya", "Submit".
- Pesan error menyebut apa yang salah dan cara memperbaiki: "NIK harus 16 digit (sekarang 15 digit)".
- Format: Rupiah `Rp12.500.000` (ringkas di kartu angka: `Rp3,68 M`, `Rp412,3 jt`), tanggal `4 Des 2026`, jam 24-jam `08:05`, zona waktu `WIB/WITA/WIT` mengikuti cabang.
- Sapa pengguna dengan "Anda"; nama orang ditulis lengkap pada pertama kali.

## Warna

Satu tema terang. **Toska `brand-600`** hanya untuk aksi utama, menu aktif, progres, dan tahap selesai. Teks memakai `ink` dan `ink-muted`; garis memakai `line` (dekoratif) dan `ink-faint` (border kontrol, 3:1).

Warna status **selalu disertai teks** dan hanya berarti status:

| Arti | Token | Dipakai untuk |
|---|---|---|
| Menunggu / peringatan | `status-kuning-*` | Menunggu, Ditinjau, kontrak ≤ 30 hari, kode T, banner peringatan |
| Berhasil | `status-hijau-*` | Disetujui, Aktif, Slip terbit, kode H, clock-in sukses |
| Gagal / error | `status-merah-*` | Ditolak, kode A, error field, banner error; `status-merah-solid` untuk tombol merusak |
| Netral / draf | `status-abu-*` | Draf, Nonaktif, Belum clock-in, kode L |
| Final / info | `status-biru-*` | Dikunci, kode C (cuti), banner info |
| Sakit | `status-ungu-*` | Kode S di rekap kehadiran |

Semua pasangan teks lolos 4.5:1 (lihat catatan `usage` tiap token).

## Tipografi

**Plus Jakarta Sans** (Google Fonts, dirancang di Jakarta) untuk semua teks; angka selalu `font-variant-numeric: tabular-nums` agar kolom Rupiah sejajar. Skala: `display` 28, `title-1` 22, `title-2` 16, `body` 14, `table`/`label` 13, `caption` 12, `number-xl` 28. Tidak ada teks isi di bawah 12px.

## Spasi, radius, bayangan

Grid 4px: `space-1` 4 · `space-2` 8 · `space-3` 12 · `space-4` 16 · `space-5` 20 · `space-6` 24 · `space-8` 32. Kontrol 32/40/48px (`control-*`; 48px untuk 375 px dan Clock-in). Radius `radius-md` 8 untuk kontrol, `radius-lg` 12 untuk kartu/tabel/panel, `radius-full` untuk badge, chip, avatar. Bayangan hanya tiga: `shadow-card` (hampir datar), `shadow-panel`, `shadow-dialog`.

## Ikon

Garis (stroke) 1.75–2px, ujung bulat, 16px di kontrol dan 20px di navigasi, warna mengikuti teks (`currentColor`). Gaya setara set ikon *Lucide*. Ikon tanpa teks wajib punya `aria-label`. Tidak memakai emoji.

## Komponen

Nama komponen sama dengan tabel *Komponen bersama* di spesifikasi agar pemetaan ke kode (React + shadcn/ui + Tailwind) langsung: **AppShell**, **TabelData**, **PanelSamping**, **Form**, **BadgeStatus**, **KartuAngka**, **StepperStatus**, **DialogKonfirmasi**, **ToastBanner**, **NilaiSensitif**, ditambah **Tombol**. Setiap komponen punya pratinjau dan panduan; gaya ada di `components/bundle.css` sebagai kelas `hr-*` yang membaca variabel token. Belum ada bundle JavaScript: komponen ini adalah spesifikasi visual, bukan pustaka siap pakai.

## Aksesibilitas

Target WCAG 2.2 AA: fokus terlihat (`focus` 2px, offset 2px), semua kontrol bisa dipakai dengan keyboard, target sentuh ≥ 44px di 375 px, status tidak mengandalkan warna saja.
