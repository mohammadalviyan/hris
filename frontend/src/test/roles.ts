/**
 * Respons `GET /auth/me` per bentuk peran untuk test. Menu disusun seperti `Subject.Menu` di
 * `backend/internal/rbac/matrix.go` (matriks `docs/06-modules.md#rbac`): grup Saya hanya untuk
 * pengguna yang tertaut ke karyawan, Area kerja dalam urutan sidebar.
 */
import type { Me, MenuCode } from '@/features/access/menu'

const ME_MENU: readonly MenuCode[] = [
  'home',
  'clock_in',
  'my_attendance',
  'my_leave',
  'my_payslips',
  'my_profile',
]

export const SUPER_ADMIN_WORK: readonly MenuCode[] = [
  'hr_dashboard',
  'employees',
  'organization',
  'attendance_recap',
  'approvals',
  'payroll',
  'reports',
  'settings',
  'audit_log',
]
export const HR_ADMIN_WORK: readonly MenuCode[] = [
  'hr_dashboard',
  'employees',
  'organization',
  'attendance_recap',
  'approvals',
  'reports',
  'settings',
]
export const PAYROLL_ADMIN_WORK: readonly MenuCode[] = [
  'hr_dashboard',
  'employees',
  'organization',
  'attendance_recap',
  'payroll',
  'reports',
  'settings',
]
export const EMPLOYEE_WORK: readonly MenuCode[] = ['organization']
export const MANAGER_WORK: readonly MenuCode[] = [
  'employees',
  'organization',
  'attendance_recap',
  'approvals',
  'reports',
]

const NO_SCOPE: Me['scope'] = { all: false, entity_ids: [], branch_ids: [], department_ids: [] }
const ENTITY_SCOPE: Me['scope'] = {
  all: false,
  entity_ids: ['0193a5d2-0000-7000-8000-00000000e001'],
  branch_ids: [],
  department_ids: [],
}

interface Shape {
  roles: Me['roles']
  work: readonly MenuCode[]
  isManager?: boolean
  linkedToEmployee?: boolean
  scope?: Me['scope']
}

function meWith({
  roles,
  work,
  isManager = false,
  linkedToEmployee = true,
  scope = NO_SCOPE,
}: Shape): Me {
  return {
    user: {
      id: '0193a5d2-7c1e-7b1a-9a4e-2f1c3d4e5f60',
      email: 'rizky.pratama@nusantara.co.id',
      name: linkedToEmployee ? 'Rizky Pratama' : null,
      employee_id: linkedToEmployee ? '0193a5d2-0000-7000-8000-0000000000a1' : null,
      totp_enabled: true,
    },
    roles,
    is_manager: isManager,
    scope,
    menu: [
      ...(linkedToEmployee ? ME_MENU.map((code) => ({ code, group: 'me' as const })) : []),
      ...work.map((code) => ({ code, group: 'work' as const })),
    ],
  }
}

/** Super Admin pertama dari `hrisctl tenant create`: belum tertaut ke karyawan. */
export const superAdmin = meWith({
  roles: ['super_admin'],
  work: SUPER_ADMIN_WORK,
  linkedToEmployee: false,
  scope: { ...NO_SCOPE, all: true },
})
export const hrAdmin = meWith({
  roles: ['hr_admin', 'employee'],
  work: HR_ADMIN_WORK,
  scope: ENTITY_SCOPE,
})
export const payrollAdmin = meWith({
  roles: ['payroll_admin', 'employee'],
  work: PAYROLL_ADMIN_WORK,
  scope: ENTITY_SCOPE,
})
export const employee = meWith({ roles: ['employee'], work: EMPLOYEE_WORK })
/** Atasan bukan peran tersimpan: karyawan biasa dengan `is_manager`, tanpa lingkup. */
export const manager = meWith({ roles: ['employee'], work: MANAGER_WORK, isManager: true })
export const hrAdminWithoutScope = meWith({ roles: ['hr_admin', 'employee'], work: HR_ADMIN_WORK })
