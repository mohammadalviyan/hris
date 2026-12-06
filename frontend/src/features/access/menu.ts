/**
 * Menu dan hak akses halaman di frontend (HRIS-005).
 *
 * Server menentukan menu yang boleh tampil di `GET /auth/me` (`menu`, berurutan sesuai sidebar)
 * dari matriks RBAC `docs/06-modules.md#rbac` dan tetap menolak endpoint dengan 403. Frontend
 * tidak menyimpan matriks peran sendiri: ia hanya memetakan setiap kode menu ke route-nya
 * (`MENU_ROUTES`) lalu menyembunyikan menu dan menolak route yang kodenya tidak ada di `me.menu`.
 */
import type { components } from '@/api/schema.gen'

export type Me = components['schemas']['Me']
export type MenuCode = components['schemas']['MenuCode']
export type MenuGroup = components['schemas']['MenuItem']['group']
export type RoleCode = components['schemas']['RoleCode']

interface MenuRoute {
  readonly path: `/${string}`
  readonly label: string
}

/**
 * Satu-satunya pemetaan route ↔ kode menu. Route halaman modul dibuat dari tabel ini
 * (`createMenuRoute` di `app/router.tsx`), sidebar memakai `path` dan `label` yang sama.
 * Label mengikuti `docs/07-ui-screens.md#navigasi`.
 *
 * `home` (`/`) adalah halaman awal setelah login dan terbuka untuk semua pengguna yang masuk,
 * termasuk yang belum tertaut ke karyawan (server tidak memberi mereka menu `home`).
 */
export const MENU_ROUTES = {
  home: { path: '/', label: 'Beranda' },
  clock_in: { path: '/clock-in', label: 'Clock-in' },
  my_attendance: { path: '/saya/kehadiran', label: 'Kehadiran saya' },
  my_leave: { path: '/saya/cuti-lembur', label: 'Cuti & lembur saya' },
  my_payslips: { path: '/saya/slip-gaji', label: 'Slip gaji' },
  my_profile: { path: '/saya/profil', label: 'Profil saya' },
  hr_dashboard: { path: '/dashboard-hr', label: 'Dashboard HR' },
  employees: { path: '/karyawan', label: 'Karyawan' },
  organization: { path: '/organisasi', label: 'Organisasi' },
  attendance_recap: { path: '/rekap-kehadiran', label: 'Rekap kehadiran' },
  approvals: { path: '/persetujuan', label: 'Persetujuan' },
  payroll: { path: '/payroll', label: 'Payroll' },
  reports: { path: '/laporan', label: 'Laporan' },
  settings: { path: '/pengaturan', label: 'Pengaturan' },
  audit_log: { path: '/log-audit', label: 'Log audit' },
} as const satisfies Record<MenuCode, MenuRoute>

export type MenuPath = (typeof MENU_ROUTES)[MenuCode]['path']

export const MENU_GROUP_LABELS: Readonly<Record<MenuGroup, string>> = {
  me: 'Saya',
  work: 'Area kerja',
}

function isKnownMenuCode(code: string): code is MenuCode {
  return Object.hasOwn(MENU_ROUTES, code)
}

/** Benar bila menu `code` ada di `me.menu`, yaitu peran pengguna punya akses apa pun ke sana. */
export function hasMenu(me: Me, code: MenuCode): boolean {
  return me.menu.some((item) => item.code === code)
}

export interface NavItem {
  readonly code: MenuCode
  readonly label: string
  readonly to: MenuPath
}

export interface NavGroup {
  readonly group: MenuGroup
  readonly label: string
  readonly items: readonly NavItem[]
}

/**
 * Menu yang boleh tampil, per grup (Saya lalu Area kerja), dalam urutan dari server. Grup tanpa
 * item tidak dikembalikan. Kode yang belum dikenal frontend (server lebih baru) dilewati.
 */
export function navigationFor(me: Me | null): readonly NavGroup[] {
  if (!me) return []
  const groups: NavGroup[] = []
  for (const group of ['me', 'work'] as const) {
    const items = me.menu
      .filter((item) => item.group === group && isKnownMenuCode(item.code))
      .map(({ code }) => ({ code, label: MENU_ROUTES[code].label, to: MENU_ROUTES[code].path }))
    if (items.length > 0) {
      groups.push({ group, label: MENU_GROUP_LABELS[group], items })
    }
  }
  return groups
}

/** Peran yang data area kerjanya dibatasi `user_scopes`. Super Admin selalu semua data. */
const SCOPED_ROLES: ReadonlySet<RoleCode> = new Set(['hr_admin', 'payroll_admin'])

/**
 * Benar bila pengguna punya peran area kerja yang dibatasi lingkup tetapi lingkupnya kosong:
 * menu tetap tampil sesuai peran, isinya kosong dengan pesan "Lingkup data belum diatur"
 * (`docs/06-modules.md#rbac`). Atasan melihat tim langsungnya tanpa perlu lingkup, jadi peran
 * Karyawan dan Atasan saja tidak memicu pesan ini.
 */
export function isScopeMissing(me: Me | null): boolean {
  if (!me || me.roles.includes('super_admin')) return false
  if (!me.roles.some((role) => SCOPED_ROLES.has(role))) return false
  const { all, entity_ids, branch_ids, department_ids } = me.scope
  return !all && entity_ids.length === 0 && branch_ids.length === 0 && department_ids.length === 0
}
