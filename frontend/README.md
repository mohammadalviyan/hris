# frontend

SPA React + TypeScript (Vite). Keputusan stack ada di `docs/02-architecture.md`.

## Versi

- Node: `.nvmrc` (jalankan `nvm use`)
- pnpm: field `packageManager` di `package.json` (aktifkan dengan `corepack enable` atau pasang versi yang sama)
- Lockfile `pnpm-lock.yaml` di-commit; CI memakai `pnpm install --frozen-lockfile`.

## Perintah

Jalankan dari folder ini, atau dari root dengan `pnpm --dir frontend <script>`.

| Script                          | Fungsi                                                                                                                                                                                     |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `pnpm dev`                      | Vite di port 5173. Proxy `/api` dan `/healthz` ke `http://localhost:8081` (ubah dengan env `HRIS_API_ORIGIN`). Buka `http://{slug}.localhost:5173`, mis. `http://nusantara.localhost:5173` |
| `pnpm build`                    | Typecheck lalu build produksi ke `dist/`                                                                                                                                                   |
| `pnpm lint`                     | ESLint (flat config, aturan type-checked)                                                                                                                                                  |
| `pnpm typecheck`                | `tsc -b`                                                                                                                                                                                   |
| `pnpm test`                     | Vitest + Testing Library (jsdom), sekali jalan                                                                                                                                             |
| `pnpm format:check`             | Prettier mode cek; `pnpm format` untuk merapikan                                                                                                                                           |
| `pnpm gen:api`                  | Belum aktif. Mulai HRIS-002 membuat client dari `backend/api/openapi.yaml`                                                                                                                 |
| `pnpm audit --audit-level high` | Cek kerentanan dependensi                                                                                                                                                                  |

## Struktur

```
src/app/              provider, router (code-based TanStack Router), query client
src/components/ui/    komponen shadcn/ui (tambah dengan `pnpm dlx shadcn@<versi> add <nama>`)
src/components/       komponen bersama (DataTable, SidePanel, StatusBadge, ...)
src/features/<modul>/ halaman dan hook per modul
src/api/              client API; hasil generate dari OpenAPI mulai HRIS-002
src/lib/              fungsi bersama kecil (`cn`)
src/test/             setup Vitest
```

## Catatan

- Token desain: `src/index.css` memetakan sebagian `docs/design/tokens.json` (font Plus Jakarta Sans, `brand-*`, `ink-*`, `surface-*`, `line-*`, sebagian status) dan mengarahkan variabel shadcn (`--primary` = `brand-600`). Pemetaan lengkap di HRIS-006.
- Font di-bundle dari `@fontsource-variable/plus-jakarta-sans`, tidak memanggil Google Fonts.
- shadcn CLI 4.24.1 menulis import `cn` sebagai `from "cn"` dan memasang paket npm `cn`. Setelah `shadcn add`, ganti import menjadi `@/lib/utils` dan hapus paket `cn` bila ikut terpasang.
- TypeScript dikunci di 6.0.x karena typescript-eslint 8.x belum mendukung TypeScript 7.
- pnpm menolak versi paket yang dirilis kurang dari 1 hari (`minimumReleaseAge` bawaan). Jangan menambah pengecualian di `pnpm-workspace.yaml` tanpa alasan.
