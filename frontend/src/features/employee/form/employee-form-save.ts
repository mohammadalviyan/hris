/**
 * Simpan K03. Tambah: `POST /employees` (tanpa gaji) lalu sub-resource langkah 3 dan gaji
 * (Super Admin). Ubah: hanya bagian yang berubah, jabatan dan gaji sebagai baris baru dengan
 * tanggal berlaku. Setelah karyawan ada, setiap bagian disimpan sendiri-sendiri: kegagalan satu
 * bagian tidak membatalkan yang lain dan dilaporkan sebagai `failures` agar tidak ada isian yang
 * hilang diam-diam.
 */
import { ApiError } from '@/api/client'
import { describeError } from '@/lib/errors'

import type { EmployeeWarning } from '../detail/employee-api'
import { parseRupiahInput } from '../detail/employee-labels'
import { type EmployeeCreate, employeeFormClient, type EmployeeUpdate } from './employee-form-api'
import {
  bankCode,
  bankFilled,
  bpjsChanged,
  bpjsFilled,
  jobChanged,
  needsMinWageReason,
  taxChanged,
} from './employee-form-schema'
import { emptyEmployeeValues, type EmployeeFormValues } from './employee-form-values'

export type SectionId =
  'personal' | 'job' | 'contract' | 'tax_profile' | 'bpjs' | 'bank_account' | 'salary'

/** Nama bagian dalam kalimat ("rekening bank belum tersimpan"). */
export const SECTION_LABELS: Readonly<Record<SectionId, string>> = {
  personal: 'data pribadi',
  job: 'jabatan',
  contract: 'kontrak',
  tax_profile: 'profil pajak',
  bpjs: 'data BPJS',
  bank_account: 'rekening bank',
  salary: 'gaji',
}

/** Langkah form (1-based) tempat bagian diisi, untuk tautan "Lengkapi". */
export const SECTION_STEP: Readonly<Record<SectionId, number>> = {
  personal: 1,
  job: 2,
  contract: 2,
  tax_profile: 3,
  bpjs: 3,
  bank_account: 3,
  salary: 4,
}

/** Awalan path field form untuk error 422 dari sub-resource (`npwp` → `tax_profile.npwp`). */
const FIELD_PREFIX: Readonly<Record<SectionId, string>> = {
  personal: '',
  job: 'job.',
  contract: 'contract.',
  tax_profile: 'tax_profile.',
  bpjs: 'bpjs.',
  bank_account: 'bank_account.',
  salary: 'salary.',
}

export interface SectionFailure {
  readonly section: SectionId
  /** Error asli dengan field 422 sudah diberi awalan path form. */
  readonly error: unknown
  /** Kalimat siap tampil: pesan field pertama dari server, atau pesan umum. */
  readonly message: string
}

export interface SaveOutcome {
  readonly employeeId: string
  readonly saved: readonly SectionId[]
  readonly failures: readonly SectionFailure[]
  /** Peringatan dari `POST /salary` (di bawah upah minimum, upah minimum belum tersedia). */
  readonly salaryWarnings: readonly EmployeeWarning[]
}

export interface SaveContext {
  readonly includeSalary: boolean
  readonly minWage: bigint | null
  readonly belowMinWageRejected: boolean
}

const trimmed = (value: string) => value.trim()
const optional = (value: string): string | undefined =>
  value.trim() === '' ? undefined : value.trim()

/** Kunci yang bisa `undefined` menjadi opsional tanpa `undefined` (`exactOptionalPropertyTypes`). */
type Compact<T> = {
  [K in keyof T as undefined extends T[K] ? never : K]: T[K]
} & {
  [K in keyof T as undefined extends T[K] ? K : never]?: Exclude<T[K], undefined>
}

/** Hapus kunci bernilai `undefined` agar body tidak memuat field kosong. */
function compact<T extends object>(value: T): Compact<T> {
  return Object.fromEntries(
    Object.entries(value).filter(([, item]) => item !== undefined),
  ) as Compact<T>
}

