import { useQuery } from '@tanstack/react-query'
import { Network } from 'lucide-react'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingRegion, Skeleton } from '@/components/skeleton'
import { selectionQuery } from '@/features/work-context/work-context'
import { useWorkContext } from '@/features/work-context/work-context-state'
import { cn } from '@/lib/utils'

import type { OrgChartPerson } from './org-api'
import { orgChartQuery } from './org-queries'
import { buildTree, countTree, type TreeNode } from './org-tree'

/**
 * Bagan organisasi dari relasi atasan (`GET /org-chart`). Server sudah membatasi orangnya
 * menurut jangkauan `organization.chart` (keputusan #18): Super Admin semua, admin scope + tim
 * sendiri, Atasan tim langsung, Karyawan atasan + rekan seatasan + bawahan langsung. Orang yang
 * atasannya di luar jangkauan tampil sebagai puncak.
 */
export function OrgChart({ currentEmployeeId }: { readonly currentEmployeeId: string | null }) {
  const { selection, ready } = useWorkContext()
  const query = useQuery({ ...orgChartQuery(selectionQuery(selection)), enabled: ready })

  if (query.isPending) {
    return (
      <LoadingRegion label="Memuat bagan organisasi" className="flex flex-col gap-3 p-4">
        <Skeleton className="h-14 w-64" />
        <Skeleton className="ml-6 h-14 w-64" />
        <Skeleton className="ml-6 h-14 w-64" />
      </LoadingRegion>
    )
  }
  if (query.isError) {
    return (
      <ErrorState
        error={query.error}
        title="Bagan organisasi belum dapat dimuat"
        onRetry={() => void query.refetch()}
      />
    )
  }
  if (query.data.length === 0) {
    return (
      <EmptyState
        icon={Network}
        title="Bagan organisasi belum tersedia"
        description="Bagan disusun dari atasan di data jabatan karyawan. Bagan tampil setelah data karyawan dan atasannya diisi."
      />
    )
  }

  const tree = buildTree(
    query.data,
    (person) => person.id,
    (person) => person.manager_id,
    (a, b) => a.full_name.localeCompare(b.full_name, 'id'),
  )
  return (
    <div className="flex flex-col gap-3 p-4">
      <p className="text-table text-ink-muted">{countTree(tree)} orang dalam jangkauan Anda</p>
      <PeopleList nodes={tree} level={1} currentEmployeeId={currentEmployeeId} />
    </div>
  )
}

function PeopleList({
  nodes,
  level,
  currentEmployeeId,
}: {
  readonly nodes: readonly TreeNode<OrgChartPerson>[]
  readonly level: number
  readonly currentEmployeeId: string | null
}) {
  return (
    <ul
      aria-label={level === 1 ? 'Bagan organisasi' : undefined}
      className={cn('flex flex-col gap-2', level > 1 && 'mt-2 border-l border-line pl-5')}
    >
      {nodes.map(({ item, children }) => {
        const isSelf = item.id === currentEmployeeId
        return (
          <li key={item.id}>
            <div
              className={cn(
                'inline-flex max-w-full min-w-64 flex-col rounded-md border bg-surface px-3 py-2 shadow-card',
                isSelf ? 'border-brand-600' : 'border-line',
              )}
              {...(isSelf ? { 'aria-current': true } : {})}
            >
              <span className="font-semibold text-ink">
                {item.full_name}
                {isSelf ? <span className="ml-2 text-caption text-brand-600">(Anda)</span> : null}
              </span>
              <span className="text-caption text-ink-muted">
                {[item.position_name, item.department_name, item.branch_name]
                  .filter(Boolean)
                  .join(' · ') || 'Jabatan belum diisi'}
              </span>
              {children.length > 0 ? (
                <span className="text-caption text-ink-muted">
                  {children.length} bawahan langsung
                </span>
              ) : null}
            </div>
            {children.length > 0 ? (
              <PeopleList
                nodes={children}
                level={level + 1}
                currentEmployeeId={currentEmployeeId}
              />
            ) : null}
          </li>
        )
      })}
    </ul>
  )
}
