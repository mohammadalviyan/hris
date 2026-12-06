import { queryOptions } from '@tanstack/react-query'

import { EMPTY_OPTIONS, type WorkContextOptions } from './work-context'

/**
 * Sumber daftar entitas/cabang untuk pemilih di header.
 *
 * `GET /entities` dan `GET /branches` belum ada di kontrak (HRIS-007). Sampai endpoint itu ada,
 * daftar kosong sehingga pemilih hanya menampilkan "Semua entitas". HRIS-007 mengganti
 * `queryFn` dengan dua panggilan itu (sudah dibatasi scope oleh server) lalu menyusunnya menjadi
 * `WorkContextOptions`: cabang dikelompokkan per entitas; entitas induk cabang yang tidak ada di
 * daftar entitas (scope cabang saja) ditambahkan dengan `selectable: false`.
 */
export const workContextOptionsQuery = queryOptions({
  queryKey: ['work-context', 'options'] as const,
  queryFn: (): Promise<WorkContextOptions> => Promise.resolve(EMPTY_OPTIONS),
  staleTime: 5 * 60_000,
  // Gagal memuat daftar tidak boleh menjatuhkan halaman: pemilih menampilkan pesan sendiri.
  throwOnError: false,
})

export type WorkContextOptionsQuery = typeof workContextOptionsQuery
