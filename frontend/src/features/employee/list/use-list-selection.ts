import { useEffect, useRef } from 'react'

import type { Me } from '@/features/access/menu'
import {
  ALL_ENTITIES,
  encodeSelection,
  resolveSelection,
  type WorkContextSelection,
} from '@/features/work-context/work-context'
import { useWorkContext } from '@/features/work-context/work-context-state'

import type { EmployeeListSearch } from './employee-list-search'

/**
 * Filter entitas/cabang K01 mengikuti pemilih entitas/cabang di header, dan tetap tertulis di URL
 * agar tautan bisa dibagikan:
 *
 * - URL tanpa `entity_id`/`branch_id` → pilihan header dipakai lalu ditulis ke URL.
 * - URL dengan `entity_id`/`branch_id` (tautan yang dibagikan) → nilai URL dipakai, dicek terhadap
 *   daftar dan scope seperti pilihan tersimpan, lalu pemilih header ikut berpindah ke sana.
 * - Pemilih header berubah → URL ikut berubah.
 *
 * Filter entitas/cabang di toolbar memanggil `setSelection` (sama dengan pemilih header), jadi
 * keduanya tidak pernah berbeda. Peran tanpa pemilih (Atasan) tidak punya filter ini: param URL
 * diabaikan dan tidak dikirim.
 */
export function useListSelection(
  me: Me,
  search: EmployeeListSearch,
  writeUrl: (selection: WorkContextSelection) => void,
) {
  const context = useWorkContext()
  const { enabled, ready, selection, setSelection, options } = context
  const active = enabled && ready
  const fromUrl =
    active && (search.entity_id !== undefined || search.branch_id !== undefined)
      ? resolveSelection(
          { entityId: search.entity_id ?? null, branchId: search.branch_id ?? null },
          options,
          me.scope,
        )
      : null
  const effective = !enabled ? ALL_ENTITIES : (fromUrl ?? selection)

  const urlKey = fromUrl ? encodeSelection(fromUrl) : null
  const pickerKey = encodeSelection(selection)

  // Tautan dengan entitas/cabang: pemilih header ikut pindah.
  useEffect(() => {
    if (fromUrl && urlKey !== pickerKey) setSelection(fromUrl)
    // Hanya saat nilai URL berubah; pemilih yang berubah ditangani efek berikutnya.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlKey])

  // Pemilih header berubah (atau URL belum memuat pilihan header): tulis ke URL.
  const previousPicker = useRef<string | null>(null)
  useEffect(() => {
    if (!active) return
    const first = previousPicker.current === null
    const changed = !first && previousPicker.current !== pickerKey
    previousPicker.current = pickerKey
    const shownKey = urlKey ?? encodeSelection(ALL_ENTITIES)
    if (
      (first && urlKey === null && pickerKey !== shownKey) ||
      (changed && pickerKey !== shownKey)
    ) {
      writeUrl(selection)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active, pickerKey])

  return { ...context, selection: effective, setSelection }
}
