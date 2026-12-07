/**
 * K03 Tambah / ubah karyawan (HRIS-011): `/karyawan/baru` (`?draf=<id>` melanjutkan draf) dan
 * `/karyawan/{id}/ubah` (`?langkah=3`). Halaman memuat data pendukung lalu menyerahkan isian ke
 * `EmployeeForm`; form baru dibuat ulang hanya bila draf yang dibuka berganti.
 */
import { useQuery } from '@tanstack/react-query'
import { getRouteApi, Link } from '@tanstack/react-router'
import { ArrowLeft, UserSearch } from 'lucide-react'
import { useMemo, useState } from 'react'

import { ApiError } from '@/api/client'
import { Banner } from '@/components/banner'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PageHeader } from '@/components/page-header'
import { LoadingRegion, Skeleton, SkeletonText } from '@/components/skeleton'
import { Button } from '@/components/ui/button'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useScopeMissing } from '@/features/access/use-access'
import {
  branchesQuery,
  departmentsQuery,
  entitiesQuery,
  gradesQuery,
  minWageRegionsQuery,
  positionsQuery,
} from '@/features/org/org-queries'

import {
  bankAccountsQuery,
  bpjsQuery,
  employeeDetailQuery,
  salaryQuery,
  taxProfileQuery,
} from '../detail/employee-queries'
import { draftQuery } from './draft-adapter'
import { DraftsButton } from './drafts-panel'
import { EmployeeForm } from './employee-form'
import { editValues, withUnsavedSections } from './employee-form-prefill'
import type { OrgLists } from './employee-form-steps'
import {
  createIncludesSalary,
  emptyEmployeeValues,
  mergeEmployeeValues,
  stepsFor,
} from './employee-form-values'
import { getFollowUp } from './follow-up-store'

const createRoute = getRouteApi('/app/karyawan/baru')
const editRoute = getRouteApi('/app/karyawan/$employeeId/ubah')

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** Daftar organisasi untuk pilihan langkah Pekerjaan, plus wilayah upah minimum untuk Gaji. */
function useOrgLists(includeSalary: boolean) {
  const queries = [
    useQuery(entitiesQuery),
    useQuery(branchesQuery),
    useQuery(departmentsQuery),
    useQuery(positionsQuery),
    useQuery(gradesQuery),
  ] as const
  const regions = useQuery({ ...minWageRegionsQuery, enabled: includeSalary })
  const [entities, branches, departments, positions, grades] = queries
  const all = [...queries, ...(includeSalary ? [regions] : [])]
  const org: OrgLists | null =
    entities.data && branches.data && departments.data && positions.data && grades.data
      ? {
          entities: entities.data,
          branches: branches.data,
          departments: departments.data,
          positions: positions.data,
          grades: grades.data,
        }
      : null
  return {
    org,
    regions: regions.data ?? [],
    pending: all.some((query) => query.isPending),
    error: all.find((query) => query.error)?.error ?? null,
    fetching: all.some((query) => query.isFetching),
    retry: () => {
      for (const query of all) if (query.error) void query.refetch()
    },
  }
}

