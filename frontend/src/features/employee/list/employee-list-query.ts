import { keepPreviousData, queryOptions } from '@tanstack/react-query'

import { api, ApiError, unwrap } from '@/api/client'
import type { components, operations } from '@/api/schema.gen'

export type EmployeeListItem = components['schemas']['EmployeeListItem']
export type EmployeeList = components['schemas']['EmployeeList']
export type EmployeeListParams = NonNullable<operations['listEmployees']['parameters']['query']>

/** 25 baris per halaman (`docs/09-ui-spec.md#k01-daftar-karyawan`). */
export const PAGE_SIZE = 25

/**
 * Kunci query karyawan. Detail (HRIS-010) memakai `['employees', 'detail', id]`, jadi
 * `invalidateQueries({ queryKey: employeeKeys.all })` memuat ulang daftar dan detail.
 */
export const employeeKeys = {
  all: ['employees'] as const,
  lists: ['employees', 'list'] as const,
  list: (params: EmployeeListParams) => ['employees', 'list', params] as const,
}

/**
 * Satu halaman `GET /employees`. Data halaman sebelumnya tetap tampil (redup) selama halaman atau
 * filter baru dimuat, agar tabel tidak berkedip ke kerangka.
 */
export const employeeListQuery = (params: EmployeeListParams) =>
  queryOptions({
    queryKey: employeeKeys.list(params),
    queryFn: ({ signal }) =>
      unwrap(api.GET('/api/v1/employees', { params: { query: params }, signal })),
    placeholderData: keepPreviousData,
  })

/**
 * Cursor dipakai dengan filter atau sort lain (atau sudah tidak berlaku): server menjawab 422
 * di field `cursor`. Halaman kembali ke awal.
 */
export function isCursorError(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.status === 422 &&
    error.fieldErrors.some((fieldError) => fieldError.field === 'cursor')
  )
}
