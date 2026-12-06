import { ApiError } from '@/api/client'

export type ErrorKind = 'offline' | 'not-found' | 'conflict' | 'server'

export interface ErrorDescription {
  readonly kind: ErrorKind
  /** Kalimat untuk pengguna: apa yang terjadi dan apa yang bisa dilakukan. */
  readonly message: string
}

/** Gangguan jaringan atau timeout (fetch gagal sebelum ada respons). */
export function isNetworkError(error: unknown): boolean {
  return (
    error instanceof TypeError ||
    (error instanceof DOMException &&
      (error.name === 'TimeoutError' || error.name === 'AbortError'))
  )
}

/**
 * Pesan umum untuk error saat memuat atau menyimpan data. 403 tidak sampai ke sini: ditangani
 * error boundary route sebagai "Tidak punya akses" (`app/query-client.ts`).
 */
export function describeError(error: unknown): ErrorDescription {
  if (isNetworkError(error)) {
    return {
      kind: 'offline',
      message: 'Tidak dapat terhubung ke server. Periksa koneksi internet Anda, lalu coba lagi.',
    }
  }
  if (error instanceof ApiError && error.status === 404) {
    return { kind: 'not-found', message: 'Data tidak ditemukan atau sudah dihapus.' }
  }
  if (error instanceof ApiError && error.status === 409) {
    return {
      kind: 'conflict',
      message: error.problem?.detail ?? 'Data sudah berubah. Muat ulang lalu coba lagi.',
    }
  }
  return { kind: 'server', message: 'Terjadi gangguan di server. Coba lagi beberapa saat lagi.' }
}