export function EmployeeCreatePage() {
  const me = createRoute.useRouteContext({ select: (context) => context.user })
  const search = createRoute.useSearch()
  const navigate = createRoute.useNavigate()
  const scopeMissing = useScopeMissing()
  const includeSalary = createIncludesSalary(me)
  const lists = useOrgLists(includeSalary)

  // Draf yang dimuat saat form dibuat (`load`) dipisah dari draf yang sedang ditulis form
  // (`current`): menyimpan draf mengubah URL tanpa memuat ulang form.
  const [session, setSession] = useState(() => ({
    key: `baru-0-${search.draf ?? ''}`,
    count: 0,
    load: search.draf,
    current: search.draf,
  }))
  if (search.draf !== session.current) {
    const count = session.count + 1
    setSession({
      key: `baru-${String(count)}-${search.draf ?? ''}`,
      count,
      load: search.draf,
      current: search.draf,
    })
  }
  const draft = useQuery({
    ...draftQuery(session.load ?? ''),
    enabled: session.load !== undefined,
    throwOnError: false,
  })

  const header = (
    <>
      <BackLink />
      <PageHeader
        title="Tambah karyawan"
        description={
          includeSalary
            ? 'Empat langkah: data pribadi, pekerjaan & kontrak, pajak, BPJS & rekening, lalu gaji.'
            : 'Tiga langkah: data pribadi, pekerjaan & kontrak, lalu pajak, BPJS & rekening. Gaji diisi oleh Payroll Admin.'
        }
        actions={<DraftsButton currentDraftId={session.current} />}
      />
    </>
  )

  if (scopeMissing) {
    return (
      <div className="flex min-w-0 flex-col gap-4">
        {header}
        <ScopeNotSetNotice />
      </div>
    )
  }

  let body
  if (lists.error) {
    body = (
      <ErrorCard
        error={lists.error}
        title="Data organisasi belum dapat dimuat"
        retrying={lists.fetching}
        onRetry={lists.retry}
      />
    )
  } else if (session.load !== undefined && draft.error) {
    body = (
      <Banner
        tone="error"
        title="Draf tidak dapat dibuka"
        action={
          <Button
            variant="outline"
            size="sm"
            onClick={() => void navigate({ search: {}, replace: true })}
          >
            Mulai form kosong
          </Button>
        }
      >
        {draft.error instanceof ApiError && draft.error.status === 404
          ? 'Draf tidak ditemukan atau sudah dihapus. Buka draf lain dari Draf tersimpan.'
          : 'Draf belum dapat dimuat. Coba lagi beberapa saat lagi.'}
      </Banner>
    )
  } else if (lists.pending || !lists.org || (session.load !== undefined && draft.isPending)) {
    body = <FormSkeleton />
  } else {
    const loaded = session.load !== undefined ? draft.data : undefined
    body = (
      <EmployeeForm
        key={session.key}
        mode="create"
        includeSalary={includeSalary}
        initialValues={
          loaded ? mergeEmployeeValues(emptyEmployeeValues(), loaded.values) : emptyEmployeeValues()
        }
        initialStep={loaded?.step}
        org={lists.org}
        minWageRegions={lists.regions}
        draftId={session.load}
        onDraftSaved={(id) => {
          setSession((current) => ({ ...current, current: id }))
          void navigate({ search: { draf: id }, replace: true })
        }}
      />
    )
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      {header}
      {body}
    </div>
  )
}

export function EmployeeEditPage() {
  const { employeeId } = editRoute.useParams()
  const valid = UUID_PATTERN.test(employeeId)
  const detail = useQuery({ ...employeeDetailQuery(employeeId), enabled: valid })
  const access = detail.data?.access
  const canEdit = access?.edit === true
  const includeSalary = canEdit && access.manage_salary
  const tax = useQuery({ ...taxProfileQuery(employeeId), enabled: canEdit })
  const bpjs = useQuery({ ...bpjsQuery(employeeId), enabled: canEdit })
  const bank = useQuery({ ...bankAccountsQuery(employeeId), enabled: canEdit })
  const salary = useQuery({ ...salaryQuery(employeeId), enabled: includeSalary })
  const lists = useOrgLists(includeSalary)

  if (!valid || (detail.error instanceof ApiError && detail.error.status === 404)) {
    return <NotFound />
  }
  if (detail.isPending) {
    return (
      <div className="flex min-w-0 flex-col gap-4">
        <BackLink />
        <FormSkeleton />
      </div>
    )
  }
  if (detail.error) {
    return (
      <div className="flex min-w-0 flex-col gap-4">
        <BackLink />
        <ErrorCard
          error={detail.error}
          title="Data karyawan belum dapat dimuat"
          retrying={detail.isFetching}
          onRetry={() => void detail.refetch()}
        />
      </div>
    )
  }

  const employee = detail.data
  const back = <BackLink employeeId={employee.id} name={employee.full_name} />
  if (!canEdit) {
    return (
      <div className="flex min-w-0 flex-col gap-4">
        {back}
        <div className="rounded-lg border border-line bg-surface shadow-card">
          <EmptyState
            title="Anda tidak bisa mengubah data karyawan ini"
            description="Mengubah data karyawan hanya untuk Super Admin dan HR Admin dalam lingkupnya."
          />
        </div>
      </div>
    )
  }

  const parts = [tax, bpjs, bank, ...(includeSalary ? [salary] : [])]
  const partError = [...parts.map((query) => query.error), lists.error].find(Boolean)
  let body
  if (partError) {
    body = (
      <ErrorCard
        error={partError}
        title="Data karyawan belum dapat dimuat"
        retrying={parts.some((query) => query.isFetching) || lists.fetching}
        onRetry={() => {
          for (const query of parts) if (query.error) void query.refetch()
          lists.retry()
        }}
      />
    )
  } else if (
    !tax.data ||
    !bpjs.data ||
    !bank.data ||
    (includeSalary && !salary.data) ||
    !lists.org
  ) {
    body = <FormSkeleton />
  } else {
    body = (
      <EditForm
        key={employee.id}
        employeeId={employee.id}
        includeSalary={includeSalary}
        org={lists.org}
        regions={lists.regions}
        load={() => ({
          baseline: editValues(employee, tax.data, bpjs.data),
          target: {
            id: employee.id,
            fullName: employee.full_name,
            nikMasked: employee.nik_masked,
            currentContract: employee.current_contract,
            currentTax: tax.data.current,
            bankAccounts: bank.data,
            currentSalary: salary.data?.current ?? null,
          },
        })}
      />
    )
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      {back}
      <PageHeader
        title={`Ubah ${employee.full_name}`}
        description={`No. karyawan ${employee.employee_number}. Data sensitif tidak ditampilkan; isi hanya bila berubah.`}
      />
      {body}
    </div>
  )
}

