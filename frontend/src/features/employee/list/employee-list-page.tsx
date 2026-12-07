import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import { FileUp, UserPlus, Users } from 'lucide-react'
import { useMemo, useState } from 'react'

import { Banner } from '@/components/banner'
import { type ActiveFilter, DataTable } from '@/components/data-table/data-table'
import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import type { Me } from '@/features/access/menu'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useScopeMissing } from '@/features/access/use-access'
import { meQueryOptions } from '@/features/auth/session'
import { departmentsQuery } from '@/features/org/org-queries'
import { buildTree, flattenTree } from '@/features/org/org-tree'
import {
  ALL_ENTITIES,
  selectionQuery,
  type WorkContextSelection,
} from '@/features/work-context/work-context'
import { formatNumber } from '@/lib/format'

import { DraftsButton } from '../form/drafts-panel'
import { employeeColumns } from './employee-columns'
import {
  CONTRACT_TYPE_LABELS,
  EMPLOYEE_STATUS_LABELS,
  SALARY_STATUS_LABELS,
} from './employee-labels'
import { type EmployeeListAccess, employeeListAccess } from './employee-list-access'
import {
  type EmployeeListParams,
  employeeListQuery,
  isCursorError,
  PAGE_SIZE,
} from './employee-list-query'
import {
  CONTRACT_TYPES,
  EMPLOYEE_STATUSES,
  type EmployeeListSearch,
  type FilterKey,
  SALARY_STATUSES,
  sortingToSort,
  sortToSorting,
} from './employee-list-search'
import { FilterSelect, SearchBox } from './employee-list-toolbar'
import { PathLink } from './path-link'
import { useKeyedCursor } from './use-keyed-cursor'
import { useListSelection } from './use-list-selection'

const route = getRouteApi('/app/karyawan')

/** Path form K03 (HRIS-011) dan impor K04 (HRIS-012). */
const CREATE_PATH = '/karyawan/baru'
const IMPORT_PATH = '/karyawan/impor'

/**
 * K01 Daftar karyawan (`docs/09-ui-spec.md#k01-daftar-karyawan`). Server membatasi baris sesuai
 * jangkauan (scope admin, tim langsung untuk Atasan); halaman hanya menampilkan filter dan kolom
 * yang berlaku bagi peran pengguna.
 */
export function EmployeeListPage() {
  const me = useSuspenseQuery(meQueryOptions).data
  const scopeMissing = useScopeMissing()
  if (!me) return null
  const access = employeeListAccess(me)
  // Admin tanpa lingkup yang juga atasan tetap melihat tim langsungnya.
  const showList = !scopeMissing || me.is_manager

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <PageHeader
        title="Karyawan"
        description={
          access.teamOnly
            ? 'Anggota tim yang atasan langsungnya Anda.'
            : 'Karyawan dalam lingkup data Anda.'
        }
        actions={access.canCreate && !scopeMissing ? <CreateActions /> : null}
      />
      {scopeMissing ? <ScopeNotSetNotice /> : null}
      {showList ? <EmployeeTable me={me} access={access} /> : null}
    </div>
  )
}

function CreateActions() {
  return (
    <>
      <DraftsButton hideWhenEmpty />
      <Button asChild variant="outline">
        <PathLink href={IMPORT_PATH}>
          <FileUp aria-hidden="true" />
          Impor CSV
        </PathLink>
      </Button>
      <Button asChild>
        <PathLink href={CREATE_PATH}>
          <UserPlus aria-hidden="true" />
          Tambah karyawan
        </PathLink>
      </Button>
    </>
  )
}

