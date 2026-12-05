/**
 * Client API bertipe, dibuat dari `backend/api/openapi.yaml`.
 *
 * Tipe path dan skema ada di `schema.gen.ts` (hasil `pnpm gen:api`, jangan diedit tangan).
 * Semua panggilan ke API memakai `api` dari modul ini, mis. `api.GET('/healthz', { signal })`.
 * Aturan kontrak (problem+json, CSRF, paginasi cursor, uang) ada di `docs/04-api.md`.
 */
import createClient, { type Middleware } from 'openapi-fetch'

import type { components, paths } from './schema.gen'

export type Problem = components['schemas']['Problem']
export type FieldError = components['schemas']['FieldError']
/** Nominal rupiah penuh sebagai integer. Jangan pernah dihitung sebagai float berdesimal. */
export type Money = components['schemas']['Money']
export type CursorPage = components['schemas']['CursorPage']

export const CSRF_COOKIE = 'hris_csrf'
export const CSRF_HEADER = 'X-CSRF-Token'

/** Batas waktu default setiap request; pemanggil tetap bisa membatalkan lewat `signal`. */
export const REQUEST_TIMEOUT_MS = 30_000

const UNSAFE_METHODS: ReadonlySet<string> = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

/** Nilai cookie `name` dari string `document.cookie`, atau `undefined`. */
export function readCookie(cookies: string, name: string): string | undefined {
  for (const part of cookies.split(';')) {
    const [key, ...rest] = part.trim().split('=')
    if (key === name) {
      try {
        return decodeURIComponent(rest.join('='))
      } catch {
        // Cookie rusak dianggap tidak ada; server memasang yang baru.
        return undefined
      }
    }
  }
  return undefined
}

/** Token acak 32 byte dalam base64url tanpa padding (43 karakter), format yang diterima server. */
export function newCsrfToken(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(32))
  return btoa(String.fromCharCode(...bytes))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replace(/=+$/, '')
}

export interface CookieJar {
  read: () => string
  write: (cookie: string) => void
}

const documentCookies: CookieJar = {
  read: () => document.cookie,
  write: (cookie) => {
    document.cookie = cookie
  },
}

/**
 * Menyalin cookie `hris_csrf` ke header `X-CSRF-Token` untuk method yang mengubah data.
 * Server memasang cookie itu di setiap respons `/api`. Bila belum ada (request tulis pertama,
 * mis. login), middleware membuat token acak dan memasangnya sebagai cookie lebih dulu: sebelum
 * login server cukup mencocokkan header dengan cookie (double-submit).
 */
export function csrfMiddleware(cookies: CookieJar = documentCookies): Middleware {
  return {
    onRequest({ request }) {
      if (!UNSAFE_METHODS.has(request.method)) {
        return undefined
      }
      let token = readCookie(cookies.read(), CSRF_COOKIE)
      if (!token) {
        token = newCsrfToken()
        cookies.write(`${CSRF_COOKIE}=${token}; Path=/; Max-Age=604800; Secure; SameSite=Lax`)
      }
      request.headers.set(CSRF_HEADER, token)
      return request
    },
  }
}

export interface ApiClientOptions {
  /** Origin API; default origin halaman (SPA dan API satu origin). */
  baseUrl?: string
  /** Pengganti `fetch`, untuk test. Default memanggil `globalThis.fetch` saat request dibuat. */
  fetch?: (request: Request) => Promise<Response>
  /** Pengganti `document.cookie`, untuk test. */
  cookies?: CookieJar
  /** Batas waktu per request; default `REQUEST_TIMEOUT_MS`. */
  timeoutMs?: number
}

export function createApiClient(options: ApiClientOptions = {}) {
  const baseFetch = options.fetch ?? ((request: Request) => globalThis.fetch(request))
  const timeoutMs = options.timeoutMs ?? REQUEST_TIMEOUT_MS
  const client = createClient<paths>({
    baseUrl: options.baseUrl ?? globalThis.location.origin,
    // Timeout digabung dengan signal pemanggil. fetch dibaca saat request, bukan saat modul
    // dimuat, agar fetch tiruan di test ikut terpakai.
    fetch: (request) =>
      baseFetch(
        new Request(request, {
          signal: AbortSignal.any([request.signal, AbortSignal.timeout(timeoutMs)]),
        }),
      ),
    credentials: 'same-origin',
  })
  client.use(csrfMiddleware(options.cookies))
  return client
}

export type ApiClient = ReturnType<typeof createApiClient>

export const api: ApiClient = createApiClient()

/** Error dari API dalam bentuk problem+json, atau respons gagal yang bukan problem. */
export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem | undefined

  constructor(status: number, problem: Problem | undefined, options: { cause?: unknown } = {}) {
    super(problem?.detail ?? problem?.title ?? `API menjawab dengan status ${status}`, options)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }

  /** Error per field (validasi), siap dipetakan ke `setError` React Hook Form lewat `field`. */
  get fieldErrors(): readonly FieldError[] {
    return this.problem?.errors ?? []
  }
}

export function isProblem(value: unknown): value is Problem {
  return (
    typeof value === 'object' &&
    value !== null &&
    'type' in value &&
    typeof value.type === 'string' &&
    'title' in value &&
    typeof value.title === 'string' &&
    'status' in value &&
    typeof value.status === 'number'
  )
}

type ApiResult<T> =
  | { data: T; error?: never; response: Response }
  | { data?: never; error: unknown; response: Response }

/**
 * Mengembalikan `data` dari hasil openapi-fetch, atau melempar `ApiError` bila respons gagal.
 * Cocok untuk `queryFn` TanStack Query: `queryFn: ({ signal }) => unwrap(api.GET('/x', { signal }))`.
 */
export async function unwrap<T>(result: Promise<ApiResult<T>>): Promise<T> {
  const { data, error, response } = await result
  if (response.ok) {
    return data as T // response.ok berarti openapi-fetch mengisi data, bukan error
  }
  throw new ApiError(response.status, isProblem(error) ? error : undefined, { cause: error })
}
