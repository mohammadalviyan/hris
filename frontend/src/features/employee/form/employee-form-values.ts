/**
 * Nilai form K03 (tambah/ubah karyawan) dan pembagian langkahnya. Semua isian disimpan sebagai
 * string atau boolean apa adanya (termasuk gaji "12.500.000"); konversi ke body API ada di
 * `employee-form-save.ts`. Bentuknya mengikuti `EmployeeCreate` agar error 422 server
 * (`nik`, `job.entity_id`, `contract.end_date`) langsung jatuh ke field yang sama.
 */
import type { components } from '@/api/schema.gen'
import type { Me } from '@/features/access/menu'

type Schemas = components['schemas']

export type Gender = Schemas['Gender']
export type Religion = Schemas['Religion']
export type MaritalStatus = Schemas['MaritalStatus']
export type ContractType = Schemas['ContractType']
export type WorkPattern = Schemas['WorkPattern']
export type PtkpStatus = Schemas['PtkpStatus']

export interface EmployeeFormValues {
  full_name: string
  employee_number: string
  /** Mode ubah: kosong = NIK tidak diubah (nilai lama tidak pernah dikirim ke browser). */
  nik: string
  email: string
  phone: string
  birth_place: string
  birth_date: string
  gender: Gender | ''
  religion: Religion | ''
  marital_status: MaritalStatus | ''
  address: string
  join_date: string
  job: {
    /** Mode ubah saja: tanggal berlaku jabatan baru. */
    effective_from: string
    entity_id: string
    branch_id: string
    department_id: string
    position_id: string
    grade_id: string
    manager_employee_id: string
    /** Nama atasan terpilih untuk tampilan; tidak dikirim. */
    manager_label: string
    work_pattern: WorkPattern | ''
  }
  contract: {
    /** Mode ubah saja: tambah kontrak baru (perpanjangan atau perubahan status). */
    add: boolean
    type: ContractType | ''
    start_date: string
    end_date: string
  }
  tax_profile: {
    /** Mode ubah saja; mode tambah memakai tanggal masuk. */
    effective_from: string
    /** Kosong = tanpa NPWP (tambah) atau tidak diganti (ubah). */
    npwp: string
    /** Mode ubah: karyawan tidak lagi memakai NPWP. */
    remove_npwp: boolean
    ptkp_status: PtkpStatus | ''
  }
  bpjs: {
    bpjs_tk_number: string
    bpjs_kes_number: string
    jp_enrolled: boolean
    extra_family_count: string
  }
  bank_account: {
    bank_code: string
    /** Kode bank 3 digit bila memilih "Bank lain". */
    bank_code_other: string
    account_number: string
    account_name: string
  }
  salary: {
    effective_from: string
    /** Rupiah penuh dengan pemisah ribuan, mis. "12.500.000". */
    base_salary: string
    below_min_wage_reason: string
  }
}

export const OTHER_BANK = 'lainnya'

export function emptyEmployeeValues(): EmployeeFormValues {
  return {
    full_name: '',
    employee_number: '',
    nik: '',
    email: '',
    phone: '',
    birth_place: '',
    birth_date: '',
    gender: '',
    religion: '',
    marital_status: '',
    address: '',
    join_date: '',
    job: {
      effective_from: '',
      entity_id: '',
      branch_id: '',
      department_id: '',
      position_id: '',
      grade_id: '',
      manager_employee_id: '',
      manager_label: '',
      work_pattern: '5_day',
    },
    contract: { add: false, type: '', start_date: '', end_date: '' },
    tax_profile: { effective_from: '', npwp: '', remove_npwp: false, ptkp_status: '' },
    bpjs: { bpjs_tk_number: '', bpjs_kes_number: '', jp_enrolled: true, extra_family_count: '0' },
    bank_account: { bank_code: '', bank_code_other: '', account_number: '', account_name: '' },
    salary: { effective_from: '', base_salary: '', below_min_wage_reason: '' },
  }
}

/**
 * Gabungkan nilai sebagian (draf, sisa isian yang gagal tersimpan) ke nilai kosong, satu tingkat
 * kelompok dalam, agar field baru di versi form berikutnya tetap punya nilai awal.
 */
