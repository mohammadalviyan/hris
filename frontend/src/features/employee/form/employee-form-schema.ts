/**
 * Validasi K03 dalam satu skema Zod. Aturannya bergantung pada mode (tambah/ubah), langkah Gaji,
 * nilai awal (mode ubah: tanggal berlaku hanya wajib bila jabatan/pajak berubah), dan upah
 * minimum cabang, jadi skema dibangun ulang dari `SchemaContext`. Semua aturan memakai pesan
 * Indonesia dan path field yang sama dengan body API.
 */
import { z } from 'zod'

import type { Branch, MinWageRegion } from '@/features/org/org-api'

import type { MinWageCheck } from '../detail/employee-api'
import { parseRupiahInput } from '../detail/employee-labels'
import { type EmployeeFormValues, MAX_RUPIAH, OTHER_BANK } from './employee-form-values'

export interface SchemaContext {
  readonly mode: 'create' | 'edit'
  readonly includeSalary: boolean
  /** Nilai awal form (mode ubah: dari API; mode tambah: nilai kosong). */
  readonly initial: EmployeeFormValues
  /** Mode ubah: profil pajak yang berlaku punya NPWP (nilainya tidak pernah dikirim). */
  readonly hasNpwp: boolean
  /** Upah minimum cabang terpilih, untuk mewajibkan alasan gaji di bawahnya. */
  readonly minWageOf: (branchId: string) => MinWageInfo
}

/** Upah minimum cabang yang diketahui form (dari wilayah cabang atau dari 422 server). */
export interface MinWageInfo {
  readonly status: 'known' | 'unavailable' | 'no_region' | 'no_branch'
  /** Rupiah penuh; `null` bila belum diketahui. */
  readonly amount: bigint | null
  readonly regionName: string | null
  /** Penjelasan dari server (422 `below_min_wage`). */
  readonly detail?: string | undefined
  /** Server menolak gaji dengan 422 `below_min_wage`: alasan wajib walau nominal tak dikenal. */
  readonly rejected: boolean
}

/**
 * Upah minimum untuk cabang `branchId`: dari 422 `below_min_wage` bila ada (memakai cabang pada
 * tanggal berlaku gaji, jadi lebih tepat), selain itu dari wilayah upah minimum cabang.
 */
export function minWageInfo(
  branchId: string,
  branches: readonly Branch[],
  regions: readonly MinWageRegion[],
  rejectedBy: MinWageCheck | null,
): MinWageInfo {
  if (rejectedBy) {
    return {
      status: rejectedBy.amount === null ? 'unavailable' : 'known',
      amount: rejectedBy.amount === null ? null : BigInt(rejectedBy.amount),
      regionName: rejectedBy.region_name,
      detail: rejectedBy.detail,
      rejected: true,
    }
  }
  const branch = branches.find((item) => item.id === branchId)
  if (!branch) return { status: 'no_branch', amount: null, regionName: null, rejected: false }
  const region = regions.find((item) => item.code === branch.min_wage_region_code)
  if (!region) return { status: 'no_region', amount: null, regionName: null, rejected: false }
  if (region.amount === null) {
    return { status: 'unavailable', amount: null, regionName: region.name, rejected: false }
  }
  return {
    status: 'known',
    amount: BigInt(region.amount),
    regionName: region.name,
    rejected: false,
  }
}

const DIGITS_16 = /^\d{16}$/
const EMPLOYEE_NUMBER = /^[0-9A-Za-z][0-9A-Za-z./_-]*$/
const PHONE = /^\+?[0-9][0-9 -]*$/
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const BPJS_NUMBER = /^\d{8,20}$/
const ACCOUNT_NUMBER = /^\d{5,20}$/
const BANK_CODE = /^\d{3}$/

/** Field pekerjaan yang, bila berubah di mode ubah, membuat baris jabatan baru. */
const JOB_FIELDS = [
  'entity_id',
  'branch_id',
  'department_id',
  'position_id',
  'grade_id',
  'manager_employee_id',
  'work_pattern',
] as const

