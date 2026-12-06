import { useSuspenseQuery } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import { Tabs } from 'radix-ui'

import { PageHeader } from '@/components/page-header'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useScopeMissing } from '@/features/access/use-access'
import { meQueryOptions } from '@/features/auth/session'
import { cn } from '@/lib/utils'

import { BranchesTab } from './branches-tab'
import { DepartmentsTab } from './departments-tab'
import { EntitiesTab } from './entities-tab'
import { orgAccess } from './org-access'
import { OrgChart } from './org-chart'
import { ORG_TAB_LABELS, ORG_TABS, type OrgTab } from './org-tabs'
import { GradesTab, PositionsTab } from './positions-grades-tabs'

const route = getRouteApi('/app/organisasi')

/**
 * O01 Struktur organisasi. Admin (`organization.view`) melihat tab struktur dan bagan; Atasan
 * dan Karyawan hanya bagan sesuai jangkauannya (keputusan #18). Tab aktif disimpan di URL.
 */
export function OrganizationPage() {
  const me = useSuspenseQuery(meQueryOptions).data
  const scopeMissing = useScopeMissing()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  if (!me) return null
  const access = orgAccess(me)
  const chart = <OrgChart currentEmployeeId={me.user.employee_id} />

  if (!access.canViewStructure) {
    return (
      <>
        <PageHeader
          title="Organisasi"
          description="Atasan, rekan dengan atasan yang sama, dan bawahan langsung Anda."
        />
        <section
          aria-label="Bagan organisasi"
          className="rounded-lg border border-line bg-surface shadow-card"
        >
          {chart}
        </section>
      </>
    )
  }

  const tab: OrgTab = ('tab' in search ? search.tab : undefined) ?? 'entitas'
  const panels: Record<OrgTab, React.ReactNode> = {
    entitas: scopeMissing ? (
      <ScopeNotSetNotice />
    ) : (
      <EntitiesTab canManage={access.canManage} canCreate={access.canCreateEntity} />
    ),
    cabang: scopeMissing ? <ScopeNotSetNotice /> : <BranchesTab canManage={access.canManage} />,
    departemen: <DepartmentsTab canManage={access.canManage} />,
    jabatan: <PositionsTab canManage={access.canManage} />,
    grade: <GradesTab canManage={access.canManage} canManageSalary={access.canManageSalary} />,
    bagan: <div className="rounded-lg border border-line bg-surface shadow-card">{chart}</div>,
  }

  return (
    <>
      <PageHeader
        title="Organisasi"
        description={
          access.canManage
            ? 'Kelola entitas, cabang, departemen, jabatan, dan grade, serta lihat bagan organisasi.'
            : 'Struktur dan bagan organisasi dalam lingkup data Anda.'
        }
      />
      <Tabs.Root
        value={tab}
        onValueChange={(value) => {
          void navigate({ search: { tab: value as OrgTab }, replace: true })
        }}
        className="flex flex-col gap-4"
      >
        <Tabs.List
          aria-label="Bagian organisasi"
          className="flex flex-wrap gap-x-1 border-b border-line"
        >
          {ORG_TABS.map((value) => (
            <Tabs.Trigger
              key={value}
              value={value}
              className={cn(
                '-mb-px shrink-0 cursor-pointer border-b-2 border-transparent px-3 py-2.5 text-sm font-semibold whitespace-nowrap text-ink-muted hover:text-ink',
                'data-[state=active]:border-brand-600 data-[state=active]:text-brand-700',
              )}
            >
              {ORG_TAB_LABELS[value]}
            </Tabs.Trigger>
          ))}
        </Tabs.List>
        {ORG_TABS.map((value) => (
          <Tabs.Content key={value} value={value} className="outline-none">
            {value === tab ? panels[value] : null}
          </Tabs.Content>
        ))}
      </Tabs.Root>
    </>
  )
}
