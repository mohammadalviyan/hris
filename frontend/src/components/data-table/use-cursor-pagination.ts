import { useCallback, useState } from 'react'

/**
 * Paginasi cursor (`?limit=25&cursor=...` → `{ items, next_cursor }`): simpan cursor tiap
 * halaman yang sudah dibuka agar tombol "sebelumnya" bisa kembali. Panggil `reset()` saat filter,
 * pencarian, sort, atau pemilih entitas/cabang berubah.
 *
 * ```ts
 * const paging = useCursorPagination()
 * const query = useQuery({ queryKey: ['employees', filters, paging.cursor], ... })
 * <DataTable pagination={paging.props(query.data?.next_cursor ?? null)} ... />
 * ```
 */
export function useCursorPagination() {
  const [cursors, setCursors] = useState<readonly (string | null)[]>([null])
  const page = cursors.length
  const cursor = cursors[cursors.length - 1] ?? null

  const reset = useCallback(() => {
    setCursors([null])
  }, [])

  const props = (nextCursor: string | null): CursorPaginationProps => ({
    page,
    hasPrevious: page > 1,
    hasNext: nextCursor !== null,
    onPrevious: () => {
      setCursors((current) => (current.length > 1 ? current.slice(0, -1) : current))
    },
    onNext: () => {
      if (nextCursor !== null) setCursors((current) => [...current, nextCursor])
    },
  })

  return { cursor, page, reset, props }
}

export interface CursorPaginationProps {
  /** Nomor halaman yang sedang dibuka, mulai 1. */
  readonly page: number
  readonly hasPrevious: boolean
  readonly hasNext: boolean
  readonly onPrevious: () => void
  readonly onNext: () => void
}