export function jobChanged(values: EmployeeFormValues, initial: EmployeeFormValues): boolean {
  return JOB_FIELDS.some((field) => values.job[field] !== initial.job[field])
}

/** Mode ubah: profil pajak baru perlu disimpan. */
export function taxChanged(values: EmployeeFormValues, initial: EmployeeFormValues): boolean {
  const tax = values.tax_profile
  return (
    tax.ptkp_status !== initial.tax_profile.ptkp_status || tax.npwp.trim() !== '' || tax.remove_npwp
  )
}

export function bpjsFilled(values: EmployeeFormValues): boolean {
  const bpjs = values.bpjs
  return (
    bpjs.bpjs_tk_number.trim() !== '' ||
    bpjs.bpjs_kes_number.trim() !== '' ||
    !bpjs.jp_enrolled ||
    bpjs.extra_family_count.trim() !== '0'
  )
}

export function bpjsChanged(values: EmployeeFormValues, initial: EmployeeFormValues): boolean {
  const a = values.bpjs
  const b = initial.bpjs
  return (
    a.bpjs_tk_number.trim() !== b.bpjs_tk_number ||
    a.bpjs_kes_number.trim() !== b.bpjs_kes_number ||
    a.jp_enrolled !== b.jp_enrolled ||
    a.extra_family_count.trim() !== b.extra_family_count
  )
}

export function bankFilled(values: EmployeeFormValues): boolean {
  const bank = values.bank_account
  return (
    bank.bank_code !== '' || bank.account_number.trim() !== '' || bank.account_name.trim() !== ''
  )
}

/** Kode bank yang dikirim: pilihan daftar, atau isian "Bank lain". */
export function bankCode(values: EmployeeFormValues): string {
  const bank = values.bank_account
  return bank.bank_code === OTHER_BANK ? bank.bank_code_other.trim() : bank.bank_code
}

/** Gaji pokok di bawah upah minimum yang diketahui, atau ditolak server: alasan wajib. */
export function needsMinWageReason(
  baseSalary: string,
  minWage: bigint | null,
  rejected: boolean,
): boolean {
  if (rejected) return true
  const amount = parseRupiahInput(baseSalary)
  return amount !== null && minWage !== null && amount < minWage
}

const looseString = z.string()

const valuesShape = z.object({
  full_name: looseString,
  employee_number: looseString,
  nik: looseString,
  email: looseString,
  phone: looseString,
  birth_place: looseString,
  birth_date: looseString,
  gender: looseString,
  religion: looseString,
  marital_status: looseString,
  address: looseString,
  join_date: looseString,
  job: z.object({
    effective_from: looseString,
    entity_id: looseString,
    branch_id: looseString,
    department_id: looseString,
    position_id: looseString,
    grade_id: looseString,
    manager_employee_id: looseString,
    manager_label: looseString,
    work_pattern: looseString,
  }),
  contract: z.object({
    add: z.boolean(),
    type: looseString,
    start_date: looseString,
    end_date: looseString,
  }),
  tax_profile: z.object({
    effective_from: looseString,
    npwp: looseString,
    remove_npwp: z.boolean(),
    ptkp_status: looseString,
  }),
  bpjs: z.object({
    bpjs_tk_number: looseString,
    bpjs_kes_number: looseString,
    jp_enrolled: z.boolean(),
    extra_family_count: looseString,
  }),
  bank_account: z.object({
    bank_code: looseString,
    bank_code_other: looseString,
    account_number: looseString,
    account_name: looseString,
  }),
  salary: z.object({
    effective_from: looseString,
    base_salary: looseString,
    below_min_wage_reason: looseString,
  }),
})

type Issue = readonly [path: string, message: string]

