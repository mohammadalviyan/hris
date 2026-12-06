import { queryOptions } from '@tanstack/react-query'

import { type Branch, type Entity, orgClient } from '@/features/org/org-api'

import type { EntityOption, WorkContextOptions } from './work-context'

/**
 * Susun daftar pemilih dari `GET /entities` dan `GET /branches` (keduanya sudah dibatasi scope
 * oleh server). Entitas di daftar entitas bisa dipilih utuh. Cabang dikelompokkan per entitas;
 * entitas induk cabang yang tidak ada di daftar entitas (scope cabang saja) ditambahkan dengan
 * `selectable: false` dan nama dari `entity_name` cabang.
 */
export function buildWorkContextOptions(
  entities: readonly Pick<Entity, 'id' | 'legal_name'>[],
  branches: readonly Pick<Branch, 'id' | 'name' | 'entity_id' | 'entity_name' | 'time_zone'>[],
): WorkContextOptions {
  const groups = new Map<string, { name: string; selectable: boolean; branches: Branch['id'][] }>()
  for (const entity of entities) {
    groups.set(entity.id, { name: entity.legal_name, selectable: true, branches: [] })
  }
  for (const branch of branches) {
    if (!groups.has(branch.entity_id)) {
      groups.set(branch.entity_id, { name: branch.entity_name, selectable: false, branches: [] })
    }
  }
  const byId = new Map(branches.map((branch) => [branch.id, branch]))
  for (const branch of branches) groups.get(branch.entity_id)?.branches.push(branch.id)

  const result: EntityOption[] = []
  for (const [id, group] of groups) {
    result.push({
      id,
      name: group.name,
      selectable: group.selectable,
      branches: group.branches.flatMap((branchId) => {
        const branch = byId.get(branchId)
        return branch
          ? [{ id: branch.id, name: branch.name, entityId: id, timeZone: branch.time_zone }]
          : []
      }),
    })
  }
  return { entities: result }
}

/** Sumber daftar entitas/cabang untuk pemilih di header (hanya untuk peran admin). */
export const workContextOptionsQuery = queryOptions({
  queryKey: ['work-context', 'options'] as const,
  queryFn: async ({ signal }): Promise<WorkContextOptions> => {
    const [entities, branches] = await Promise.all([
      orgClient.entities.list(signal),
      orgClient.branches.list(signal),
    ])
    return buildWorkContextOptions(entities, branches)
  },
  staleTime: 5 * 60_000,
  // Gagal memuat daftar tidak boleh menjatuhkan halaman: pemilih menampilkan pesan sendiri.
  throwOnError: false,
})

export type WorkContextOptionsQuery = typeof workContextOptionsQuery