export function toCreateBody(values: EmployeeFormValues): EmployeeCreate {
  const job = values.job
  const contract = values.contract
  const withEnd = contract.type === 'pkwt' || contract.type === 'probation'
  return compact({
    employee_number: optional(values.employee_number),
    full_name: trimmed(values.full_name),
    nik: trimmed(values.nik),
    birth_place: optional(values.birth_place),
    birth_date: optional(values.birth_date),
    gender: values.gender === '' ? undefined : values.gender,
    religion: values.religion === '' ? undefined : values.religion,
    marital_status: values.marital_status === '' ? undefined : values.marital_status,
    email: trimmed(values.email),
    phone: optional(values.phone),
    address: optional(values.address),
    join_date: values.join_date,
    job: compact({
      entity_id: job.entity_id,
      branch_id: job.branch_id,
      department_id: optional(job.department_id),
      position_id: optional(job.position_id),
      grade_id: optional(job.grade_id),
      manager_employee_id: optional(job.manager_employee_id),
      work_pattern: job.work_pattern === '' ? '5_day' : job.work_pattern,
    }),
    contract: compact({
      type: contract.type === '' ? 'pkwtt' : contract.type,
      start_date: contract.start_date,
      end_date: withEnd ? optional(contract.end_date) : undefined,
    }),
  })
}

/** PATCH hanya field pribadi yang berubah; field opsional yang dikosongkan dikirim `null`. */
export function toUpdateBody(
  values: EmployeeFormValues,
  initial: EmployeeFormValues,
): EmployeeUpdate {
  const body: Record<string, unknown> = {}
  const text = ['birth_place', 'phone', 'address'] as const
  for (const key of text) {
    if (trimmed(values[key]) !== initial[key]) body[key] = optional(values[key]) ?? null
  }
  const choices = ['gender', 'religion', 'marital_status'] as const
  for (const key of choices) {
    if (values[key] !== initial[key]) body[key] = values[key] === '' ? null : values[key]
  }
  if (values.birth_date !== initial.birth_date)
    body.birth_date = optional(values.birth_date) ?? null
  if (trimmed(values.full_name) !== initial.full_name) body.full_name = trimmed(values.full_name)
  if (trimmed(values.email) !== initial.email) body.email = trimmed(values.email)
  const number = trimmed(values.employee_number)
  if (number !== '' && number !== initial.employee_number) body.employee_number = number
  if (trimmed(values.nik) !== '') body.nik = trimmed(values.nik)
  if (values.join_date !== initial.join_date) body.join_date = values.join_date
  return body
}

function salaryBody(values: EmployeeFormValues, context: SaveContext) {
  const salary = values.salary
  const amount = parseRupiahInput(salary.base_salary) ?? 0n
  const reason = salary.below_min_wage_reason.trim()
  const withReason =
    reason !== '' &&
    needsMinWageReason(salary.base_salary, context.minWage, context.belowMinWageRejected)
  return {
    effective_from: salary.effective_from,
    // Aman: skema membatasi gaji ≤ Number.MAX_SAFE_INTEGER, jadi tetap bilangan bulat tepat.
    base_salary: Number(amount),
    ...(withReason ? { below_min_wage_reason: reason } : {}),
  }
}

function bankBody(values: EmployeeFormValues, primary: boolean) {
  return {
    bank_code: bankCode(values),
    account_number: trimmed(values.bank_account.account_number),
    account_name: trimmed(values.bank_account.account_name),
    ...(primary ? { is_primary: true as const } : {}),
  }
}

function bpjsBody(values: EmployeeFormValues) {
  const bpjs = values.bpjs
  return compact({
    bpjs_tk_number: optional(bpjs.bpjs_tk_number),
    bpjs_kes_number: optional(bpjs.bpjs_kes_number),
    jp_enrolled: bpjs.jp_enrolled,
    extra_family_count: Number(bpjs.extra_family_count.trim()),
  })
}

