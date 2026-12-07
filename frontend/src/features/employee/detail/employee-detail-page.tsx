import { useQuery } from '@tanstack/react-query'
import { getRouteApi, Link } from '@tanstack/react-router'
import { ArrowLeft, UserSearch } from 'lucide-react'
import { Tabs } from 'radix-ui'
import type { ReactNode } from 'react'

import { ApiError } from '@/api/client'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingRegion, Skeleton, SkeletonText } from '@/components/skeleton'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { EmployeeFollowUpBanners } from '../form/employee-follow-up'
import { DocumentsTab } from './documents-tab'
import type { EmployeeDetail } from './employee-api'
import { EmployeeHeader, HeaderWarnings } from './employee-header'
import { employeeDetailQuery } from './employee-queries'
import { EMPLOYEE_TAB_LABELS, type EmployeeTab, resolveTab, visibleTabs } from './employee-tabs'
import { HistoryTab } from './history-tab'
import {
  BpjsBankTab,
  ContractTab,
  FamilyTaxTab,
  JobTab,
  PersonalTab,
  SummaryTab,
} from './profile-tabs'
import { SalaryTab } from './salary-tab'

const route = getRouteApi('/app/karyawan/$employeeId')

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/**
 * K02 Detail karyawan. Tab dan tombol mengikuti `access` dari API, bukan nama peran. Karyawan di
 * luar jangkauan dijawab API dengan 404 (tidak dibedakan dari yang tidak ada); 403 dari API
 * ditangani error boundary route sebagai "Tidak punya akses".
 */
export function EmployeeDetailPage() {
  const { employeeId } = route.useParams()
  const valid = UUID_PATTERN.test(employeeId)
  const detail = useQuery({ ...employeeDetailQuery(employeeId), enabled: valid })

  if (!valid || (detail.error instanceof ApiError && detail.error.status === 404)) {
    return <EmployeeNotFound />
  }
  if (detail.isPending) return <DetailSkeleton />
  if (detail.error !== null) {
    return (
      <div className="flex flex-col gap-4">
        <BackLink />
        <div className="rounded-lg border border-line bg-surface shadow-card">
          <ErrorState
            error={detail.error}
            title="Data karyawan belum dapat dimuat"
            retrying={detail.isFetching}
            onRetry={() => void detail.refetch()}
          />
        </div>
      </div>
    )
  }
  return <EmployeeDetailView employee={detail.data} />
}

function EmployeeDetailView({ employee }: { readonly employee: EmployeeDetail }) {
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const tabs = visibleTabs(employee.access)
  const tab = resolveTab(search.tab, tabs)
  const selectTab = (next: EmployeeTab) => {
    void navigate({ search: { tab: next }, replace: true })
  }

  const panels: Record<EmployeeTab, () => ReactNode> = {
    ringkasan: () => <SummaryTab employee={employee} />,
    pribadi: () => <PersonalTab employee={employee} />,
    pekerjaan: () => <JobTab employee={employee} />,
    kontrak: () => <ContractTab employee={employee} />,
    'keluarga-pajak': () => <FamilyTaxTab employee={employee} />,
    'bpjs-rekening': () => <BpjsBankTab employee={employee} />,
    gaji: () => <SalaryTab employee={employee} />,
    dokumen: () => <DocumentsTab employee={employee} />,
    riwayat: () => <HistoryTab employee={employee} />,
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <BackLink />
      <EmployeeHeader employee={employee} />
      <EmployeeFollowUpBanners employeeId={employee.id} />
      <HeaderWarnings
        employee={employee}
        onOpenSalary={() => {
          selectTab('gaji')
        }}
      />
      <Tabs.Root
        value={tab}
        onValueChange={(value) => {
          selectTab(value as EmployeeTab)
        }}
        className="flex min-w-0 flex-col gap-4"
      >
        <Tabs.List
          aria-label="Data karyawan"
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
              {EMPLOYEE_TAB_LABELS[value]}
            </Tabs.Trigger>
          ))}
        </Tabs.List>
        {tabs.map((value) => (
          <Tabs.Content key={value} value={value} className="min-w-0 outline-none">
            {value === tab ? panels[value]() : null}
          </Tabs.Content>
        ))}
      </Tabs.Root>
    </div>
  )
}

function BackLink() {
  return (
    <Link
      to="/karyawan"
      className="inline-flex items-center gap-1.5 self-start rounded-sm text-table font-semibold text-brand-600 hover:text-brand-700"
    >
      <ArrowLeft aria-hidden="true" className="size-4" />
      Kembali ke daftar karyawan
    </Link>
  )
}

function EmployeeNotFound() {
  return (
    <div className="rounded-lg border border-line bg-surface shadow-card">
      <EmptyState
        icon={UserSearch}
        headingLevel={2}
        title="Karyawan tidak ditemukan atau di luar jangkauan Anda"
        description="Tautan mungkin salah, karyawan sudah dihapus, atau karyawan ini berada di luar entitas, cabang, atau tim yang bisa Anda lihat."
        action={
          <Button asChild variant="outline">
            <Link to="/karyawan">Kembali ke daftar karyawan</Link>
          </Button>
        }
      />
    </div>
  )
}

function DetailSkeleton() {
  return (
    <LoadingRegion label="Memuat data karyawan" className="flex flex-col gap-4">
      <Skeleton className="h-4 w-48" />
      <div className="flex items-start gap-4">
        <Skeleton className="size-16 shrink-0 rounded-full" />
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <Skeleton className="h-7 w-64 max-w-full" />
          <Skeleton className="h-4 w-80 max-w-full" />
          <Skeleton className="h-6 w-40" />
        </div>
      </div>
      <Skeleton className="h-10 w-full" />
      <div className="rounded-lg border border-line bg-surface p-5 shadow-card">
        <SkeletonText lines={6} />
      </div>
    </LoadingRegion>
  )
}
