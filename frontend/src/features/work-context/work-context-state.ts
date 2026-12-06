import { createContext, useContext } from 'react'

import {
  ALL_ENTITIES,
  EMPTY_OPTIONS,
  type WorkContextOptions,
  type WorkContextSelection,
} from './work-context'

export interface WorkContextValue {
  /** Pemilih tampil untuk pengguna ini (peran admin). */
  readonly enabled: boolean
  /** Pilihan yang sudah dicek terhadap daftar dan scope. */
  readonly selection: WorkContextSelection
  readonly setSelection: (selection: WorkContextSelection) => void
  readonly options: WorkContextOptions
  readonly status: 'pending' | 'error' | 'success'
  readonly retry: () => void
  /** Daftar sudah dimuat (atau pemilih tidak dipakai): `selection` final, aman dipakai query. */
  readonly ready: boolean
  /** Zona waktu cabang terpilih, bawaan `Asia/Jakarta`. */
  readonly timeZone: string
}

const FALLBACK: WorkContextValue = {
  enabled: false,
  selection: ALL_ENTITIES,
  setSelection: () => undefined,
  options: EMPTY_OPTIONS,
  status: 'success',
  retry: () => undefined,
  ready: true,
  timeZone: 'Asia/Jakarta',
}

export const WorkContext = createContext<WorkContextValue>(FALLBACK)

/**
 * Entitas/cabang yang dipilih di header. Halaman area kerja menambahkan
 * `selectionQuery(selection)` ke query API dan memasukkan `selection` ke `queryKey`; tunggu
 * `ready` sebelum memuat agar tidak memuat dua kali.
 */
export function useWorkContext(): WorkContextValue {
  return useContext(WorkContext)
}