export function mergeEmployeeValues(
  base: EmployeeFormValues,
  partial: unknown,
): EmployeeFormValues {
  if (typeof partial !== 'object' || partial === null) return base
  const source = partial as Record<string, unknown>
  const result: Record<string, unknown> = { ...base }
  for (const [key, baseValue] of Object.entries(base)) {
    const value = source[key]
    if (value === undefined) continue
    if (typeof baseValue === 'object' && baseValue !== null) {
      if (typeof value !== 'object' || value === null) continue
      const group: Record<string, unknown> = { ...(baseValue as Record<string, unknown>) }
      for (const [field, fieldBase] of Object.entries(baseValue as Record<string, unknown>)) {
        const fieldValue = (value as Record<string, unknown>)[field]
        if (typeof fieldValue === typeof fieldBase) group[field] = fieldValue
      }
      result[key] = group
    } else if (typeof value === typeof baseValue) {
      result[key] = value
    }
  }
  return result as unknown as EmployeeFormValues
}

export type StepId = 'pribadi' | 'pekerjaan' | 'pajak' | 'gaji'

export interface FormStep {
  readonly id: StepId
  readonly label: string
  /** Penjelasan satu baris tahap aktif di bawah stepper. */
  readonly description: string
}

export const ALL_STEPS: readonly [FormStep, ...FormStep[]] = [
  {
    id: 'pribadi',
    label: 'Data pribadi',
    description: 'Identitas dan kontak karyawan. NIK dan email harus unik.',
  },
  {
    id: 'pekerjaan',
    label: 'Pekerjaan & kontrak',
    description: 'Penempatan, atasan, pola kerja, dan kontrak awal.',
  },
  {
    id: 'pajak',
    label: 'Pajak, BPJS & rekening',
    description: 'Boleh dilengkapi nanti; yang kosong tampil sebagai data wajib belum lengkap.',
  },
  {
    id: 'gaji',
    label: 'Gaji',
    description: 'Gaji pokok bulanan dibandingkan dengan upah minimum cabang.',
  },
]

/** Langkah tanpa Gaji untuk yang tidak boleh mengisi gaji (HR Admin): langkah 4 tidak dirender. */
export function stepsFor(includeSalary: boolean): readonly FormStep[] {
  return includeSalary ? ALL_STEPS : ALL_STEPS.filter((step) => step.id !== 'gaji')
}

/**
 * Mode tambah: langkah Gaji hanya untuk Super Admin (`employees.manage` + `employees.salary.manage`).
 * HR Admin menyimpan karyawan tanpa gaji; Payroll Admin mengisi gaji di K02.
 */
export function createIncludesSalary(me: Me): boolean {
  return me.roles.includes('super_admin')
}

/** `employees.manage`: Super Admin dan HR Admin (sama dengan tombol Tambah karyawan di K01). */
export function canCreateEmployee(me: Me): boolean {
  return me.roles.some((role) => role === 'super_admin' || role === 'hr_admin')
}

const PERSONAL_FIELDS: ReadonlySet<string> = new Set([
  'full_name',
  'employee_number',
  'nik',
  'email',
  'phone',
  'birth_place',
  'birth_date',
  'gender',
  'religion',
  'marital_status',
  'address',
])

/** Langkah tempat field (path bertitik) berada, untuk melompat ke error dari server. */
export function stepOfField(path: string): StepId | null {
  const head = path.split('.')[0] ?? ''
  if (PERSONAL_FIELDS.has(head)) return 'pribadi'
  if (head === 'join_date' || head === 'job' || head === 'contract') return 'pekerjaan'
  if (head === 'tax_profile' || head === 'bpjs' || head === 'bank_account') return 'pajak'
  if (head === 'salary') return 'gaji'
  return null
}

/** Batas aman `number` JSON untuk int64 rupiah (tetap bilangan bulat tepat). */
export const MAX_RUPIAH = BigInt(Number.MAX_SAFE_INTEGER)

/** "12500000" → "12.500.000"; hanya angka yang dipertahankan, nol di depan dibuang. */
export function formatRupiahDigits(value: string): string {
  const digits = value.replace(/\D/g, '').replace(/^0+(?=\d)/, '')
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
}
