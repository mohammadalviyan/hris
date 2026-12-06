/** Data contoh untuk test K02 (bentuk sama dengan respons API `schema.gen.ts`). */
import type {
  EmployeeAccess,
  EmployeeBankAccount,
  EmployeeContract,
  EmployeeDetail,
  EmployeeDocument,
  EmployeeJob,
  EmployeeSalary,
  MinWageCheck,
} from './employee-api'

export const EMPLOYEE_ID = '0193a5d2-0000-7000-8000-0000000000b1'
export const BANK_ACCOUNT_ID = '0193a5d2-0000-7000-8000-0000000000c1'
export const DOCUMENT_ID = '0193a5d2-0000-7000-8000-0000000000d1'
export const CONTRACT_ID = '0193a5d2-0000-7000-8000-0000000000f1'

/** `access` per bentuk peran, seperti diisi server (keputusan #19 dan #20). */
export const ACCESS = {
  superAdmin: {
    edit: true,
    reveal_identity: true,
    view_documents: true,
    view_salary: true,
    manage_salary: true,
  },
  hrAdmin: {
    edit: true,
    reveal_identity: true,
    view_documents: true,
    view_salary: false,
    manage_salary: false,
  },
  payrollAdmin: {
    edit: false,
    reveal_identity: false,
    view_documents: false,
    view_salary: true,
    manage_salary: true,
  },
  manager: {
    edit: false,
    reveal_identity: false,
    view_documents: false,
    view_salary: false,
    manage_salary: false,
  },
} as const satisfies Record<string, EmployeeAccess>

const org = (id: string, name: string) => ({ id: `0193a5d2-0000-7000-8000-${id}`, name })

export const currentJob: EmployeeJob = {
  id: '0193a5d2-0000-7000-8000-0000000000e1',
  effective_from: '2024-03-01',
  entity: org('00000000e001', 'PT Nusantara Teknologi'),
  branch: org('00000000b001', 'Kantor Pusat Jakarta'),
  department: org('00000000d001', 'Keuangan'),
  position: org('00000000a001', 'Staf Keuangan'),
  grade: org('00000000a101', 'G3'),
  manager: {
    id: '0193a5d2-0000-7000-8000-0000000000a9',
    full_name: 'Theresia Simanjuntak',
    employee_number: '00007',
  },
  work_pattern: '5_day',
  is_current: true,
  created_at: '2024-02-20T09:00:00+07:00',
}

export const futureJob: EmployeeJob = {
  ...currentJob,
  id: '0193a5d2-0000-7000-8000-0000000000e2',
  effective_from: '2099-01-01',
  position: org('00000000a002', 'Senior Staf Keuangan'),
  branch: org('00000000b002', 'Cabang Bandung'),
  is_current: false,
}

export const currentContract: EmployeeContract = {
  id: CONTRACT_ID,
  type: 'pkwt',
  start_date: '2025-01-01',
  end_date: '2026-12-31',
  extension_of_id: null,
  has_document: true,
  days_remaining: 25,
  is_current: true,
  created_at: '2024-12-20T09:00:00+07:00',
}

export function detail(
  access: EmployeeAccess,
  overrides: Partial<EmployeeDetail> = {},
): EmployeeDetail {
  return {
    id: EMPLOYEE_ID,
    employee_number: '00042',
    full_name: 'Rizky Pratama',
    nik_masked: '3174********0012',
    birth_place: 'Jakarta',
    birth_date: '1990-03-12',
    gender: 'male',
    religion: 'islam',
    marital_status: 'married',
    email: 'rizky.pratama@nusantara.co.id',
    phone: '081234567890',
    address: 'Jl. Merdeka No. 1, Jakarta Pusat',
    photo_url: null,
    join_date: '2024-03-01',
    status: 'active',
    end_date: null,
    end_reason: null,
    current_job: currentJob,
    current_contract: currentContract,
    salary_status: access.view_salary ? 'set' : null,
    missing_fields: [],
    warnings: [],
    access,
    created_at: '2024-02-20T09:00:00+07:00',
    updated_at: '2026-12-01T09:00:00+07:00',
    ...overrides,
  }
}

export const bankAccount: EmployeeBankAccount = {
  id: BANK_ACCOUNT_ID,
  bank_code: '014',
  account_number_masked: '******7890',
  account_name: 'Rizky Pratama',
  is_primary: true,
  created_at: '2024-03-01T09:00:00+07:00',
}

export const ktp: EmployeeDocument = {
  id: DOCUMENT_ID,
  type: 'ktp',
  file_name: 'ktp-rizky.pdf',
  content_type: 'application/pdf',
  size_bytes: 840_000,
  expires_at: null,
  created_at: '2026-11-02T10:00:00+07:00',
}

export const unavailableMinWage: MinWageCheck = {
  status: 'unavailable',
  region_code: '3171',
  region_name: 'Kota Jakarta Pusat',
  amount: null,
  effective_from: null,
  detail: 'Upah minimum Kota Jakarta Pusat 2027 belum tersedia; pemeriksaan dilewati.',
}

export const knownMinWage: MinWageCheck = {
  status: 'ok',
  region_code: '3171',
  region_name: 'Kota Jakarta Pusat',
  amount: 5_396_761,
  effective_from: '2026-01-01',
  detail: 'Gaji pokok tidak di bawah upah minimum Kota Jakarta Pusat.',
}

export function salary(overrides: Partial<EmployeeSalary> = {}): EmployeeSalary {
  return {
    current: {
      id: '0193a5d2-0000-7000-8000-000000005a01',
      effective_from: '2024-03-01',
      base_salary: 12_500_000,
      below_min_wage_reason: null,
      is_current: true,
      created_at: '2024-02-20T09:00:00+07:00',
    },
    history: [
      {
        id: '0193a5d2-0000-7000-8000-000000005a01',
        effective_from: '2024-03-01',
        base_salary: 12_500_000,
        below_min_wage_reason: null,
        is_current: true,
        created_at: '2024-02-20T09:00:00+07:00',
      },
    ],
    min_wage: knownMinWage,
    ...overrides,
  }
}
