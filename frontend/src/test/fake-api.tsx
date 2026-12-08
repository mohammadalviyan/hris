/**
 * API tiruan untuk test komponen: `fetch` global diganti handler per `METHOD /path`.
 * Request yang tidak punya handler gagal dengan jelas agar test tidak diam-diam lolos.
 */
import { createMemoryHistory } from '@tanstack/react-router'
import { render } from '@testing-library/react'

import type { components } from '@/api/schema.gen'
import { App } from '@/app/app'
import { createQueryClient } from '@/app/query-client'
import { createAppRouter } from '@/app/router'

export type Handler = (request: Request) => Response | Promise<Response>

export interface RecordedRequest {
  method: string
  path: string
  headers: Headers
  body: unknown
}

export function problem(status: number, type: string, extra: Record<string, unknown> = {}) {
  return Response.json(
    { type: `urn:hris:problem:${type}`, title: type, status, ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  )
}

export const unauthorized = () => problem(401, 'unauthorized')

export const me: components['schemas']['Me'] = {
  user: {
    id: '0193a5d2-7c1e-7b1a-9a4e-2f1c3d4e5f60',
    email: 'siti.nurhaliza@nusantara.co.id',
    name: 'Siti Nurhaliza',
    employee_id: null,
    totp_enabled: true,
  },
  roles: ['hr_admin'],
  is_manager: false,
  scope: { all: false, entity_ids: [], branch_ids: [], department_ids: [] },
  menu: [{ code: 'home', group: 'me' }],
}

export const tenant: components['schemas']['AuthTenant'] = {
  slug: 'nusantara',
  name: 'PT Nusantara Teknologi',
}

/** Handler bawaan yang dipakai hampir semua layar auth; bisa ditimpa per test. */
const defaults: Record<string, Handler> = {
  'GET /api/v1/auth/tenant': () => Response.json(tenant),
}

/** Body JSON di-parse; body lain (mis. multipart unggah CSV) disimpan sebagai teks. */
function parseBody(contentType: string | null, text: string): unknown {
  if (text === '') return undefined
  return contentType?.includes('json') !== false ? (JSON.parse(text) as unknown) : text
}

export function fakeApi(initial: Record<string, Handler | Handler[]> = {}) {
  const handlers = new Map<string, Handler[]>()
  const requests: RecordedRequest[] = []

  const on = (key: string, ...responses: Handler[]) => {
    handlers.set(key, responses)
  }
  for (const [key, value] of Object.entries({ ...defaults, ...initial })) {
    on(key, ...(Array.isArray(value) ? value : [value]))
  }

  const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = new Request(input, init)
    const url = new URL(request.url)
    const key = `${request.method} ${url.pathname}`
    const text = await request.clone().text()
    requests.push({
      method: request.method,
      path: url.pathname,
      headers: request.headers,
      body: parseBody(request.headers.get('Content-Type'), text),
    })
    const queue = handlers.get(key)
    const handler = queue && queue.length > 1 ? queue.shift() : queue?.[0]
    if (!handler) {
      throw new Error(`Tidak ada handler untuk ${key}`)
    }
    return handler(request)
  })
  vi.stubGlobal('fetch', fetchFn)

  return {
    on,
    requests,
    /** Body request terakhir ke `METHOD /path`. */
    lastBody(key: string): unknown {
      const [method, path] = key.split(' ')
      return requests.findLast((request) => request.method === method && request.path === path)
        ?.body
    },
    calls(key: string): number {
      const [method, path] = key.split(' ')
      return requests.filter((request) => request.method === method && request.path === path).length
    },
  }
}

export function renderApp(initialPath: string) {
  const queryClient = createQueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity } },
  })
  const history = createMemoryHistory({ initialEntries: [initialPath] })
  const router = createAppRouter(queryClient, history)
  const view = render(<App queryClient={queryClient} router={router} />)
  return { ...view, router, queryClient, history }
}

export const json =
  (body: unknown, status = 200) =>
  () =>
    Response.json(body, { status })