/** Semua pelanggaran aturan K03 sebagai pasangan path + pesan (urutan field di form). */
export function employeeFormIssues(values: EmployeeFormValues, context: SchemaContext): Issue[] {
  const issues: Issue[] = []
  const add = (path: string, message: string) => issues.push([path, message])
  const create = context.mode === 'create'
  const blank = (value: string) => value.trim() === ''

  // Langkah 1: data pribadi.
  if (blank(values.full_name)) add('full_name', 'Isi nama lengkap sesuai KTP.')
  else if (values.full_name.trim().length > 200) add('full_name', 'Maksimal 200 karakter.')
  const number = values.employee_number.trim()
  if (number !== '' && (number.length > 30 || !EMPLOYEE_NUMBER.test(number))) {
    add(
      'employee_number',
      'Gunakan huruf, angka, titik, garis miring, tanda hubung, atau garis bawah (maksimal 30).',
    )
  }
  const nik = values.nik.trim()
  if (create && nik === '') add('nik', 'Isi NIK 16 digit sesuai KTP.')
  else if (nik !== '' && !DIGITS_16.test(nik)) add('nik', 'NIK harus 16 digit angka.')
  const email = values.email.trim()
  if (email === '') add('email', 'Isi email kerja.')
  else if (email.length > 254 || !EMAIL.test(email)) {
    add('email', 'Format email belum benar, contoh: nama@perusahaan.co.id.')
  }
  const phone = values.phone.trim()
  if (phone !== '' && (phone.length < 6 || phone.length > 20 || !PHONE.test(phone))) {
    add('phone', 'Isi 6–20 angka, boleh diawali +, contoh: 0812-3456-7890.')
  }
  if (values.birth_place.trim().length > 100) add('birth_place', 'Maksimal 100 karakter.')
  if (values.address.trim().length > 500) add('address', 'Maksimal 500 karakter.')

  // Langkah 2: pekerjaan dan kontrak.
  if (blank(values.join_date)) add('join_date', 'Isi tanggal masuk.')
  if (
    values.birth_date !== '' &&
    values.join_date !== '' &&
    values.birth_date >= values.join_date
  ) {
    add('birth_date', 'Tanggal lahir harus sebelum tanggal masuk.')
  }
  const job = values.job
  if (job.entity_id === '') add('job.entity_id', 'Pilih entitas.')
  if (job.branch_id === '') add('job.branch_id', 'Pilih cabang.')
  if (job.work_pattern === '') add('job.work_pattern', 'Pilih pola kerja.')
  if (!create && jobChanged(values, context.initial) && job.effective_from === '') {
    add('job.effective_from', 'Isi tanggal berlaku jabatan baru.')
  }
  const contract = values.contract
  if (create || contract.add) {
    if (contract.type === '') add('contract.type', 'Pilih status kerja.')
    if (contract.start_date === '') add('contract.start_date', 'Isi tanggal mulai kontrak.')
    const needsEnd = contract.type === 'pkwt' || contract.type === 'probation'
    if (needsEnd && contract.end_date === '') {
      add('contract.end_date', 'Isi tanggal berakhir untuk PKWT atau masa percobaan.')
    } else if (needsEnd && contract.start_date !== '' && contract.end_date <= contract.start_date) {
      add('contract.end_date', 'Tanggal berakhir harus setelah tanggal mulai.')
    }
  }

  // Langkah 3: pajak, BPJS, rekening. Semua boleh dilengkapi nanti.
  const tax = values.tax_profile
  const npwp = tax.npwp.trim()
  if (npwp !== '' && !DIGITS_16.test(npwp)) add('tax_profile.npwp', 'NPWP harus 16 digit angka.')
  if (create) {
    if (npwp !== '' && tax.ptkp_status === '') {
      add('tax_profile.ptkp_status', 'Pilih status PTKP untuk menyimpan NPWP.')
    }
  } else if (taxChanged(values, context.initial)) {
    if (tax.ptkp_status === '') add('tax_profile.ptkp_status', 'Pilih status PTKP.')
    if (tax.effective_from === '') {
      add('tax_profile.effective_from', 'Isi tanggal berlaku profil pajak baru.')
    }
    if (context.hasNpwp && npwp === '' && !tax.remove_npwp) {
      add(
        'tax_profile.npwp',
        'Ketik ulang NPWP untuk profil pajak baru, atau centang "Karyawan tidak lagi memakai NPWP".',
      )
    }
  }
  const bpjs = values.bpjs
  if (bpjs.bpjs_tk_number.trim() !== '' && !BPJS_NUMBER.test(bpjs.bpjs_tk_number.trim())) {
    add('bpjs.bpjs_tk_number', 'Isi 8–20 digit angka.')
  }
  if (bpjs.bpjs_kes_number.trim() !== '' && !BPJS_NUMBER.test(bpjs.bpjs_kes_number.trim())) {
    add('bpjs.bpjs_kes_number', 'Isi 8–20 digit angka.')
  }
  const extra = bpjs.extra_family_count.trim()
  if (!/^\d{1,2}$/.test(extra) || Number(extra) > 10) {
    add('bpjs.extra_family_count', 'Isi angka 0–10.')
  }
  if (bankFilled(values)) {
    const bank = values.bank_account
    if (bank.bank_code === '') add('bank_account.bank_code', 'Pilih bank.')
    else if (bank.bank_code === OTHER_BANK && !BANK_CODE.test(bank.bank_code_other.trim())) {
      add('bank_account.bank_code_other', 'Isi kode bank 3 digit, contoh: 014.')
    }
    const account = bank.account_number.trim()
    if (account === '') add('bank_account.account_number', 'Isi nomor rekening.')
    else if (!ACCOUNT_NUMBER.test(account)) {
      add('bank_account.account_number', 'Nomor rekening 5–20 digit angka, tanpa titik atau spasi.')
    }
    const name = bank.account_name.trim()
    if (name === '') add('bank_account.account_name', 'Isi nama pemilik rekening.')
    else if (name.length > 200) add('bank_account.account_name', 'Maksimal 200 karakter.')
  }

  // Langkah 4: gaji (Super Admin; mode ubah juga pemegang `manage_salary`).
  if (context.includeSalary) {
    const salary = values.salary
    const filled = salary.base_salary.trim() !== ''
    if (create && !filled) add('salary.base_salary', 'Isi gaji pokok.')
    if (filled) {
      const amount = parseRupiahInput(salary.base_salary)
      if (amount === null) {
        add('salary.base_salary', 'Isi gaji pokok dalam rupiah penuh, contoh: 12.500.000.')
      } else if (amount <= 0n || amount > MAX_RUPIAH) {
        add('salary.base_salary', 'Gaji pokok harus lebih dari Rp0.')
      }
    }
    if ((create || filled) && salary.effective_from === '') {
      add('salary.effective_from', 'Isi tanggal berlaku gaji.')
    }
    const minWage = context.minWageOf(values.job.branch_id)
    if (filled && needsMinWageReason(salary.base_salary, minWage.amount, minWage.rejected)) {
      const reason = salary.below_min_wage_reason.trim()
      if (reason === '') {
        add('salary.below_min_wage_reason', 'Isi alasan gaji di bawah upah minimum.')
      } else if (reason.length > 500) {
        add('salary.below_min_wage_reason', 'Maksimal 500 karakter.')
      }
    }
  }
  return issues
}

/** Skema untuk `zodResolver`; output sama dengan input (konversi di `employee-form-save.ts`). */
export function buildEmployeeFormSchema(context: SchemaContext) {
  return valuesShape.superRefine((values, ctx) => {
    for (const [path, message] of employeeFormIssues(values as EmployeeFormValues, context)) {
      ctx.addIssue({ code: 'custom', path: path.split('.'), message })
    }
  })
}
