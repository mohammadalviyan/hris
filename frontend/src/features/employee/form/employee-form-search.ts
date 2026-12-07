/**
 * Search param K03. Diimpor router (chunk utama), jadi tanpa Zod.
 *
 * - `/karyawan/baru?draf=<id>`: lanjutkan draf di langkah terakhirnya.
 * - `/karyawan/{id}/ubah?langkah=3`: buka form ubah di langkah tertentu (1-based).
 */
export interface EmployeeCreateSearch {
  readonly draf?: string | undefined
}

export interface EmployeeEditSearch {
  readonly langkah?: number | undefined
}

const DRAFT_ID = /^[0-9A-Za-z-]{1,64}$/

export function validateEmployeeCreateSearch(
  search: Record<string, unknown>,
): EmployeeCreateSearch {
  const draft = search.draf
  return { draf: typeof draft === 'string' && DRAFT_ID.test(draft) ? draft : undefined }
}

export function validateEmployeeEditSearch(search: Record<string, unknown>): EmployeeEditSearch {
  const raw = search.langkah
  const step = typeof raw === 'number' ? raw : typeof raw === 'string' ? Number(raw) : NaN
  return { langkah: Number.isInteger(step) && step >= 1 && step <= 4 ? step : undefined }
}
