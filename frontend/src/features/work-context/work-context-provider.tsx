import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect, useMemo, useState } from 'react'

import type { Me } from '@/features/access/menu'

import {
  ALL_ENTITIES,
  canUseWorkContext,
  EMPTY_OPTIONS,
  readStoredSelection,
  resolveSelection,
  selectionTimeZone,
  type WorkContextSelection,
  writeStoredSelection,
} from './work-context'
import { workContextOptionsQuery, type WorkContextOptionsQuery } from './work-context-source'
import { WorkContext, type WorkContextValue } from './work-context-state'

/** Dipasang oleh AppShell untuk pengguna yang sedang masuk. */
export function WorkContextProvider({
  me,
  children,
  optionsQuery = workContextOptionsQuery,
}: {
  readonly me: Me
  readonly children: ReactNode
  /** Diganti di test dan galeri komponen. */
  readonly optionsQuery?: WorkContextOptionsQuery
}) {
  const userId = me.user.id
  const enabled = canUseWorkContext(me)
  const options = useQuery({ ...optionsQuery, enabled })
  const [stored, setStored] = useState<{ userId: string; selection: WorkContextSelection }>(() => ({
    userId,
    selection: readStoredSelection(localStorage, userId),
  }))
  // Pengguna berganti tanpa memuat ulang halaman: baca pilihan milik pengguna baru.
  const storedSelection =
    stored.userId === userId ? stored.selection : readStoredSelection(localStorage, userId)

  const list = options.data ?? EMPTY_OPTIONS
  const selection =
    enabled && options.isSuccess ? resolveSelection(storedSelection, list, me.scope) : ALL_ENTITIES

  // Pilihan tersimpan yang sudah tidak berlaku dibuang, agar tidak kembali bila scope pulih.
  const stale =
    enabled &&
    options.isSuccess &&
    (selection.entityId !== storedSelection.entityId ||
      selection.branchId !== storedSelection.branchId)
  useEffect(() => {
    if (stale) writeStoredSelection(localStorage, userId, selection)
  }, [stale, userId, selection])

  const { refetch } = options
  const value = useMemo<WorkContextValue>(
    () => ({
      enabled,
      selection,
      setSelection: (next) => {
        setStored({ userId, selection: next })
        writeStoredSelection(localStorage, userId, next)
      },
      options: list,
      status: enabled ? options.status : 'success',
      retry: () => void refetch(),
      ready: !enabled || !options.isPending,
      timeZone: selectionTimeZone(selection, list),
    }),
    // selection dibandingkan per id agar objek baru dengan isi sama tidak memicu render ulang.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [
      enabled,
      selection.entityId,
      selection.branchId,
      list,
      options.status,
      options.isPending,
      userId,
      refetch,
    ],
  )

  return <WorkContext value={value}>{children}</WorkContext>
}
