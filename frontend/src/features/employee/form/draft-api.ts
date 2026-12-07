/**
 * Draf form tambah karyawan lewat `/employee-drafts` (`docs/04-api.md`). Draf memuat NIK, NPWP,
 * rekening, dan gaji, jadi disimpan terenkripsi di server dan tidak pernah di
 * `localStorage`/`sessionStorage`. Payload = isian form apa adanya; langkah Gaji di kunci teratas
 * `salary` dan hanya dikirim untuk peran yang mengisi gaji (server menolak `salary` dari HR Admin).
 */
import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

import { ALL_STEPS, type EmployeeFormValues, type StepId } from './employee-form-values'

type Schemas = components['schemas']

export interface DraftSummary {
  readonly id: string
  /** Judul draf (nama karyawan yang sudah diketik), atau "Tanpa nama". */
  readonly label: string
  /** Langkah terakhir yang dibuka, untuk melanjutkan di tempat yang sama. */
  readonly step: StepId
  readonly updated_at: string
  /** Draf hilang setelah waktu ini (30 hari sejak terakhir disimpan). */
  readonly expires_at: string
}

export interface EmployeeDraft extends DraftSummary {
  /** Isian form apa adanya; bisa sebagian dan dari versi form lama. */
  readonly values: unknown
}

export interface DraftInput {
  readonly step: StepId
  readonly values: EmployeeFormValues
  /** Sertakan langkah Gaji (`payload.salary`). */
  readonly includeSalary: boolean
}

export const UNNAMED_DRAFT = 'Tanpa nama'

const TITLE_MAX = 200

const stepNumber = (id: StepId) => ALL_STEPS.findIndex((step) => step.id === id) + 1
const stepId = (value: number): StepId => (ALL_STEPS[value - 1] ?? ALL_STEPS[0]).id

function toSummary(draft: Schemas['EmployeeDraftSummary']): DraftSummary {
  const title = draft.title.trim()
  return {
    id: draft.id,
    label: title === '' ? UNNAMED_DRAFT : title,
    step: stepId(draft.step),
    updated_at: draft.updated_at,
    expires_at: draft.expires_at,
  }
}

/** Body draf: tanpa `salary` bila peran tidak mengisi gaji. */
export function draftBody(input: DraftInput): Schemas['EmployeeDraftUpdate'] {
  const payload: Record<string, unknown> = { ...input.values }
  if (!input.includeSalary) delete payload.salary
  return {
    step: stepNumber(input.step),
    title: input.values.full_name.trim().slice(0, TITLE_MAX),
    payload,
  }
}

const byId = (id: string) => ({ params: { path: { id } } })

export const draftClient = {
  /** Draf tambah karyawan milik pengguna yang sedang masuk, terbaru dulu. */
  list: async (signal: AbortSignal): Promise<DraftSummary[]> => {
    const { items } = await unwrap(api.GET('/api/v1/employee-drafts', { signal }))
    return items.filter((draft) => draft.employee_id === null).map(toSummary)
  },
  get: async (id: string, signal: AbortSignal): Promise<EmployeeDraft> => {
    const draft = await unwrap(api.GET('/api/v1/employee-drafts/{id}', { ...byId(id), signal }))
    return { ...toSummary(draft), values: draft.payload }
  },
  /** `id` null = draf baru. */
  save: async (id: string | null, input: DraftInput): Promise<DraftSummary> => {
    const body = draftBody(input)
    const saved =
      id === null
        ? await unwrap(api.POST('/api/v1/employee-drafts', { body }))
        : await unwrap(api.PUT('/api/v1/employee-drafts/{id}', { ...byId(id), body }))
    return toSummary(saved)
  },
  remove: async (id: string): Promise<void> => {
    await unwrap(api.DELETE('/api/v1/employee-drafts/{id}', byId(id)))
  },
}

export const draftKeys = {
  all: ['employee-drafts'] as const,
  list: ['employee-drafts', 'list'] as const,
  detail: (id: string) => ['employee-drafts', 'detail', id] as const,
}

export const draftListQuery = queryOptions({
  queryKey: draftKeys.list,
  queryFn: ({ signal }) => draftClient.list(signal),
})

export const draftQuery = (id: string) =>
  queryOptions({
    queryKey: draftKeys.detail(id),
    queryFn: ({ signal }) => draftClient.get(id, signal),
    // Draf dibaca sekali saat dibuka; isian berikutnya milik form. Payload sensitif tidak
    // disimpan di cache setelah form ditutup.
    staleTime: Infinity,
    gcTime: 0,
  })
