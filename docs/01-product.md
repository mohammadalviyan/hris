# 01 — Produk

## Ringkasan

HRIS SaaS untuk perusahaan perkantoran di Indonesia. Pembeda utama: payroll yang patuh regulasi lokal (PPh 21 TER, BPJS, THR, PKWT/pesangon) dan data yang disimpan di Indonesia sesuai UU PDP.

## Keputusan produk (4 Des 2026)

| Topik | Keputusan | Dampak ke desain |
| --- | --- | --- |
| Model produk | SaaS untuk banyak perusahaan | Multi-tenant sejak awal; billing per karyawan aktif (di luar MVP) |
| Skala | > 200 karyawan per perusahaan; multi-entitas (PT) dan multi-cabang | Entitas (NPWP) dan cabang (UMK, geofence, zona waktu) bagian inti data model |
| Industri | Perkantoran | Pola kerja 5 hari, jam kantor tetap. Shift kompleks dan TER harian bukan MVP |
| Payroll | MVP hanya hitung dan slip | Disbursement & integrasi bank = Fase 2; data rekening tetap dikumpulkan |
| Absensi | Face recognition + lokasi, tanpa fingerprint | Liveness detection, geofence per cabang, consent biometrik |
| Lokasi data | Wajib di Indonesia | Hosting, DB, storage, vendor wajah di region Indonesia |
| Tim | Solo developer + AI agent | Modular monolith, kontrak API tertulis, golden test payroll |
| Platform | Web dulu (responsif); mobile native menyusul | Clock-in via kamera + geolokasi browser |

## Peran

| Peran | Ringkasan |
| --- | --- |
| Super Admin | Pemilik akun perusahaan: semua menu, pengguna & peran, log audit |
| HR Admin | Karyawan (termasuk dokumen pribadi dan membuka NIK/NPWP/rekening), organisasi, kehadiran, cuti, kebijakan; tidak melihat nominal gaji |
| Payroll Admin | Payroll (aksi run per entitas dalam scope entitas), gaji, komponen gaji, laporan pajak/BPJS; membaca cuti & lembur yang disetujui; tidak menyetujui pengajuan |
| Atasan | Melihat tim langsung (tanpa dokumen, data sensitif, dan gaji), menyetujui cuti/lembur/koreksi absen |
| Karyawan | Menu "Saya": clock-in, cuti, lembur, slip, profil; bagan organisasi tim sendiri |

Setiap pengguna selalu juga Karyawan, kecuali Super Admin pertama dari `hrisctl` sampai akun itu ditautkan ke data karyawannya. Atasan tidak ditetapkan manual: diturunkan dari relasi atasan di data pekerjaan. Matriks akses lengkap: [06-modules.md](06-modules.md#rbac).

## Cakupan

**MVP:** auth & RBAC, organisasi, data karyawan, absensi wajah + lokasi, cuti & lembur dengan approval, payroll (hitung, review, kunci, slip PDF, 1721-A1), ESS, laporan dasar, pengaturan, log audit.

**Fase 2:** disbursement & integrasi bank, reimbursement/klaim, onboarding/offboarding + kalkulator pesangon, export akuntansi, e-Bupot.

**Fase 3:** rekrutmen (ATS), kinerja (KPI/360), dashboard analitik, Open API + webhook, aplikasi mobile native, LMS, kasbon.

## Gerbang rilis

- **Gate 1 (akhir MVP):** payroll dijalankan paralel dengan sistem lama pelanggan pertama dan hasilnya cocok.
- **Gate 2 (sebelum Fase 3):** MVP dipakai rutin oleh pelanggan pertama.
