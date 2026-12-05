# 05 — Aturan hitung payroll

> **Status verifikasi:** angka bertanda ⚠ belum diverifikasi ke sumber resmi terbaru. Semua angka di sini menjadi **seed data `rule_*`**, bukan konstanta di kode. Sebelum Gate 1, seluruh tarif dan golden test harus dicek konsultan pajak / praktisi payroll. Lihat juga [08-open-questions.md](08-open-questions.md).

## Urutan hitung per karyawan per periode

1. Ambil snapshot data per tanggal akhir periode: jabatan, gaji (effective-dated), status PTKP, kepesertaan BPJS, kontrak.
2. **Penerimaan tetap**: gaji pokok + tunjangan tetap, diprorata bila masuk/keluar di tengah periode.
3. **Penerimaan tidak tetap**: lembur (dari `overtime_requests` disetujui dalam cut-off), tunjangan variabel, bonus, THR (run `thr`).
4. **Potongan non-pajak**: potongan absensi (bila kebijakan tenant mengaktifkan), potongan lain.
5. **BPJS** karyawan dan perusahaan.
6. **PPh 21**: TER (Jan–Nov) atau perhitungan tahunan (Desember / bulan terakhir bekerja).
7. **Neto** = penerimaan − potongan − BPJS karyawan − PPh 21.
8. Simpan `calc_trace` (setiap langkah, input, aturan & versi aturan yang dipakai, termasuk mode pembulatan) agar setiap angka bisa ditelusuri di layar P03. `calc_trace` dan nominal per karyawan disimpan terenkripsi (lihat [03-data-model.md](03-data-model.md#payroll)).

Karyawan aktif tanpa data gaji yang berlaku tidak dihitung dan muncul sebagai peringatan.

## Pembulatan ⚠ nilai per komponen menunggu konsultan

- Semua nilai antara dihitung presisi penuh (decimal). Pembulatan hanya pada hasil per komponen dan hasil akhir.
- Mode dan satuan pembulatan per komponen dibaca dari tabel platform `rule_rounding` (bertanggal, masuk `rule_snapshot`), tidak di-hardcode di engine.
- Seed awal: `half_up` ke rupiah penuh untuk prorata, lembur, BPJS per program, PPh 21 bulanan, PPh 21 setahun, THR, dan neto; PKP setahun `floor` ke ribuan. Seed ditandai belum terverifikasi sampai dicek konsultan (pertanyaan #15 dan #4).

## Prorata

- Metode dapat dikonfigurasi per tenant: `calendar_days` atau `working_days` (default `working_days`).
- Rumus: komponen tetap × (hari dihitung / hari dalam periode menurut metode).
- Berlaku untuk karyawan baru, keluar, dan perubahan gaji di tengah periode (dipecah per segmen effective-dated).

## Lembur (PP 35/2021) ⚠ verifikasi ulang pengali

- Lembur = kerja melebihi 7 jam/hari (pola 6 hari) atau 8 jam/hari (pola 5 hari), atau melebihi 40 jam/minggu, atau kerja di hari istirahat mingguan/hari libur resmi.
- Batas: maks. 4 jam/hari dan 18 jam/minggu (di luar hari libur) — sistem memberi peringatan, bukan menolak.
- Upah sejam = 1/173 × upah sebulan. Upah sebulan = gaji pokok + tunjangan tetap (komponen `is_overtime_basis`). Bila upah memuat tunjangan tidak tetap dan pokok + tetap < 75% total upah, dasar = 75% total upah.
- Pengali (seed `rule_overtime_multipliers`):

| Pola | Jenis hari | Jam ke- | Pengali |
| --- | --- | --- | --- |
| 5 & 6 hari | Hari kerja | 1 | 1,5 |
| 5 & 6 hari | Hari kerja | 2 dst. | 2 |
| 6 hari | Hari istirahat/libur | 1–7 | 2 |
| 6 hari | Hari istirahat/libur | 8 | 3 |
| 6 hari | Hari istirahat/libur | 9–10 | 4 |
| 5 hari | Hari istirahat/libur | 1–8 | 2 |
| 5 hari | Hari istirahat/libur | 9 | 3 |
| 5 hari | Hari istirahat/libur | 10–11 | 4 |

## BPJS ⚠

Dasar upah = komponen `is_bpjs_basis` (default gaji pokok + tunjangan tetap), tidak kurang dari upah minimum wilayah cabang.

| Program | Perusahaan | Karyawan | Catatan |
| --- | --- | --- | --- |
| Kesehatan (JKN) | 4% | 1% | Batas atas upah Rp12.000.000 (terverifikasi); anggota keluarga tambahan +1% per orang dipotong dari karyawan |
| JHT | 3,7% ⚠ | 2% ⚠ | |
| JKK | 0,24%–1,74% ⚠ | — | Sesuai tingkat risiko di `entities.jkk_risk_rate` |
| JKM | 0,3% ⚠ | — | |
| JP | 2% ⚠ | 1% ⚠ | Batas atas upah disesuaikan tiap tahun ⚠ — ambil nilai berlaku dari BPJS TK |
| JKP | — | — | Dibiayai pemerintah + rekomposisi iuran JKK/JKM; tidak menambah potongan |

Sumber terverifikasi: iuran JKN PPU 5% (4% pemberi kerja, 1% pekerja), batas upah Rp12 juta.

## PPh 21 (PP 58/2023, PMK 168/2023) ⚠ verifikasi detail

### Kategori TER dari status PTKP

| Kategori | Status PTKP |
| --- | --- |
| A | TK/0, TK/1, K/0 |
| B | TK/2, TK/3, K/1, K/2 |
| C | K/3 |

### Masa Januari–November (pegawai tetap)

`PPh21 bulan = TER_bulanan(kategori, bruto_bulan) × bruto_bulan`

Bruto bulan = seluruh penerimaan bulan itu (gaji, tunjangan, lembur, bonus, THR yang dibayar bulan itu) + premi JKK, JKM, dan BPJS Kesehatan yang dibayar perusahaan ⚠. Iuran JHT/JP bagian perusahaan tidak masuk bruto ⚠.

Tabel lapisan TER bulanan (A: 44 lapisan, B: 40, C: 41) di-seed dari lampiran PP 58/2023 ke `rule_ter_rates`.

### Masa Desember atau masa terakhir bekerja (perhitungan setahun)

1. Bruto setahun = jumlah bruto Jan–Des (atau sampai bulan terakhir bekerja).
2. Biaya jabatan = 5% × bruto, maks. Rp500.000/bulan, Rp6.000.000/tahun.
3. Iuran pensiun/JHT/JP yang dibayar karyawan dikurangkan.
4. Neto setahun = bruto − biaya jabatan − iuran karyawan.
5. PKP = neto − PTKP, dibulatkan ke bawah ke ribuan (minimum 0).
6. PPh setahun = tarif progresif Pasal 17: 5% s/d Rp60 jt; 15% > 60–250 jt; 25% > 250–500 jt; 30% > 500 jt–5 M; 35% > 5 M.
7. PPh Desember = PPh setahun − total PPh Jan–Nov yang sudah dipotong (bisa negatif → kelebihan dikembalikan sesuai aturan; perilaku dikonfirmasi ⚠).

PTKP (seed `rule_ptkp`): diri sendiri Rp54.000.000; tambahan kawin Rp4.500.000; tambahan per tanggungan Rp4.500.000 (maks. 3) ⚠.

Karyawan masuk/keluar di tengah tahun: masa terakhir dihitung setahun atas bulan yang bekerja (aturan disetahunkan atau tidak ⚠ konfirmasi).

### Beberapa run dalam satu periode ⚠ konfirmasi konsultan

Satu periode (masa pajak) bisa berisi run `regular`, beberapa `supplementary`, dan `thr` per hari raya (lihat [03-data-model.md](03-data-model.md#payroll)). PPh 21 dihitung kumulatif per karyawan per periode:

1. Bruto periode = bruto run ini + bruto run lain di entitas dan periode yang sama yang sudah dikunci.
2. PPh periode = TER_bulanan(kategori, bruto periode) × bruto periode (Jan–Nov), atau perhitungan setahun (Desember / masa terakhir).
3. PPh run ini = PPh periode − PPh yang sudah dipotong di run terkunci tersebut.

Run mencatat run terkunci yang dipakainya di `based_on_locked_run_ids`. Bila saat lock daftar itu berbeda dengan run terkunci yang ada, lock ditolak dan run harus dihitung ulang. Perhitungan setahun memakai seluruh run terkunci tahun itu. Run `supplementary` yang mengoreksi periode lalu dibayar dan dipajaki di periode run itu sendiri ⚠.

### Pegawai tidak tetap (bukan MVP)

TER harian: 0% untuk rata-rata bruto harian s/d Rp450.000; 0,5% untuk > Rp450.000 s/d Rp2.500.000; di atas itu memakai ketentuan lain ⚠.

## THR (Permenaker 6/2016) ⚠

- Masa kerja ≥ 12 bulan terus-menerus: 1 × upah sebulan.
- Masa kerja ≥ 1 bulan dan < 12 bulan: masa kerja (bulan) / 12 × upah sebulan.
- Upah = gaji pokok + tunjangan tetap (komponen `is_thr_basis`).
- Dibayar paling lambat 7 hari sebelum hari raya keagamaan karyawan; run `thr` per hari raya.
- PPh 21 atas THR ikut TER di bulan pembayaran.

## Kompensasi PKWT (PP 35/2021) — Fase 2, tapi rumus disiapkan

`kompensasi = masa_kerja_bulan / 12 × upah sebulan` untuk PKWT yang berakhir dengan masa kerja ≥ 1 bulan; diberikan juga saat perpanjangan (atas periode sebelum perpanjangan).

## Peringatan payroll run (ditampilkan di P02)

- Karyawan tanpa rekening utama, tanpa NPWP/NIK valid, atau tanpa status PTKP.
- Karyawan aktif tanpa data gaji (tidak ikut dihitung).
- Gaji pokok di bawah upah minimum cabang.
- Neto naik/turun > 20% dibanding bulan lalu.
- Karyawan baru/keluar (prorata) dan perubahan gaji di tengah periode.
- Lembur melebihi batas jam.

## Golden test

Lokasi: `backend/internal/payroll/testdata/golden/*.yaml`. Satu file = satu kasus. Test membaca input, menjalankan `engine.Calculate`, dan membandingkan setiap baris output secara persis.

```yaml
name: tk0-gaji-10jt-januari
period: 2026-01
rules_effective: 2026-01-01
employee:
  ptkp_status: TK/0
  work_pattern: 5_day
  join_date: 2024-03-01
  bpjs: { jp_enrolled: true, extra_family_count: 0 }
earnings:
  - { code: BASE, amount: 10000000, fixed: true }
  - { code: ALW_TRANSPORT, amount: 1000000, fixed: true }
overtime: []
prior_locked_runs: []   # run terkunci lain di periode yang sama: { kind, gross, pph21 }
expected:            # diisi dari perhitungan konsultan, bukan dari output kode
  bpjs_employee: { kes: 0, jht: 0, jp: 0 }
  bpjs_employer: { kes: 0, jht: 0, jkk: 0, jkm: 0, jp: 0 }
  pph21: 0
  net: 0
source: "konsultan X, tanggal"   # wajib diisi
```

Kasus minimum sebelum Gate 1: TK/0, K/1, K/3; gaji di atas batas upah BPJS Kesehatan dan JP; karyawan masuk tengah bulan; keluar bulan Juni (masa terakhir); lembur hari kerja dan hari libur pola 5 hari; THR masa kerja 7 bulan; THR dan gaji regular di periode yang sama; run susulan setelah run regular dikunci; Desember dengan rekonsiliasi.
