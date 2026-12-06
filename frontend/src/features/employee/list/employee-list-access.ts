/**
 * Hak akses K01 di frontend. `GET /auth/me` tidak mengirim daftar izin, jadi izin diturunkan dari
 * peran mengikuti matriks `backend/internal/rbac/matrix.go` (`docs/06-modules.md#rbac`). Server
 * tetap membatasi baris (jangkauan) dan menolak dengan 403; frontend hanya menyembunyikan filter,
 * kolom, dan tombol yang tidak berlaku.
 */
import type { Me, RoleCode } from '@/features/access/menu'

/** `employees.manage`: tambah dan impor karyawan. */
const MANAGE_ROLES: ReadonlySet<RoleCode> = new Set(['super_admin', 'hr_admin'])
/** `employees.salary.view`: filter dan kolom status gaji. */
const SALARY_ROLES: ReadonlySet<RoleCode> = new Set(['super_admin', 'payroll_admin'])
/**
 * Peran admin yang datanya lintas cabang (`organization.view`, pemilih entitas/cabang). Atasan
 * melihat tim langsung saja, jadi tidak mendapat filter entitas, cabang, dan departemen.
 */
const ORG_FILTER_ROLES: ReadonlySet<RoleCode> = new Set([
  'super_admin',
  'hr_admin',
  'payroll_admin',
])

export interface EmployeeListAccess {
  /** Tombol Tambah karyawan dan Impor (Super Admin, HR Admin). */
  readonly canCreate: boolean
  /** Filter "Gaji belum diatur" dan kolom Gaji (Super Admin, Payroll Admin). */
  readonly canViewSalary: boolean
  /** Filter entitas, cabang, departemen. */
  readonly canFilterOrg: boolean
  /** Hanya Atasan: daftar berisi tim langsung saja. */
  readonly teamOnly: boolean
}

export function employeeListAccess(me: Me): EmployeeListAccess {
  const canFilterOrg = me.roles.some((role) => ORG_FILTER_ROLES.has(role))
  return {
    canCreate: me.roles.some((role) => MANAGE_ROLES.has(role)),
    canViewSalary: me.roles.some((role) => SALARY_ROLES.has(role)),
    canFilterOrg,
    teamOnly: !canFilterOrg && me.is_manager,
  }
}