/** Salin `ApiError` dengan field 422 diberi awalan path form bagian itu. */
export function prefixFieldErrors(error: unknown, section: SectionId): unknown {
  const prefix = FIELD_PREFIX[section]
  if (!(error instanceof ApiError) || prefix === '' || error.fieldErrors.length === 0) {
    return error
  }
  const problem = error.problem
  if (!problem) return error
  return new ApiError(
    error.status,
    {
      ...problem,
      errors: error.fieldErrors.map((item) => ({ ...item, field: `${prefix}${item.field}` })),
    },
    { cause: error },
  )
}

function failureMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const first = error.fieldErrors[0]
    if (first) return first.message
    if (error.status === 403) return 'Anda tidak punya akses untuk menyimpan bagian ini.'
  }
  return describeError(error).message
}

type Step = readonly [SectionId, () => Promise<unknown>]

async function runSections(employeeId: string, steps: readonly Step[]): Promise<SaveOutcome> {
  const saved: SectionId[] = []
  const failures: SectionFailure[] = []
  let salaryWarnings: readonly EmployeeWarning[] = []
  for (const [section, run] of steps) {
    try {
      const result = await run()
      saved.push(section)
      if (section === 'salary' && result && typeof result === 'object' && 'warnings' in result) {
        salaryWarnings = (result as { warnings: EmployeeWarning[] }).warnings
      }
    } catch (error) {
      failures.push({
        section,
        error: prefixFieldErrors(error, section),
        message: failureMessage(error),
      })
    }
  }
  return { employeeId, saved, failures, salaryWarnings }
}

/**
 * Tambah karyawan. Error `POST /employees` dilempar apa adanya (field 422 cocok dengan path form);
 * setelah karyawan dibuat, sisa bagian tidak pernah melempar.
 */
export async function createEmployee(
  values: EmployeeFormValues,
  context: SaveContext,
): Promise<SaveOutcome> {
  const created = await employeeFormClient.create(toCreateBody(values))
  const id = created.id
  const steps: Step[] = []
  const tax = values.tax_profile
  if (tax.ptkp_status !== '') {
    steps.push([
      'tax_profile',
      () =>
        employeeFormClient.setTaxProfile(id, {
          effective_from: values.join_date,
          ptkp_status: tax.ptkp_status as Exclude<typeof tax.ptkp_status, ''>,
          ...(tax.npwp.trim() === '' ? {} : { npwp: tax.npwp.trim() }),
        }),
    ])
  }
  if (bpjsFilled(values)) {
    steps.push(['bpjs', () => employeeFormClient.setBpjs(id, bpjsBody(values))])
  }
  if (bankFilled(values)) {
    steps.push([
      'bank_account',
      () => employeeFormClient.createBankAccount(id, bankBody(values, false)),
    ])
  }
  if (context.includeSalary && values.salary.base_salary.trim() !== '') {
    steps.push(['salary', () => employeeFormClient.createSalary(id, salaryBody(values, context))])
  }
  return runSections(id, steps)
}

export interface EditContext extends SaveContext {
  readonly initial: EmployeeFormValues
}

/** Bagian yang akan disimpan di mode ubah (yang berubah saja). */
export function changedSections(values: EmployeeFormValues, context: EditContext): SectionId[] {
  const sections: SectionId[] = []
  if (Object.keys(toUpdateBody(values, context.initial)).length > 0) sections.push('personal')
  if (jobChanged(values, context.initial)) sections.push('job')
  if (values.contract.add) sections.push('contract')
  if (taxChanged(values, context.initial)) sections.push('tax_profile')
  if (bpjsChanged(values, context.initial)) sections.push('bpjs')
  if (bankFilled(values)) sections.push('bank_account')
  if (context.includeSalary && values.salary.base_salary.trim() !== '') sections.push('salary')
  return sections
}

