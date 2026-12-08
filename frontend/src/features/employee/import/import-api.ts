/**
 * API impor karyawan CSV (K04, `/employees/imports`). Server membaca file, menebak pemetaan
 * kolom, memvalidasi baris, dan menyimpan baris terenkripsi 24 jam; klien hanya menampilkan.
 * Impor bersifat pribadi bagi pengunggahnya.
 */
import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

type Schemas = components['schemas']

export type ImportField = Schemas['EmployeeImportField']
export type ImportTemplate = Schemas['EmployeeImportTemplate']
export type ImportTemplateColumn = Schemas['EmployeeImportTemplateColumn']
export type EmployeeImport = Schemas['EmployeeImport']
export type ImportRow = Schemas['EmployeeImportRow']
export type ImportColumn = Schemas['EmployeeImportColumn']
export type ImportStatus = Schemas['EmployeeImportStatus']

export const importKeys = {
  all: ['employees', 'imports'] as const,
  template: ['employees', 'imports', 'template'] as const,
  detail: (id: string) => ['employees', 'imports', 'detail', id] as const,
}

/** Interval memanggil ulang hasil impor selama commit berjalan di latar belakang. */
export const COMMIT_POLL_MS = 2000

export const importTemplateQuery = queryOptions({
  queryKey: importKeys.template,
  queryFn: ({ signal }) => unwrap(api.GET('/api/v1/employees/imports/template', { signal })),
  staleTime: Infinity,
})

export function importQuery(id: string) {
  return queryOptions({
    queryKey: importKeys.detail(id),
    queryFn: ({ signal }) =>
      unwrap(api.GET('/api/v1/employees/imports/{id}', { params: { path: { id } }, signal })),
    refetchInterval: (query) =>
      query.state.data?.status === 'committing' ? COMMIT_POLL_MS : false,
    // Hasil impor hanya berubah lewat aksi di layar ini; tidak perlu dimuat ulang saat fokus.
    refetchOnWindowFocus: false,
  })
}

/** Unggah file sebagai multipart (part `file`). */
export function uploadImport(file: File): Promise<EmployeeImport> {
  const form = new FormData()
  form.append('file', file, file.name)
  return unwrap(
    api.POST('/api/v1/employees/imports', {
      // Tipe body dari kontrak adalah string biner; isinya FormData yang dikirim apa adanya.
      body: { file: '' },
      bodySerializer: () => form,
    }),
  )
}

/** Pemetaan lengkap: satu entri per kolom file, `field` `null` = diabaikan. */
export function saveMapping(
  id: string,
  columns: readonly { index: number; field: ImportField | null }[],
): Promise<EmployeeImport> {
  return unwrap(
    api.PUT('/api/v1/employees/imports/{id}/mapping', {
      params: { path: { id } },
      body: { columns: [...columns] },
    }),
  )
}

export function commitImport(id: string): Promise<EmployeeImport> {
  return unwrap(api.POST('/api/v1/employees/imports/{id}/commit', { params: { path: { id } } }))
}

export async function deleteImport(id: string): Promise<void> {
  const { response, error } = await api.DELETE('/api/v1/employees/imports/{id}', {
    params: { path: { id } },
  })
  if (!response.ok && response.status !== 404) {
    await unwrap(Promise.resolve({ error, response }))
  }
}
