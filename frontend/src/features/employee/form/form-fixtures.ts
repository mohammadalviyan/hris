/** API tiruan dan pengisi form untuk test K03. */
import { fireEvent, screen } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'

import type { Me } from '@/features/access/menu'
import type { components } from '@/api/schema.gen'
import { fakeApi, type Handler, json, problem } from '@/test/fake-api'
import {
  branches,
  departments,
  ENTITY_A,
  ENTITY_B,
  entities,
  grades,
  items,
  positions,
  regions,
} from '@/test/org-fixtures'

import { ACCESS, detail, EMPLOYEE_ID } from '../detail/detail-fixtures'

export const BASE = `/api/v1/employees/${EMPLOYEE_ID}`

export const DRAFT_ID = '0193b5d2-7c1e-7b1a-9a4e-00000000d1af'
const DRAFTS = '/api/v1/employee-drafts'

type ServerDraft = components['schemas']['EmployeeDraft']

/**
 * `/employee-drafts` tiruan dengan satu slot draf (id tetap): POST/PUT menyimpan body, GET
 * membacanya, DELETE mengosongkan. Cukup untuk alur simpan, lanjutkan, dan hapus satu draf.
 */
export function draftServer(): Record<string, Handler> {
  let draft: ServerDraft | null = null
  const summary = () => {
    if (draft === null) throw new Error('draf kosong')
    const rest: Partial<ServerDraft> = { ...draft }
    delete rest.payload
    return rest
  }
  const write = (status: number) => async (request: Request) => {
    const body = (await request.json()) as Pick<ServerDraft, 'step' | 'title' | 'payload'>
    draft = {
      id: DRAFT_ID,
      employee_id: null,
      created_at: draft?.created_at ?? '2026-12-07T09:00:00+07:00',
      updated_at: '2026-12-07T10:00:00+07:00',
      expires_at: '2027-01-06T10:00:00+07:00',
      ...body,
    }
    return Response.json(summary(), { status })
  }
  const missing = () => problem(404, 'not-found', { detail: 'Draf tidak ditemukan.' })
  return {
    [`GET ${DRAFTS}`]: () => Response.json({ items: draft ? [summary()] : [] }),
    [`POST ${DRAFTS}`]: write(201),
    [`GET ${DRAFTS}/${DRAFT_ID}`]: () => (draft ? Response.json(draft) : missing()),
    [`PUT ${DRAFTS}/${DRAFT_ID}`]: (request) => (draft ? write(200)(request) : missing()),
    [`DELETE ${DRAFTS}/${DRAFT_ID}`]: () => {
      draft = null
      return new Response(null, { status: 204 })
    },
  }
}

export const entityB = {
  ...entities[0],
  id: ENTITY_B,
  legal_name: 'PT Nusantara Digital',
} as (typeof entities)[number]

const created = (me: Me) =>
  detail(me.roles.includes('super_admin') ? ACCESS.superAdmin : ACCESS.hrAdmin, {
    salary_status: me.roles.includes('super_admin') ? 'set' : null,
  })

/** Handler K03 + K02 (halaman tujuan setelah simpan) untuk peran `me`. */
export function formApi(me: Me, overrides: Record<string, Handler | Handler[]> = {}) {
  return fakeApi({
    'GET /api/v1/auth/me': json(me),
    'GET /api/v1/entities': items([...entities, entityB]),
    'GET /api/v1/branches': items(branches),
    'GET /api/v1/departments': items(departments),
    'GET /api/v1/positions': items(positions),
    'GET /api/v1/grades': items(grades),
    'GET /api/v1/min-wage-regions': items(regions),
    'GET /api/v1/employees': json({ items: [], next_cursor: null, total: 0 }),
    'POST /api/v1/employees': json(created(me), 201),
    [`GET ${BASE}`]: json(created(me)),
    [`PUT ${BASE}/tax-profile`]: json({ current: null, history: [] }),
    [`PUT ${BASE}/bpjs`]: json({
      bpjs_tk_number: '12345678',
      bpjs_kes_number: null,
      jp_enrolled: true,
      extra_family_count: 0,
      updated_at: '2026-12-07T10:00:00+07:00',
    }),
    [`POST ${BASE}/bank-accounts`]: json({}, 201),
    [`POST ${BASE}/salary`]: json(
      {
        assignment: {},
        warnings: [],
        min_wage: {
          status: 'ok',
          region_code: 'ID-JK',
          region_name: 'DKI Jakarta',
          amount: 5_396_761,
          effective_from: '2026-01-01',
          detail: '',
        },
      },
      201,
    ),
    ...draftServer(),
    ...overrides,
  })
}

export const field = (name: RegExp | string) =>
  screen.getByLabelText(typeof name === 'string' ? new RegExp(`^${name}`) : name)

export function setDate(name: string, value: string) {
  const input = field(name)
  fireEvent.change(input, { target: { value } })
  fireEvent.blur(input)
}

export async function fillPersonal(user: UserEvent, values: { nik?: string } = {}) {
  await user.type(await screen.findByLabelText(/^Nama lengkap/), 'Andi Saputra')
  await user.type(field('NIK'), values.nik ?? '3174010101900012')
  await user.type(field('Email kerja'), 'andi.saputra@nusantara.co.id')
}

export async function fillJob(user: UserEvent, branch: 'b-jkt' | 'b-sby' = 'b-jkt') {
  await screen.findByLabelText(/^Tanggal masuk/)
  setDate('Tanggal masuk', '2026-12-01')
  await user.selectOptions(field('Entitas'), branch === 'b-jkt' ? ENTITY_A : ENTITY_B)
  await user.selectOptions(field('Cabang'), branch)
  await user.selectOptions(field('Status kerja'), 'pkwtt')
}

export const next = (user: UserEvent) => user.click(screen.getByRole('button', { name: 'Lanjut' }))

/** Judul langkah aktif ("Langkah 2 dari 4: Pekerjaan & kontrak"). */
export const stepHeading = () => screen.findByRole('heading', { name: /^Langkah \d dari \d:/ })
