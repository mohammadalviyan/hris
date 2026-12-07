/**
 * Draf form tambah karyawan. Draf memuat NIK, NPWP, rekening, dan gaji, jadi disimpan di server
 * (terenkripsi) dan tidak pernah di `localStorage`/`sessionStorage`. Form hanya bicara ke
 * `DraftAdapter`; adapter sementara di bawah menyimpan di memori tab ini sampai kontrak endpoint
 * draf dari backend tersedia, lalu diganti adapter API tanpa mengubah form.
 */
import { queryOptions } from '@tanstack/react-query'

import { ApiError } from '@/api/client'

import type { EmployeeFormValues, StepId } from './employee-form-values'

export interface DraftSummary {
  readonly id: string
  /** Nama karyawan di draf, atau "Tanpa nama". */
  readonly label: string
  /** Langkah terakhir yang dibuka, untuk melanjutkan di tempat yang sama. */
  readonly step: StepId
  readonly updated_at: string
}

export interface EmployeeDraft extends DraftSummary {
  /** Isian form apa adanya; bisa sebagian dan dari versi form lama. */
  readonly values: unknown
}

export interface DraftInput {
  readonly step: StepId
  readonly values: EmployeeFormValues
}

export interface DraftAdapter {
  /** Draf milik pengguna yang sedang masuk, terbaru dulu. */
  list: (signal?: AbortSignal) => Promise<DraftSummary[]>
  get: (id: string, signal?: AbortSignal) => Promise<EmployeeDraft>
  /** `id` null = draf baru. */
  save: (id: string | null, input: DraftInput) => Promise<DraftSummary>
  remove: (id: string) => Promise<void>
}

export const UNNAMED_DRAFT = 'Tanpa nama'

function draftLabel(values: EmployeeFormValues): string {
  const name = values.full_name.trim()
  return name === '' ? UNNAMED_DRAFT : name
}

function notFound(): ApiError {
  return new ApiError(404, {
    type: 'urn:hris:problem:not-found',
    title: 'Draf tidak ditemukan',
    status: 404,
    detail: 'Draf tidak ditemukan atau sudah dihapus.',
  })
}

/** Adapter sementara: memori tab (hilang saat halaman dimuat ulang), tanpa Web Storage. */
export function createMemoryDraftAdapter(now: () => Date = () => new Date()): DraftAdapter {
  const drafts = new Map<string, EmployeeDraft>()
  return {
    list: () =>
      Promise.resolve(
        [...drafts.values()]
          .sort((a, b) => b.updated_at.localeCompare(a.updated_at))
          .map(({ id, label, step, updated_at }) => ({ id, label, step, updated_at })),
      ),
    get: (id) => {
      const draft = drafts.get(id)
      return draft ? Promise.resolve(draft) : Promise.reject(notFound())
    },
    save: (id, input) => {
      if (id !== null && !drafts.has(id)) return Promise.reject(notFound())
      const draft: EmployeeDraft = {
        id: id ?? crypto.randomUUID(),
        label: draftLabel(input.values),
        step: input.step,
        updated_at: now().toISOString(),
        values: structuredClone(input.values),
      }
      drafts.set(draft.id, draft)
      return Promise.resolve({
        id: draft.id,
        label: draft.label,
        step: draft.step,
        updated_at: draft.updated_at,
      })
    },
    remove: (id) => {
      drafts.delete(id)
      return Promise.resolve()
    },
  }
}

let adapter: DraftAdapter = createMemoryDraftAdapter()

export function draftAdapter(): DraftAdapter {
  return adapter
}

/** Untuk test: mulai dari adapter kosong (atau adapter tiruan). */
export function setDraftAdapter(next: DraftAdapter = createMemoryDraftAdapter()): void {
  adapter = next
}

export const draftKeys = {
  all: ['employee-drafts'] as const,
  list: ['employee-drafts', 'list'] as const,
  detail: (id: string) => ['employee-drafts', 'detail', id] as const,
}

export const draftListQuery = queryOptions({
  queryKey: draftKeys.list,
  queryFn: ({ signal }) => adapter.list(signal),
})

export const draftQuery = (id: string) =>
  queryOptions({
    queryKey: draftKeys.detail(id),
    queryFn: ({ signal }) => adapter.get(id, signal),
    // Draf dibaca sekali saat dibuka; isian berikutnya milik form.
    staleTime: Infinity,
    gcTime: 0,
  })