/**
 * Form ubah dengan nilai awal yang dibaca sekali saat dibuka; data yang dimuat ulang setelah
 * simpan sebagian tidak menimpa isian.
 */
function EditForm({
  employeeId,
  includeSalary,
  org,
  regions,
  load,
}: {
  readonly employeeId: string
  readonly includeSalary: boolean
  readonly org: OrgLists
  readonly regions: Parameters<typeof EmployeeForm>[0]['minWageRegions']
  readonly load: () => {
    baseline: ReturnType<typeof editValues>
    target: NonNullable<Parameters<typeof EmployeeForm>[0]['employee']>
  }
}) {
  const { langkah } = editRoute.useSearch()
  const [loaded] = useState(load)
  const initialValues = useMemo(
    () => withUnsavedSections(loaded.baseline, getFollowUp(employeeId)),
    [loaded, employeeId],
  )
  const steps = stepsFor(includeSalary)
  return (
    <EmployeeForm
      mode="edit"
      includeSalary={includeSalary}
      initialValues={initialValues}
      baseline={loaded.baseline}
      initialStep={langkah === undefined ? undefined : steps[langkah - 1]?.id}
      org={org}
      minWageRegions={regions}
      employee={loaded.target}
    />
  )
}

function BackLink({ employeeId, name }: { readonly employeeId?: string; readonly name?: string }) {
  const className =
    'inline-flex items-center gap-1.5 self-start rounded-sm text-table font-semibold text-brand-600 hover:text-brand-700'
  if (employeeId) {
    return (
      <Link to="/karyawan/$employeeId" params={{ employeeId }} className={className}>
        <ArrowLeft aria-hidden="true" className="size-4" />
        Kembali ke {name ?? 'detail karyawan'}
      </Link>
    )
  }
  return (
    <Link to="/karyawan" className={className}>
      <ArrowLeft aria-hidden="true" className="size-4" />
      Kembali ke daftar karyawan
    </Link>
  )
}

function ErrorCard({
  error,
  title,
  retrying,
  onRetry,
}: {
  readonly error: unknown
  readonly title: string
  readonly retrying: boolean
  readonly onRetry: () => void
}) {
  return (
    <div className="rounded-lg border border-line bg-surface shadow-card">
      <ErrorState error={error} title={title} retrying={retrying} onRetry={onRetry} />
    </div>
  )
}

function NotFound() {
  return (
    <div className="rounded-lg border border-line bg-surface shadow-card">
      <EmptyState
        icon={UserSearch}
        headingLevel={2}
        title="Karyawan tidak ditemukan atau di luar jangkauan Anda"
        description="Tautan mungkin salah, atau karyawan ini berada di luar entitas, cabang, atau tim yang bisa Anda lihat."
        action={
          <Button asChild variant="outline">
            <Link to="/karyawan">Kembali ke daftar karyawan</Link>
          </Button>
        }
      />
    </div>
  )
}

function FormSkeleton() {
  return (
    <LoadingRegion label="Memuat form karyawan" className="flex flex-col gap-4">
      <Skeleton className="h-8 w-full max-w-xl" />
      <div className="rounded-lg border border-line bg-surface p-5 shadow-card">
        <SkeletonText lines={8} />
      </div>
    </LoadingRegion>
  )
}
