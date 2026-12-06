/**
 * Hak akses halaman Organisasi di frontend. `GET /auth/me` tidak mengirim daftar izin, jadi
 * izin diturunkan dari peran mengikuti matriks `backend/internal/rbac/matrix.go`
 * (`docs/06-modules.md#rbac`, keputusan #18). Server tetap menolak dengan 403; frontend hanya
 * menyembunyikan tab dan tombol yang tidak bisa dipakai.
 */
import type { Me, RoleCode } from '@/features/access/menu'

/** `organization.view`: struktur (entitas, cabang) dalam scope, plus departemen/jabatan/grade. */
const VIEW_ROLES: ReadonlySet<RoleCode> = new Set(['super_admin', 'hr_admin', 'payroll_admin'])
/** `organization.manage`: tambah, ubah, hapus struktur. */
const MANAGE_ROLES: ReadonlySet<RoleCode> = new Set(['super_admin', 'hr_admin'])
const SALARY_ROLES: ReadonlySet<RoleCode> = new Set(['super_admin', 'payroll_admin'])

export interface OrgAccess {
  /** Tab Entitas, Cabang, Departemen, Jabatan, Grade. Tanpa ini hanya bagan yang tampil. */
  readonly canViewStructure: boolean
  /** `organization.manage`: ubah struktur, tambah/ubah/hapus cabang dan daftar referensi. */
  readonly canManage: boolean
  /** Tambah entitas butuh `settings.company` (Super Admin), menunggu keputusan pemilik produk. */
  readonly canCreateEntity: boolean
  /** `employees.salary.manage`: mengisi rentang gaji grade (Super Admin, Payroll Admin). */
  readonly canManageSalary: boolean
}

export function orgAccess(me: Me): OrgAccess {
  return {
    canViewStructure: me.roles.some((role) => VIEW_ROLES.has(role)),
    canManage: me.roles.some((role) => MANAGE_ROLES.has(role)),
    canCreateEntity: me.roles.includes('super_admin'),
    canManageSalary: me.roles.some((role) => SALARY_ROLES.has(role)),
  }
}

/** `settings.company` (S01 profil perusahaan): hanya Super Admin. */
export function canEditCompanyProfile(me: Me): boolean {
  return me.roles.includes('super_admin')
}
