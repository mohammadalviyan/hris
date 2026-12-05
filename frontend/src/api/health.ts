/**
 * Pemeriksaan kesehatan API (`GET /healthz`).
 *
 * Endpoint ini di luar `/api/v1` dan belum masuk kontrak OpenAPI, jadi fungsinya ditulis
 * tangan. Setelah HRIS-002, panggilan ke `/api/v1` memakai client hasil `pnpm gen:api`.
 * Isi body tidak dibaca: API dianggap sehat bila menjawab 2xx.
 */

export const HEALTH_TIMEOUT_MS = 5_000

export class HealthCheckError extends Error {
  readonly status: number | undefined

  constructor(message: string, options: { status?: number; cause?: unknown } = {}) {
    super(message, { cause: options.cause })
    this.name = 'HealthCheckError'
    this.status = options.status
  }
}

/** Hasil pemeriksaan; TanStack Query menolak queryFn yang mengembalikan undefined. */
export type Health = 'ok'

export async function getHealth(
  signal: AbortSignal,
  fetchFn: typeof fetch = fetch,
): Promise<Health> {
  let response: Response
  try {
    response = await fetchFn('/healthz', {
      headers: { Accept: 'application/json' },
      signal: AbortSignal.any([signal, AbortSignal.timeout(HEALTH_TIMEOUT_MS)]),
    })
  } catch (error) {
    throw new HealthCheckError('API tidak dapat dihubungi', { cause: error })
  }

  if (!response.ok) {
    throw new HealthCheckError(`API menjawab dengan status ${response.status}`, {
      status: response.status,
    })
  }

  return 'ok'
}
