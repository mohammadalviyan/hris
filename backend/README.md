# backend

Go modular monolith (lihat `docs/02-architecture.md`). Perintah ada di `Makefile` root dan bagian "Perintah" di `CLAUDE.md`.

```
cmd/api/            server HTTP di :8081 (GET /healthz, nanti /api/v1)
cmd/worker/         worker job (River, mulai dipakai saat job pertama ada)
cmd/hrisctl/        CLI operator platform (tenant create, HRIS-003; holidays import, HRIS-014)
api/openapi.yaml    kontrak API, sumber codegen backend dan frontend (HRIS-002)
internal/platform/  config dari env, logger slog JSON, pool pgx, helper transaksi
internal/<modul>/   auth, tenant, org, employee, attendance, leave, approval, payroll, report, audit
migrations/         migrasi goose (SQL)
seed/holidays/      libur nasional dan cuti bersama per tahun dari SKB 3 Menteri, untuk `hrisctl holidays import`
dev/                skrip khusus lingkungan dev (init role dan database postgres, seed, hapus sisa tenant test)
```

Konfigurasi dari environment (`.env.example` di root):

| Variabel | Wajib | Default | Dipakai |
| --- | --- | --- | --- |
| `DATABASE_URL` | ya | | api, worker (role `hris_app`) |
| `HTTP_ADDR` | tidak | `:8081` | api |
| `LOG_LEVEL` | tidak | `info` | api, worker (`debug`, `info`, `warn`, `error`) |
| `DATABASE_OWNER_URL` | untuk migrasi dan hrisctl | | `make migrate`, hrisctl (role `hris_owner`) |
| `TEST_DATABASE_URL` | tidak | | test integrasi (role `hris_app`, database `hris_test`); dilewati bila kosong |
| `TEST_DATABASE_OWNER_URL` | bila `TEST_DATABASE_URL` diisi | | fixture dan migrasi test (role `hris_owner`, database yang sama) |