function EmployeeTable({ me, access }: { readonly me: Me; readonly access: EmployeeListAccess }) {
  // Tipe search route menurut router adalah gabungan dengan `{}`; semua param opsional.
  const search: EmployeeListSearch = route.useSearch()
  const navigate = route.useNavigate()

  const update = (patch: Partial<Record<keyof EmployeeListSearch, string | undefined>>) => {
    void navigate({
      search: (previous) => ({ ...previous, ...patch }),
      replace: true,
    })
  }

  const workContext = useListSelection(me, search, (next) => {
    update({ entity_id: next.entityId ?? undefined, branch_id: next.branchId ?? undefined })
  })
  const { selection, ready, setSelection, options } = workContext
  const orgFilters = access.canFilterOrg && workContext.enabled

  const departments = useQuery({ ...departmentsQuery, enabled: access.canFilterOrg })
  const departmentOptions = useMemo(
    () =>
      flattenTree(
        buildTree(
          departments.data ?? [],
          (department) => department.id,
          (department) => department.parent_id,
          (a, b) => a.name.localeCompare(b.name, 'id'),
        ),
      ).map(({ item, depth }) => ({
        value: item.id,
        // Spasi tak putus menjorokkan subdepartemen di dalam <select>.
        label: `${'  '.repeat(depth)}${item.name}`,
        name: item.name,
      })),
    [departments.data],
  )

  const base: EmployeeListParams = {
    ...(search.q ? { q: search.q } : {}),
    ...selectionQuery(selection),
    ...(access.canFilterOrg && search.department_id ? { department_id: search.department_id } : {}),
    ...(search.contract_type ? { contract_type: search.contract_type } : {}),
    ...(search.status ? { status: search.status } : {}),
    // Peran tanpa `employees.salary.view` mendapat 403 untuk param ini, jadi tidak dikirim.
    ...(access.canViewSalary && search.salary_status
      ? { salary_status: search.salary_status }
      : {}),
    ...(search.sort ? { sort: search.sort } : {}),
    limit: PAGE_SIZE,
  }
  const pageKey = JSON.stringify(base)
  const paging = useKeyedCursor(pageKey)
  const params = paging.cursor === null ? base : { ...base, cursor: paging.cursor }
  const query = useQuery({ ...employeeListQuery(params), enabled: ready })

  // Cursor ditolak (422 di `cursor`): mulai lagi dari halaman pertama dan beri tahu pengguna.
  const cursorRejected = isCursorError(query.error)
  const [restartedKey, setRestartedKey] = useState<string | null>(null)
  const [handledError, setHandledError] = useState<unknown>(null)
  if (cursorRejected && query.error !== handledError) {
    // Pembaruan state saat render (bukan efek): halaman 1 diminta pada render berikutnya.
    setHandledError(query.error)
    setRestartedKey(pageKey)
    paging.reset()
  }

  const columns = useMemo(() => employeeColumns(access.canViewSalary), [access.canViewSalary])

  const entityOptions = options.entities.filter((entity) => entity.selectable)
  const selectedEntity = options.entities.find((entity) => entity.id === selection.entityId)
  const branchGroups = options.entities
    .filter((entity) => selection.entityId === null || entity.id === selection.entityId)
    .filter((entity) => entity.branches.length > 0)
  const selectedBranch = selectedEntity?.branches.find((branch) => branch.id === selection.branchId)
  const selectedDepartment = departmentOptions.find(
    (option) => option.value === search.department_id,
  )

  const changeSelection = (next: WorkContextSelection) => {
    setSelection(next)
  }

  const filters: ActiveFilter[] = []
  const removeFilter = (key: FilterKey) => () => {
    update({ [key]: undefined })
  }
  if (search.q) {
    filters.push({ id: 'q', label: `Cari: “${search.q}”`, onRemove: removeFilter('q') })
  }
  if (orgFilters && selectedEntity) {
    filters.push({
      id: 'entity_id',
      label: `Entitas: ${selectedEntity.name}`,
      onRemove: () => {
        changeSelection(ALL_ENTITIES)
      },
    })
  }
  if (orgFilters && selectedBranch) {
    filters.push({
      id: 'branch_id',
      label: `Cabang: ${selectedBranch.name}`,
      onRemove: () => {
        changeSelection({ entityId: selection.entityId, branchId: null })
      },
    })
  }
  if (access.canFilterOrg && search.department_id) {
    filters.push({
      id: 'department_id',
      label: `Departemen: ${selectedDepartment?.name ?? 'tidak dikenal'}`,
      onRemove: removeFilter('department_id'),
    })
  }
  if (search.contract_type) {
    filters.push({
      id: 'contract_type',
      label: `Status kerja: ${CONTRACT_TYPE_LABELS[search.contract_type]}`,
      onRemove: removeFilter('contract_type'),
    })
  }
  if (search.status) {
    filters.push({
      id: 'status',
      label: `Status: ${EMPLOYEE_STATUS_LABELS[search.status]}`,
      onRemove: removeFilter('status'),
    })
  }
  if (access.canViewSalary && search.salary_status) {
    filters.push({
      id: 'salary_status',
      label: SALARY_STATUS_LABELS[search.salary_status],
      onRemove: removeFilter('salary_status'),
    })
  }

  const clearFilters = () => {
    void navigate({ search: search.sort ? { sort: search.sort } : {}, replace: true })
    if (orgFilters) changeSelection(ALL_ENTITIES)
  }

  const data = query.data
  const total = data?.total

  const toolbar = (
    <>
      <SearchBox
        value={search.q ?? ''}
        onCommit={(q) => {
          update({ q: q === '' ? undefined : q })
        }}
      />
      {orgFilters ? (
        <>
          <FilterSelect
            label="Entitas"
            value={selectedEntity?.selectable ? selectedEntity.id : ''}
            allLabel="Semua entitas"
            onChange={(value) => {
              changeSelection({ entityId: value === '' ? null : value, branchId: null })
            }}
          >
            {entityOptions.map((entity) => (
              <option key={entity.id} value={entity.id}>
                {entity.name}
              </option>
            ))}
          </FilterSelect>
          <FilterSelect
            label="Cabang"
            value={selection.branchId ?? ''}
            allLabel="Semua cabang"
            onChange={(value) => {
              const branch = options.entities
                .flatMap((entity) => entity.branches)
                .find((candidate) => candidate.id === value)
              changeSelection(
                branch
                  ? { entityId: branch.entityId, branchId: branch.id }
                  : {
                      entityId: selectedEntity?.selectable ? selection.entityId : null,
                      branchId: null,
                    },
              )
            }}
          >
            {branchGroups.map((entity) => (
              <optgroup key={entity.id} label={entity.name}>
                {entity.branches.map((branch) => (
                  <option key={branch.id} value={branch.id}>
                    {branch.name}
                  </option>
                ))}
              </optgroup>
            ))}
          </FilterSelect>
        </>
      ) : null}
      {access.canFilterOrg ? (
        <FilterSelect
          label="Departemen"
          value={search.department_id ?? ''}
          allLabel="Semua departemen"
          onChange={(value) => {
            update({ department_id: value === '' ? undefined : value })
          }}
        >
          {departmentOptions.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </FilterSelect>
      ) : null}
      <FilterSelect
        label="Status kerja"
        value={search.contract_type ?? ''}
        allLabel="Semua status kerja"
        onChange={(value) => {
          update({ contract_type: value === '' ? undefined : value })
        }}
      >
        {CONTRACT_TYPES.map((type) => (
          <option key={type} value={type}>
            {CONTRACT_TYPE_LABELS[type]}
          </option>
        ))}
      </FilterSelect>
      <FilterSelect
        label="Status"
        value={search.status ?? ''}
        allLabel="Semua status"
        onChange={(value) => {
          update({ status: value === '' ? undefined : value })
        }}
      >
        {EMPLOYEE_STATUSES.map((status) => (
          <option key={status} value={status}>
            {EMPLOYEE_STATUS_LABELS[status]}
          </option>
        ))}
      </FilterSelect>
      {access.canViewSalary ? (
        <FilterSelect
          label="Status gaji"
          value={search.salary_status ?? ''}
          allLabel="Semua status gaji"
          onChange={(value) => {
            update({ salary_status: value === '' ? undefined : value })
          }}
        >
          {SALARY_STATUSES.map((status) => (
            <option key={status} value={status}>
              {SALARY_STATUS_LABELS[status]}
            </option>
          ))}
        </FilterSelect>
      ) : null}
      <p aria-live="polite" className="w-full text-caption text-ink-muted lg:ml-auto lg:w-auto">
        {total === undefined ? null : `${formatNumber(total)} karyawan`}
      </p>
    </>
  )

  return (
    <>
      {restartedKey === pageKey ? (
        <Banner
          tone="info"
          onDismiss={() => {
            setRestartedKey(null)
          }}
        >
          Data berubah saat Anda berpindah halaman, jadi daftar ditampilkan lagi dari halaman
          pertama.
        </Banner>
      ) : null}
      <DataTable
        label="Daftar karyawan"
        columns={columns}
        data={data?.items}
        getRowId={(row) => row.id}
        loading={query.isPending}
        fetching={query.isPlaceholderData || (query.isFetching && !query.isPending)}
        error={cursorRejected ? undefined : (query.error ?? undefined)}
        onRetry={() => void query.refetch()}
        toolbar={toolbar}
        filters={filters}
        onClearFilters={clearFilters}
        sorting={sortToSorting(search.sort)}
        onSortingChange={(updater) => {
          const current = sortToSorting(search.sort)
          const next = typeof updater === 'function' ? updater(current) : updater
          update({ sort: sortingToSort(next) })
        }}
        pagination={paging.props(data?.next_cursor ?? null)}
        skeletonRows={8}
        emptyState={<EmployeesEmpty access={access} />}
        noResults={
          <EmptyState
            title="Tidak ada karyawan yang cocok"
            description="Ubah kata kunci atau hapus filter untuk melihat karyawan lain."
            action={
              <Button variant="outline" onClick={clearFilters}>
                Hapus filter
              </Button>
            }
          />
        }
      />
    </>
  )
}

function EmployeesEmpty({ access }: { readonly access: EmployeeListAccess }) {
  if (access.teamOnly) {
    return (
      <EmptyState
        icon={Users}
        title="Belum ada anggota tim"
        description="Karyawan yang atasan langsungnya Anda akan tampil di sini."
      />
    )
  }
  if (!access.canCreate) {
    return (
      <EmptyState
        icon={Users}
        title="Belum ada karyawan"
        description="Belum ada karyawan dalam lingkup data Anda."
      />
    )
  }
  return (
    <EmptyState
      icon={Users}
      title="Belum ada karyawan"
      description="Tambahkan karyawan satu per satu, atau impor banyak karyawan sekaligus dari file CSV."
      action={<CreateActions />}
    />
  )
}
