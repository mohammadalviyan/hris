import { type QueryClient, queryOptions } from '@tanstack/react-query'

import { workContextOptionsQuery } from '@/features/work-context/work-context-source'

import { orgClient, type OrgChartFilter } from './org-api'

export const orgKeys = {
  all: ['org'] as const,
  entities: ['org', 'entities'] as const,
  branches: ['org', 'branches'] as const,
  departments: ['org', 'departments'] as const,
  positions: ['org', 'positions'] as const,
  grades: ['org', 'grades'] as const,
  chart: ['org', 'chart'] as const,
  minWageRegions: ['org', 'min-wage-regions'] as const,
  tenant: ['org', 'tenant'] as const,
}

export const entitiesQuery = queryOptions({
  queryKey: orgKeys.entities,
  queryFn: ({ signal }) => orgClient.entities.list(signal),
})

export const branchesQuery = queryOptions({
  queryKey: orgKeys.branches,
  queryFn: ({ signal }) => orgClient.branches.list(signal),
})

export const departmentsQuery = queryOptions({
  queryKey: orgKeys.departments,
  queryFn: ({ signal }) => orgClient.departments.list(signal),
})

export const positionsQuery = queryOptions({
  queryKey: orgKeys.positions,
  queryFn: ({ signal }) => orgClient.positions.list(signal),
})

export const gradesQuery = queryOptions({
  queryKey: orgKeys.grades,
  queryFn: ({ signal }) => orgClient.grades.list(signal),
})

/** Bagan dipersempit pilihan entitas/cabang di header; server tetap membatasi jangkauan. */
export const orgChartQuery = (filter: OrgChartFilter) =>
  queryOptions({
    queryKey: [...orgKeys.chart, filter] as const,
    queryFn: ({ signal }) => orgClient.orgChart.list(filter, signal),
  })

/** Tabel platform hanya-baca; jarang berubah. */
export const minWageRegionsQuery = queryOptions({
  queryKey: orgKeys.minWageRegions,
  queryFn: ({ signal }) => orgClient.minWageRegions.list(signal),
  staleTime: 60 * 60_000,
})

export const tenantProfileQuery = queryOptions({
  queryKey: orgKeys.tenant,
  queryFn: ({ signal }) => orgClient.tenant.get(signal),
})

/**
 * Setelah tambah/ubah/hapus: semua daftar Organisasi dimuat ulang (nama departemen dipakai di
 * daftar jabatan, nama entitas di daftar cabang), begitu juga daftar pemilih entitas/cabang di
 * header.
 */
export async function invalidateOrg(queryClient: QueryClient): Promise<void> {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: orgKeys.all }),
    queryClient.invalidateQueries({ queryKey: workContextOptionsQuery.queryKey }),
  ])
}
