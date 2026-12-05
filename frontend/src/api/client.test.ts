import createClient from 'openapi-fetch'

import {
  ApiError,
  CSRF_HEADER,
  type CookieJar,
  createApiClient,
  csrfMiddleware,
  isProblem,
  readCookie,
  unwrap,
} from './client'

/** Path tiruan dengan operasi tulis; kontrak asli belum punya endpoint POST. */
interface TestPaths {
  '/api/v1/things': {
    parameters: { query?: never; header?: never; path?: never; cookie?: never }
    get: {
      parameters: { query?: never; header?: never; path?: never; cookie?: never }
      requestBody?: never
      responses: {
        200: { headers: Record<string, unknown>; content: { 'application/json': { ok: boolean } } }
      }
    }
    post: {
      parameters: { query?: never; header?: never; path?: never; cookie?: never }
      requestBody: { content: { 'application/json': { name: string } } }
      responses: {
        204: { headers: Record<string, unknown>; content?: never }
        default: {
          headers: Record<string, unknown>
          content: { 'application/problem+json': { type: string; title: string; status: number } }
        }
      }
    }
  }
}

function recordingFetch(response: () => Response) {
  const requests: Request[] = []
  const fetchFn = (request: Request) => {
    requests.push(request)
    return Promise.resolve(response())
  }
  return { requests, fetchFn }
}

function fakeJar(initial: string): CookieJar & { written: string[] } {
  const written: string[] = []
  return { written, read: () => initial, write: (cookie) => written.push(cookie) }
}

function testClient(cookies: string, response: () => Response) {
  const { requests, fetchFn } = recordingFetch(response)
  const jar = fakeJar(cookies)
  const client = createClient<TestPaths>({
    baseUrl: 'http://nusantara.localhost:5173',
    fetch: fetchFn,
  })
  client.use(csrfMiddleware(jar))
  return { client, requests, jar }
}

describe('readCookie', () => {
  it('membaca cookie dari string document.cookie', () => {
    expect(readCookie('a=1; hris_csrf=abc-_9; b=2', 'hris_csrf')).toBe('abc-_9')
    expect(readCookie('a=1', 'hris_csrf')).toBeUndefined()
    expect(readCookie('', 'hris_csrf')).toBeUndefined()
  })

  it('menganggap cookie rusak tidak ada', () => {
    expect(readCookie('hris_csrf=%E0%A4%A', 'hris_csrf')).toBeUndefined()
  })
})

describe('csrfMiddleware', () => {
  it('mengirim X-CSRF-Token dari cookie untuk POST', async () => {
    const { client, requests } = testClient(
      'hris_csrf=token123',
      () => new Response(null, { status: 204 }),
    )
    await client.POST('/api/v1/things', { body: { name: 'Sri' } })
    expect(requests[0]?.headers.get(CSRF_HEADER)).toBe('token123')
  })

  it('tidak mengirim token untuk GET', async () => {
    const { client, requests } = testClient('hris_csrf=token123', () => Response.json({ ok: true }))
    await client.GET('/api/v1/things')
    expect(requests[0]?.headers.has(CSRF_HEADER)).toBe(false)
  })

  it('membuat token dan cookie sendiri bila cookie belum ada (request tulis pertama)', async () => {
    const { client, requests, jar } = testClient('', () => new Response(null, { status: 204 }))
    await client.POST('/api/v1/things', { body: { name: 'Sri' } })
    const token = requests[0]?.headers.get(CSRF_HEADER) ?? ''
    expect(token).toMatch(/^[A-Za-z0-9_-]{43}$/)
    expect(jar.written).toEqual([
      `hris_csrf=${token}; Path=/; Max-Age=604800; Secure; SameSite=Lax`,
    ])
  })
})

describe('createApiClient', () => {
  it('memanggil /healthz di origin yang diberikan', async () => {
    const { requests, fetchFn } = recordingFetch(() => Response.json({ status: 'ok' }))
    const client = createApiClient({ baseUrl: 'http://nusantara.localhost:5173', fetch: fetchFn })
    const { data } = await client.GET('/healthz')
    expect(data).toEqual({ status: 'ok' })
    expect(requests[0]?.url).toBe('http://nusantara.localhost:5173/healthz')
  })

  it('membatalkan request yang melewati batas waktu', async () => {
    const client = createApiClient({
      baseUrl: 'http://nusantara.localhost:5173',
      timeoutMs: 10,
      fetch: async (request) => {
        // Server lambat: menjawab setelah batas waktu lewat.
        await new Promise((resolve) => setTimeout(resolve, 50))
        request.signal.throwIfAborted()
        return Response.json({ status: 'ok' })
      },
    })
    await expect(client.GET('/healthz')).rejects.toMatchObject({ name: 'TimeoutError' })
  })
})

describe('unwrap', () => {
  const problem = {
    type: 'urn:hris:problem:validation',
    title: 'Data tidak valid',
    status: 422,
    detail: 'Periksa kembali isian yang ditandai.',
    errors: [{ field: 'email', code: 'required', message: 'Wajib diisi.' }],
  }

  it('mengembalikan data bila sukses', async () => {
    const { client } = testClient('', () => Response.json({ ok: true }))
    await expect(unwrap(client.GET('/api/v1/things'))).resolves.toEqual({ ok: true })
  })

  it('melempar ApiError berisi problem dan error per field', async () => {
    const { client } = testClient('hris_csrf=t', () =>
      Response.json(problem, {
        status: 422,
        headers: { 'Content-Type': 'application/problem+json' },
      }),
    )
    const error = await unwrap(client.POST('/api/v1/things', { body: { name: '' } })).catch(
      (e: unknown) => e,
    )
    expect(error).toBeInstanceOf(ApiError)
    if (!(error instanceof ApiError)) return
    expect(error.status).toBe(422)
    expect(error.message).toBe('Periksa kembali isian yang ditandai.')
    expect(error.fieldErrors).toEqual(problem.errors)
  })

  it('melempar ApiError tanpa problem untuk respons gagal yang bukan problem+json', async () => {
    const { client } = testClient('', () => new Response('Bad Gateway', { status: 502 }))
    const error = await unwrap(client.GET('/api/v1/things')).catch((e: unknown) => e)
    expect(error).toBeInstanceOf(ApiError)
    if (!(error instanceof ApiError)) return
    expect(error.problem).toBeUndefined()
    expect(error.message).toBe('API menjawab dengan status 502')
  })
})

describe('isProblem', () => {
  it('mengenali bentuk problem+json', () => {
    expect(isProblem({ type: 'urn:hris:problem:internal', title: 'x', status: 500 })).toBe(true)
    expect(isProblem({ title: 'x', status: 500 })).toBe(false)
    expect(isProblem('error')).toBe(false)
    expect(isProblem(null)).toBe(false)
  })
})
