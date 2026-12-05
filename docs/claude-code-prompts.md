# Prompt untuk Claude Code

## 0. Persiapan (sekali)

```sh
cd ~/Project/personal/hris
claude plugin marketplace add ~/Project/personal/bekal   # atau: mohammadalviyan/bekal
claude plugin install bekal@bekal
claude
```

Plugin bekal sudah terpasang (5 Des 2026); mulai sesi baru agar skill dan hook-nya aktif. Link wireframe dan token design system sudah ada di `docs/07-ui-screens.md` dan `docs/design/`.

## 1. Sesi pertama: orientasi (tanpa menulis kode)

```text
Baca CLAUDE.md dan seluruh docs/ (mulai dari docs/README.md). Jangan menulis kode dulu.
Laporkan: (1) ringkasan pemahamanmu dalam 10 baris, (2) hal yang bertentangan atau ambigu antar dokumen,
(3) pertanyaan yang memblokir HRIS-001 s/d HRIS-006. Branch kerja: master.
```

## 2. Fondasi, satu per satu

```text
/bekal:orchestrate solo HRIS-001 dari docs/tasks.md
```

Setelah scaffold ada:

```text
/bekal:project-profile refresh
```

Lanjut berurutan (tunggu review dan cek hasilnya tiap tugas):

```text
/bekal:orchestrate solo HRIS-002 dari docs/tasks.md
/bekal:orchestrate HRIS-003 dari docs/tasks.md
/bekal:orchestrate HRIS-004 dari docs/tasks.md
```

## 3. Batch per milestone

Setelah M0 selesai dan di-commit:

```text
/bekal:orchestrate-batch docs/tasks.md, hanya milestone M1, ikuti "Bergantung pada", maksimal 5 tugas commit
```

Hapus kata `commit` bila ingin meninjau dulu sebelum commit.

## 4. Banyak sesi paralel

Pakai git worktree terpisah per alur yang tidak berbagi file atau kontrak, misalnya setelah M1:

```sh
git worktree add ../hris-m2 -b m2-attendance master
git worktree add ../hris-m3 -b m3-leave master
```

Satu sesi Claude Code per worktree. Perubahan `backend/api/openapi.yaml` dan migrasi di dua worktree sekaligus akan bentrok: gabungkan ke `master` satu per satu dan jalankan `make gen` setelah merge. M4 (payroll) dikerjakan setelah M2 dan M3 masuk `master` karena bergantung pada keduanya.

## 5. Prompt khusus payroll

```text
/bekal:orchestrate solo HRIS-024 dari docs/tasks.md.
Patuhi docs/05-payroll-rules.md persis. Paket engine harus murni (tanpa DB, tanpa time.Now, tanpa float).
Buat semua kasus golden minimum; expected yang belum dicek konsultan tandai pending_verification, jangan diisi dari output kode.
```

## 6. Review sebelum rilis

```text
/bekal:code-review master~N   # N = jumlah commit sejak titik yang ingin ditinjau
Fokus: isolasi tenant (RLS), scope peran, masking data sensitif, uang tanpa float, aturan bertanggal.
```