/** Ubah karyawan: hanya bagian yang berubah, masing-masing satu panggilan. */
export async function updateEmployee(
  id: string,
  values: EmployeeFormValues,
  context: EditContext,
  only?: readonly SectionId[],
): Promise<SaveOutcome> {
  const sections = new Set(only ?? changedSections(values, context))
  const job = values.job
  const contract = values.contract
  const tax = values.tax_profile
  const runners: Record<SectionId, () => Promise<unknown>> = {
    personal: () => employeeFormClient.update(id, toUpdateBody(values, context.initial)),
    job: () =>
      employeeFormClient.createJob(
        id,
        compact({
          effective_from: job.effective_from,
          entity_id: job.entity_id,
          branch_id: job.branch_id,
          department_id: optional(job.department_id),
          position_id: optional(job.position_id),
          grade_id: optional(job.grade_id),
          manager_employee_id: optional(job.manager_employee_id),
          work_pattern: job.work_pattern === '' ? '5_day' : job.work_pattern,
        }),
      ),
    contract: () =>
      employeeFormClient.createContract(
        id,
        compact({
          type: contract.type === '' ? 'pkwtt' : contract.type,
          start_date: contract.start_date,
          end_date:
            contract.type === 'pkwt' || contract.type === 'probation'
              ? optional(contract.end_date)
              : undefined,
        }),
      ),
    tax_profile: () =>
      employeeFormClient.setTaxProfile(id, {
        effective_from: tax.effective_from,
        ptkp_status: tax.ptkp_status as Exclude<typeof tax.ptkp_status, ''>,
        ...(tax.npwp.trim() === '' || tax.remove_npwp ? {} : { npwp: tax.npwp.trim() }),
      }),
    bpjs: () => employeeFormClient.setBpjs(id, bpjsBody(values)),
    bank_account: () => employeeFormClient.createBankAccount(id, bankBody(values, true)),
    salary: () => employeeFormClient.createSalary(id, salaryBody(values, context)),
  }
  const order: SectionId[] = [
    'personal',
    'job',
    'contract',
    'tax_profile',
    'bpjs',
    'bank_account',
    'salary',
  ]
  return runSections(
    id,
    order.filter((section) => sections.has(section)).map((section) => [section, runners[section]]),
  )
}

/**
 * Setelah simpan sebagian di mode ubah: nilai bagian yang tersimpan menjadi nilai awal baru, dan
 * isian "tambah" (kontrak, rekening, gaji, NIK, NPWP baru) dikosongkan agar tidak dikirim ulang.
 */
export function afterPartialSave(
  values: EmployeeFormValues,
  initial: EmployeeFormValues,
  saved: readonly SectionId[],
): { nextInitial: EmployeeFormValues; nextValues: EmployeeFormValues } {
  const empty = emptyEmployeeValues()
  const nextValues = structuredClone(values)
  const nextInitial = structuredClone(initial)
  const has = (section: SectionId) => saved.includes(section)
  if (has('personal')) {
    nextValues.nik = ''
    for (const key of [
      'full_name',
      'employee_number',
      'email',
      'phone',
      'birth_place',
      'birth_date',
      'gender',
      'religion',
      'marital_status',
      'address',
      'join_date',
    ] as const) {
      ;(nextInitial as unknown as Record<string, unknown>)[key] = nextValues[key]
    }
  }
  if (has('job')) nextInitial.job = { ...nextValues.job }
  if (has('tax_profile')) {
    nextValues.tax_profile = {
      ...nextValues.tax_profile,
      npwp: '',
      remove_npwp: false,
      effective_from: '',
    }
    nextInitial.tax_profile = { ...nextValues.tax_profile }
  }
  if (has('bpjs')) nextInitial.bpjs = { ...nextValues.bpjs }
  // Isian "tambah baru" yang sudah tersimpan dikosongkan, begitu juga nilai awalnya.
  if (has('contract')) {
    nextValues.contract = { ...empty.contract }
    nextInitial.contract = { ...empty.contract }
  }
  if (has('bank_account')) {
    nextValues.bank_account = { ...empty.bank_account }
    nextInitial.bank_account = { ...empty.bank_account }
  }
  if (has('salary')) {
    nextValues.salary = { ...empty.salary }
    nextInitial.salary = { ...empty.salary }
  }
  return { nextInitial, nextValues }
}
