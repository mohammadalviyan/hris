import type { EmployeeAccess } from './employee-api'

/** Tab K02, disimpan di URL (`/karyawan/{id}?tab=gaji`) agar bisa dibagikan. */
export const EMPLOYEE_TABS = [
  'ringkasan',
  'pribadi',
  'pekerjaan',
  'kontrak',
  'keluarga-pajak',
  'bpjs-rekening',
  'gaji',
  'dokumen',
  'riwayat',
] as const

export type EmployeeTab = (typeof EMPLOYEE_TABS)[number]

export const EMPLOYEE_TAB_LABELS: Readonly<Record<EmployeeTab, string>> = {
  ringkasan: 'Ringkasan',
  pribadi: 'Data pribadi',
  pekerjaan: 'Pekerjaan',
  kontrak: 'Kontrak',
  'keluarga-pajak': 'Keluarga & pajak',
  'bpjs-rekening': 'BPJS & rekening',
  gaji: 'Gaji',
  dokumen: 'Dokumen',
  riwayat: 'Riwayat perubahan',
}

export interface EmployeeDetailSearch {
  readonly tab?: EmployeeTab | undefined
}

/** Tab tidak dikenal diabaikan (Ringkasan). */
export function validateEmployeeDetailSearch(
  search: Record<string, unknown>,
): EmployeeDetailSearch {
  return { tab: EMPLOYEE_TABS.find((tab) => tab === search.tab) }
}

/**
 * Tab yang boleh tampil menurut `access` dari API (keputusan #19 dan #20), bukan nama peran:
 * Gaji hanya Super Admin dan Payroll Admin, Dokumen hanya Super Admin dan HR Admin.
 */
export function visibleTabs(access: EmployeeAccess): readonly EmployeeTab[] {
  return EMPLOYEE_TABS.filter((tab) => {
    if (tab === 'gaji') return access.view_salary
    if (tab === 'dokumen') return access.view_documents
    return true
  })
}

/** Tab dari URL bila boleh tampil; tab tersembunyi (mis. tautan `?tab=gaji` ke HR Admin) → Ringkasan. */
export function resolveTab(
  requested: EmployeeTab | undefined,
  tabs: readonly EmployeeTab[],
): EmployeeTab {
  return requested && tabs.includes(requested) ? requested : 'ringkasan'
}
