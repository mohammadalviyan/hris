import { infiniteQueryOptions, type QueryClient, queryOptions } from '@tanstack/react-query'

import { employeeClient } from './employee-api'
import { historyClient } from './history-api'

/**
 * Kunci query K02. Semua di bawah `['employees', 'detail', id]` agar satu `invalidateQueries`
 * memuat ulang seluruh detail karyawan itu. Daftar K01 memakai `['employees', 'list', params]`.
 */
export const employeeDetailKeys = {
  detail: (id: string) => ['employees', 'detail', id] as const,
  part: (id: string, part: DetailPart) => ['employees', 'detail', id, part] as const,
}

export type DetailPart =
  | 'jobs'
  | 'contracts'
  | 'family'
  | 'tax-profile'
  | 'bpjs'
  | 'bank-accounts'
  | 'documents'
  | 'salary'
  | 'history'

export const employeeDetailQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.detail(id),
    queryFn: ({ signal }) => employeeClient.detail(id, signal),
  })

export const jobsQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'jobs'),
    queryFn: ({ signal }) => employeeClient.jobs(id, signal),
  })

export const contractsQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'contracts'),
    queryFn: ({ signal }) => employeeClient.contracts(id, signal),
  })

export const familyQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'family'),
    queryFn: ({ signal }) => employeeClient.family(id, signal),
  })

export const taxProfileQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'tax-profile'),
    queryFn: ({ signal }) => employeeClient.taxProfile(id, signal),
  })

export const bpjsQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'bpjs'),
    queryFn: ({ signal }) => employeeClient.bpjs(id, signal),
  })

export const bankAccountsQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'bank-accounts'),
    queryFn: ({ signal }) => employeeClient.bankAccounts(id, signal),
  })

export const documentsQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'documents'),
    queryFn: ({ signal }) => employeeClient.documents(id, signal),
  })

export const salaryQuery = (id: string) =>
  queryOptions({
    queryKey: employeeDetailKeys.part(id, 'salary'),
    queryFn: ({ signal }) => employeeClient.salary(id, signal),
  })

export const historyQuery = (id: string) =>
  infiniteQueryOptions({
    queryKey: employeeDetailKeys.part(id, 'history'),
    queryFn: ({ pageParam, signal }) => historyClient.list(id, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.next_cursor,
    // 403 ditampilkan di dalam tab, bukan mengganti seluruh halaman.
    throwOnError: false,
  })

/**
 * Setelah data karyawan berubah: detail (header, peringatan) dan semua tabnya dimuat ulang,
 * begitu juga daftar K01 (status gaji dan status karyawan tampil di sana).
 */
export async function invalidateEmployee(queryClient: QueryClient, id: string): Promise<void> {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: employeeDetailKeys.detail(id) }),
    queryClient.invalidateQueries({ queryKey: ['employees', 'list'] }),
  ])
}
