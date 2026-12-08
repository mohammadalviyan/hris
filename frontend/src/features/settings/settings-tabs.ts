/**
 * Bagian halaman Pengaturan, disimpan di URL (`/pengaturan?tab=hari-libur&tahun=2027`) agar bisa
 * dibagikan dan bertahan saat dimuat ulang. Bagian yang tidak boleh dibuka peran pengguna tidak
 * tampil; nilai `tab` yang tidak dikenal atau tidak boleh diabaikan (bagian pertama).
 */
import type { Me } from '@/features/access/menu'
import { canEditCompanyProfile } from '@/features/org/org-access'

export const SETTINGS_TABS = ['profil', 'jadwal-kerja', 'kehadiran-cabang', 'hari-libur'] as const

export type SettingsTab = (typeof SETTINGS_TABS)[number]

export const SETTINGS_TAB_LABELS: Readonly<Record<SettingsTab, string>> = {
  profil: 'Profil perusahaan',
  'jadwal-kerja': 'Jadwal kerja',
  'kehadiran-cabang': 'Kehadiran cabang',
  'hari-libur': 'Hari libur',
}

export interface SettingsSearch {
  readonly tab?: SettingsTab | undefined
  /** Tahun kalender di bagian Hari libur; bawaan tahun berjalan. */
  readonly tahun?: number | undefined
}

const MIN_YEAR = 2000
const MAX_YEAR = 2100

export function validateSettingsSearch(search: Record<string, unknown>): SettingsSearch {
  const year = Number(search.tahun)
  return {
    tab: SETTINGS_TABS.find((tab) => tab === search.tab),
    tahun: Number.isInteger(year) && year >= MIN_YEAR && year <= MAX_YEAR ? year : undefined,
  }
}

/**
 * `settings.attendance_leave` (S02 kebijakan kehadiran, S03 hari libur): Super Admin dan HR Admin
 * (`backend/internal/rbac/matrix.go`). `GET /auth/me` tidak mengirim daftar izin, jadi diturunkan
 * dari peran; server tetap menolak dengan 403.
 */
export function canManageAttendanceSettings(me: Me): boolean {
  return me.roles.some((role) => role === 'super_admin' || role === 'hr_admin')
}

/** Bagian yang boleh dibuka pengguna, dalam urutan tampil. */
export function settingsTabsFor(me: Me): readonly SettingsTab[] {
  const attendance = canManageAttendanceSettings(me)
  return SETTINGS_TABS.filter((tab) => (tab === 'profil' ? canEditCompanyProfile(me) : attendance))
}
