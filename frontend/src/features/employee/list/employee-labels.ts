import type { StatusTone } from '@/components/status-badge'

import type { ContractType, EmployeeStatus, SalaryStatus } from './employee-list-search'

/** Status kerja (`docs/09-ui-spec.md#k01-daftar-karyawan`: PKWTT/PKWT/Probation). */
export const CONTRACT_TYPE_LABELS: Readonly<Record<ContractType, string>> = {
  pkwtt: 'PKWTT',
  pkwt: 'PKWT',
  probation: 'Probation',
}

export const EMPLOYEE_STATUS_LABELS: Readonly<Record<EmployeeStatus, string>> = {
  active: 'Aktif',
  inactive: 'Nonaktif',
}

export const EMPLOYEE_STATUS_TONES: Readonly<Record<EmployeeStatus, StatusTone>> = {
  active: 'hijau',
  inactive: 'abu',
}

export const SALARY_STATUS_LABELS: Readonly<Record<SalaryStatus, string>> = {
  missing: 'Gaji belum diatur',
  set: 'Gaji sudah diatur',
}
