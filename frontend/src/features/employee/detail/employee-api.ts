/**
 * Panggilan API K02 Detail karyawan (`docs/04-api.md#karyawan`). Semua lewat `api` bertipe dari
 * `schema.gen.ts`; error menjadi `ApiError` (`unwrap`). Karyawan di luar jangkauan → 404.
 */
import { api, ApiError, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

type Schemas = components['schemas']

export type EmployeeDetail = Schemas['EmployeeDetail']
export type EmployeeAccess = Schemas['EmployeeAccess']
export type EmployeeWarning = Schemas['EmployeeWarning']
export type EmployeeJob = Schemas['EmployeeJob']
export type EmployeeContract = Schemas['EmployeeContract']
export type EmployeeContractList = Schemas['EmployeeContractList']
export type EmployeeFamilyMember = Schemas['EmployeeFamilyMember']
export type EmployeeTaxProfileState = Schemas['EmployeeTaxProfileState']
export type EmployeeTaxProfile = Schemas['EmployeeTaxProfile']
export type EmployeeBpjs = Schemas['EmployeeBpjs']
export type EmployeeBankAccount = Schemas['EmployeeBankAccount']
export type EmployeeDocument = Schemas['EmployeeDocument']
export type DocumentType = Schemas['DocumentType']
export type UploadRequest = Schemas['UploadRequest']
export type UploadTicket = Schemas['UploadTicket']
export type EmployeeSalary = Schemas['EmployeeSalary']
export type SalaryAssignment = Schemas['SalaryAssignment']
export type SalaryAssignmentCreate = Schemas['SalaryAssignmentCreate']
export type SalaryAssignmentResult = Schemas['SalaryAssignmentResult']
export type MinWageCheck = Schemas['MinWageCheck']
export type SalaryValidationProblem = Schemas['SalaryValidationProblem']
export type RevealField = Schemas['EmployeeRevealRequest']['field']
export type MissingField = EmployeeDetail['missing_fields'][number]
export type ContractType = Schemas['ContractType']

export interface DeactivateValues {
  readonly end_date: string
  readonly end_reason?: string | undefined
}

export interface DocumentCreateValues {
  readonly type: DocumentType
  readonly object_key: string
  readonly expires_at?: string | undefined
}

const byId = (id: string) => ({ params: { path: { id } } })

export const employeeClient = {
  detail: (id: string, signal: AbortSignal) =>
    unwrap(api.GET('/api/v1/employees/{id}', { ...byId(id), signal })),
  deactivate: (id: string, values: DeactivateValues) =>
    unwrap(
      api.PATCH('/api/v1/employees/{id}', {
        ...byId(id),
        body: {
          status: 'inactive',
          end_date: values.end_date,
          ...(values.end_reason ? { end_reason: values.end_reason } : {}),
        },
      }),
    ),
  /** Nilai asli NIK/NPWP/rekening; setiap panggilan tercatat di log audit. */
  reveal: async (id: string, field: RevealField, bankAccountId?: string) =>
    (
      await unwrap(
        api.POST('/api/v1/employees/{id}/reveal', {
          ...byId(id),
          body: { field, ...(bankAccountId ? { bank_account_id: bankAccountId } : {}) },
        }),
      )
    ).value,
  jobs: async (id: string, signal: AbortSignal) =>
    (await unwrap(api.GET('/api/v1/employees/{id}/jobs', { ...byId(id), signal }))).items,
  contracts: (id: string, signal: AbortSignal) =>
    unwrap(api.GET('/api/v1/employees/{id}/contracts', { ...byId(id), signal })),
  /** URL GET presigned dokumen kontrak (5 menit). */
  contractDownload: async (id: string, contractId: string) =>
    (
      await unwrap(
        api.POST('/api/v1/employees/{id}/contracts/{contractId}/download', {
          params: { path: { id, contractId } },
        }),
      )
    ).url,
  family: async (id: string, signal: AbortSignal) =>
    (await unwrap(api.GET('/api/v1/employees/{id}/family', { ...byId(id), signal }))).items,
  taxProfile: (id: string, signal: AbortSignal) =>
    unwrap(api.GET('/api/v1/employees/{id}/tax-profile', { ...byId(id), signal })),
  bpjs: (id: string, signal: AbortSignal) =>
    unwrap(api.GET('/api/v1/employees/{id}/bpjs', { ...byId(id), signal })),
  bankAccounts: async (id: string, signal: AbortSignal) =>
    (await unwrap(api.GET('/api/v1/employees/{id}/bank-accounts', { ...byId(id), signal }))).items,
  documents: async (id: string, signal: AbortSignal) =>
    (await unwrap(api.GET('/api/v1/employees/{id}/documents', { ...byId(id), signal }))).items,
  /** Langkah 1 unggah: tiket PUT presigned (15 menit, ukuran dan content type ditandatangani). */
  uploadTicket: (id: string, body: UploadRequest) =>
    unwrap(api.POST('/api/v1/employees/{id}/uploads', { ...byId(id), body })),
  /** Langkah 3 unggah: catat dokumen dari `object_key` yang sudah dikirim ke storage. */
  createDocument: (id: string, values: DocumentCreateValues) =>
    unwrap(
      api.POST('/api/v1/employees/{id}/documents', {
        ...byId(id),
        body: {
          type: values.type,
          object_key: values.object_key,
          ...(values.expires_at ? { expires_at: values.expires_at } : {}),
        },
      }),
    ),
  deleteDocument: async (id: string, documentId: string) => {
    await unwrap(
      api.DELETE('/api/v1/employees/{id}/documents/{documentId}', {
        params: { path: { id, documentId } },
      }),
    )
  },
  /** URL GET presigned dokumen (5 menit), tercatat di log audit. */
  documentDownload: async (id: string, documentId: string) =>
    (
      await unwrap(
        api.POST('/api/v1/employees/{id}/documents/{documentId}/download', {
          params: { path: { id, documentId } },
        }),
      )
    ).url,
  salary: (id: string, signal: AbortSignal) =>
    unwrap(api.GET('/api/v1/employees/{id}/salary', { ...byId(id), signal })),
  createSalary: (id: string, body: SalaryAssignmentCreate) =>
    unwrap(api.POST('/api/v1/employees/{id}/salary', { ...byId(id), body })),
}

/** Error dari langkah PUT ke object storage (di luar API, tanpa problem+json). */
export class StorageUploadError extends Error {
  readonly status: number

  constructor(status: number) {
    super(`Object storage menjawab ${status}`)
    this.name = 'StorageUploadError'
    this.status = status
  }
}

/**
 * Langkah 2 unggah: kirim file mentah ke URL presigned dengan header dari tiket. Request ini ke
 * object storage, bukan ke API, jadi tanpa cookie dan tanpa header CSRF.
 */
export async function putToStorage(ticket: UploadTicket, file: Blob): Promise<void> {
  const response = await fetch(ticket.upload_url, {
    method: ticket.method,
    headers: ticket.headers,
    body: file,
    credentials: 'omit',
  })
  if (!response.ok) throw new StorageUploadError(response.status)
}

/** Problem 422 `below_min_wage`: nominal upah minimum yang dilanggar, bila ada. */
export function belowMinWageProblem(error: unknown): MinWageCheck | null {
  if (!(error instanceof ApiError) || error.status !== 422) return null
  if (!error.fieldErrors.some((item) => item.code === 'below_min_wage')) return null
  const problem = error.problem as SalaryValidationProblem | undefined
  return problem?.min_wage ?? null
}
