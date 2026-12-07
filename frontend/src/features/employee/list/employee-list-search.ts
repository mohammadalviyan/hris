/**
 * Search param K01 (`/karyawan?q=…&department_id=…&sort=-join_date`): filter, pencarian, dan
 * urutan disimpan di URL agar tautan bisa dibagikan. Nama param sama dengan query
 * `GET /employees` (`docs/04-api.md#karyawan`), jadi D01 bisa menautkan
 * `/karyawan?salary_status=missing` langsung. Halaman (cursor) tidak ikut URL: cursor hanya
 * berlaku untuk filter dan sort yang sama.
 *
 * Modul ini diimpor `app/router.tsx` (chunk utama), jadi tanpa Zod.
 */
import type { components } from '@/api/schema.gen'

export type ContractType = components['schemas']['ContractType']
export type EmployeeStatus = components['schemas']['EmployeeStatus']
export type SalaryStatus = components['schemas']['SalaryStatus']
export type EmployeeSort = components['schemas']['EmployeeSort']

/** Kolom yang bisa diurutkan, sama dengan `EmployeeSort` tanpa awalan `-`. */
export const SORT_FIELDS = [
  'full_name',
  'employee_number',
  'department',
  'branch',
  'contract_type',
  'join_date',
  'status',
] as const satisfies readonly EmployeeSort[]

export type SortField = (typeof SORT_FIELDS)[number]

/** Urutan bawaan server; tidak ditulis ke URL. */
export const DEFAULT_SORT: EmployeeSort = 'full_name'

export const CONTRACT_TYPES = ['pkwtt', 'pkwt', 'probation'] as const satisfies ContractType[]
export const EMPLOYEE_STATUSES = ['active', 'inactive'] as const satisfies EmployeeStatus[]
export const SALARY_STATUSES = ['missing', 'set'] as const satisfies SalaryStatus[]

/** Batas panjang pencarian di URL; teks lebih panjang dipotong. */
export const MAX_QUERY_LENGTH = 100

export interface EmployeeListSearch {
  readonly q?: string | undefined
  readonly entity_id?: string | undefined
  readonly branch_id?: string | undefined
  readonly department_id?: string | undefined
  readonly contract_type?: ContractType | undefined
  readonly status?: EmployeeStatus | undefined
  readonly salary_status?: SalaryStatus | undefined
  readonly sort?: EmployeeSort | undefined
}

/** Kunci filter (selain pencarian dan sort) yang bisa dihapus lewat chip. */
export type FilterKey = Exclude<keyof EmployeeListSearch, 'sort'>

function text(value: unknown): string | undefined {
  if (typeof value !== 'string' && typeof value !== 'number') return undefined
  const trimmed = String(value).trim().slice(0, MAX_QUERY_LENGTH)
  return trimmed === '' ? undefined : trimmed
}

function oneOf<T extends string>(list: readonly T[], value: unknown): T | undefined {
  return list.find((candidate) => candidate === value)
}

function isSort(value: unknown): value is EmployeeSort {
  if (typeof value !== 'string') return false
  const field = value.startsWith('-') ? value.slice(1) : value
  return SORT_FIELDS.some((candidate) => candidate === field)
}

/**
 * Param tidak valid diabaikan. Semua kunci dikembalikan (juga yang `undefined`) karena router
 * menggabungkan hasil ini di atas search mentah: kunci yang hilang akan tetap memakai nilai
 * mentahnya. Sort bawaan juga dibuang agar `/karyawan` dan `/karyawan?sort=full_name` sama.
 */
export function validateEmployeeListSearch(search: Record<string, unknown>): EmployeeListSearch {
  return {
    q: text(search.q),
    entity_id: text(search.entity_id),
    branch_id: text(search.branch_id),
    department_id: text(search.department_id),
    contract_type: oneOf(CONTRACT_TYPES, search.contract_type),
    status: oneOf(EMPLOYEE_STATUSES, search.status),
    salary_status: oneOf(SALARY_STATUSES, search.salary_status),
    sort: isSort(search.sort) && search.sort !== DEFAULT_SORT ? search.sort : undefined,
  }
}

/** `-join_date` → `{ id: 'join_date', desc: true }` untuk `DataTable`. */
export function sortToSorting(sort: EmployeeSort | undefined): { id: SortField; desc: boolean }[] {
  const value = sort ?? DEFAULT_SORT
  const desc = value.startsWith('-')
  const id = (desc ? value.slice(1) : value) as SortField
  return [{ id, desc }]
}

/** Kebalikan `sortToSorting`; tanpa sort (klik ketiga) kembali ke urutan bawaan. */
export function sortingToSort(
  sorting: readonly { readonly id: string; readonly desc: boolean }[],
): EmployeeSort | undefined {
  const first = sorting[0]
  if (!first) return undefined
  const field = SORT_FIELDS.find((candidate) => candidate === first.id)
  if (!field) return undefined
  const sort: EmployeeSort = first.desc ? `-${field}` : field
  return sort === DEFAULT_SORT ? undefined : sort
}
