# backend

Go modular monolith. Akan di-scaffold oleh tugas HRIS-001 (lihat `docs/tasks.md` dan `docs/02-architecture.md`).

Rencana isi:

```
cmd/api/            server HTTP
cmd/worker/         worker job (River)
api/openapi.yaml    kontrak API, sumber codegen backend dan frontend
internal/<modul>/   auth, tenant, org, employee, attendance, leave, approval, payroll, report, audit
migrations/         migrasi goose
```
