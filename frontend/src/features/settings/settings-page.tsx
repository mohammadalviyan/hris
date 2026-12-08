import { useSuspenseQuery } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import { Construction } from 'lucide-react'
import { Tabs } from 'radix-ui'
import type { ReactNode } from 'react'

import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { meQueryOptions } from '@/features/auth/session'
import { cn } from '@/lib/utils'

import { BranchAttendanceTab } from './attendance/branch-attendance-tab'
import { WorkSchedulesTab } from './attendance/work-schedules-tab'
import { CompanyProfile } from './company-profile'
import { currentYear } from './holidays/holiday-list'
import { HolidaysTab } from './holidays/holidays-tab'
import { SETTINGS_TAB_LABELS, type SettingsTab, settingsTabsFor } from './settings-tabs'

const route = getRouteApi('/app/pengaturan')

/**
 * Pengaturan, per bagian di tab (`/pengaturan?tab=jadwal-kerja`). S01 Profil perusahaan untuk
 * Super Admin; S02 Jadwal kerja dan Kehadiran cabang serta S03 Hari libur untuk pemegang
 * `settings.attendance_leave` (Super Admin, HR Admin). Peran lain dengan menu Pengaturan (Payroll
 * Admin, komponen gaji) melihat "sedang disiapkan" sampai bagiannya dibangun.
 */
export function SettingsPage() {
  const me = useSuspenseQuery(meQueryOptions).data
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const tabs = me ? settingsTabsFor(me) : []

  if (tabs.length === 0) {
    return (
      <>
        <PageHeader title="Pengaturan" />
        <div className="rounded-lg border border-line bg-surface shadow-card">
          <EmptyState
            icon={Construction}
            title="Pengaturan untuk peran Anda sedang disiapkan"
            description="Komponen gaji serta pengguna dan peran hadir di rilis berikutnya."
          />
        </div>
      </>
    )
  }

  const requested = 'tab' in search ? search.tab : undefined
  const tab: SettingsTab = tabs.find((value) => value === requested) ?? tabs[0] ?? 'profil'
  const year = ('tahun' in search ? search.tahun : undefined) ?? currentYear()
  const panels: Record<SettingsTab, ReactNode> = {
    profil: <CompanyProfile />,
    'jadwal-kerja': <WorkSchedulesTab />,
    'kehadiran-cabang': <BranchAttendanceTab />,
    'hari-libur': (
      <HolidaysTab
        year={year}
        onYearChange={(next) => {
          void navigate({ search: { tab: 'hari-libur', tahun: next }, replace: true })
        }}
      />
    ),
  }

  return (
    <>
      <PageHeader
        title="Pengaturan"
        description="Profil perusahaan, jadwal kerja, aturan kehadiran cabang, dan hari libur."
      />
      <Tabs.Root
        value={tab}
        onValueChange={(value) => {
          void navigate({ search: { tab: value as SettingsTab }, replace: true })
        }}
        className="flex flex-col gap-4"
      >
        <Tabs.List
          aria-label="Bagian pengaturan"
          className="flex flex-wrap gap-x-1 border-b border-line"
        >
          {tabs.map((value) => (
            <Tabs.Trigger
              key={value}
              value={value}
              className={cn(
                '-mb-px shrink-0 cursor-pointer border-b-2 border-transparent px-3 py-2.5 text-sm font-semibold whitespace-nowrap text-ink-muted hover:text-ink',
                'data-[state=active]:border-brand-600 data-[state=active]:text-brand-700',
              )}
            >
              {SETTINGS_TAB_LABELS[value]}
            </Tabs.Trigger>
          ))}
        </Tabs.List>
        {tabs.map((value) => (
          <Tabs.Content key={value} value={value} className="outline-none">
            {value === tab ? panels[value] : null}
          </Tabs.Content>
        ))}
      </Tabs.Root>
    </>
  )
}
