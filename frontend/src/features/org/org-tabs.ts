/** Tab halaman Organisasi, disimpan di URL (`/organisasi?tab=cabang`) agar bisa dibagikan. */
export const ORG_TABS = ['entitas', 'cabang', 'departemen', 'jabatan', 'grade', 'bagan'] as const

export type OrgTab = (typeof ORG_TABS)[number]

export const ORG_TAB_LABELS: Readonly<Record<OrgTab, string>> = {
  entitas: 'Entitas',
  cabang: 'Cabang',
  departemen: 'Departemen',
  jabatan: 'Jabatan',
  grade: 'Grade',
  bagan: 'Bagan organisasi',
}

export interface OrgSearch {
  readonly tab?: OrgTab | undefined
}

/** Tab tidak dikenal diabaikan (tab pertama). */
export function validateOrgSearch(search: Record<string, unknown>): OrgSearch {
  return { tab: ORG_TABS.find((tab) => tab === search.tab) }
}
