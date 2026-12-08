# Libur nasional dan cuti bersama

Data untuk tabel platform `holidays`, dimuat dengan:

```sh
hrisctl holidays import --file backend/seed/holidays/2026.csv
```

`make seed` (`backend/dev/seed.sh`) memuat semua file di folder ini. Operator memakai perintah yang sama di produksi. Perintah aman dijalankan ulang. `--replace` menghapus libur di tahun yang sama yang tidak ada di file, untuk SKB yang direvisi.

Format CSV: `date,name,type,source`. `type` bernilai `national` (libur nasional) atau `collective_leave` (cuti bersama). `source` adalah dasar hukum. Libur dua hari ditulis dua baris.

Aturan: hanya tanggal yang sudah dicocokkan dengan sumber resmi pemerintah. Tanggal yang belum bisa diverifikasi tidak dimasukkan dan dicatat di `docs/08-open-questions.md`.

| File | Dasar hukum | Diverifikasi terhadap | Isi |
| --- | --- | --- | --- |
| `2026.csv` | SKB Menag, Menaker, MenPANRB No. 1497/2025, 2/2025, 5/2025 (19 Sep 2025) | [setneg.go.id](https://www.setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2026) (PDF SKB di kemenkopmk.go.id) | 17 hari libur nasional, 8 hari cuti bersama |
| `2027.csv` | SKB Menag, Menaker, MenPANRB No. 1205/2026, 3/2026, 2/2026 (15 Sep 2026) | [setneg.go.id](https://setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2027), [kemenkopmk.go.id](https://kemenkopmk.go.id/node/6444) | 18 hari libur nasional, 8 hari cuti bersama |

Dicek 8 Desember 2026. Nama hari mengikuti halaman Setneg. Cuti bersama diberi awalan "Cuti bersama". Isra Mikraj 2027 diberi tahun Hijriah dari rilis Kemenko PMK karena muncul dua kali (5 Januari 1448 H, 26 Desember 1449 H). Menurut SKB, tanggal Idulfitri dan Iduladha mengikuti Keputusan Menteri Agama (sidang isbat). Bila tanggalnya bergeser, perbaiki file lalu jalankan import dengan `--replace`.
