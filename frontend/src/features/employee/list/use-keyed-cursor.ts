import { useCallback, useState } from 'react'

import type { CursorPaginationProps } from '@/components/data-table/use-cursor-pagination'

const FIRST_PAGE: readonly (string | null)[] = [null]

/**
 * Paginasi cursor yang terikat ke `key` (filter + sort + entitas/cabang). Begitu `key` berubah,
 * halaman langsung kembali ke 1 pada render yang sama, jadi cursor lama tidak pernah dikirim
 * bersama filter baru (server menjawab 422 untuk itu). `useCursorPagination` bersama memakai
 * `reset()` dari efek, yang baru berlaku satu render kemudian.
 */
export function useKeyedCursor(key: string) {
  const [state, setState] = useState<{
    readonly key: string
    readonly cursors: readonly (string | null)[]
  }>({ key, cursors: FIRST_PAGE })
  const cursors = state.key === key ? state.cursors : FIRST_PAGE
  const page = cursors.length
  const cursor = cursors[cursors.length - 1] ?? null

  const reset = useCallback(() => {
    setState({ key, cursors: FIRST_PAGE })
  }, [key])

  const props = (nextCursor: string | null): CursorPaginationProps => ({
    page,
    hasPrevious: page > 1,
    hasNext: nextCursor !== null,
    onPrevious: () => {
      setState({ key, cursors: cursors.length > 1 ? cursors.slice(0, -1) : cursors })
    },
    onNext: () => {
      if (nextCursor !== null) setState({ key, cursors: [...cursors, nextCursor] })
    },
  })

  return { cursor, page, reset, props }
}
