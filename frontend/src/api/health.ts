/**
 * Pemeriksaan kesehatan API (`GET /healthz`, operasi `getHealthz` di kontrak OpenAPI).
 * Endpoint ini di luar `/api/v1` dan tidak butuh tenant maupun sesi.
 */
import { api, type ApiClient } from './client'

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

export async function getHealth(signal: AbortSignal, client: ApiClient = api): Promise<Health> {
  let response: Response
  try {
    const result = await client.GET('/healthz', {
      signal: AbortSignal.any([signal, AbortSignal.timeout(HEALTH_TIMEOUT_MS)]),
    })
    response = result.response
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
