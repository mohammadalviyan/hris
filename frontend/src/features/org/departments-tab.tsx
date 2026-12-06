import { useQuery } from '@tanstack/react-query'
import { FolderTree, Plus } from 'lucide-react'
import { useState } from 'react'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { SelectField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { LoadingRegion, SkeletonText } from '@/components/skeleton'
import { Button } from '@/components/ui/button'

import { type Department, orgClient } from './org-api'
import { deletedToast, deleteTitle, editTitle, savedToast } from './org-format'
import { departmentsQuery } from './org-queries'
import { departmentSchema } from './org-schemas'
import { buildTree, flattenTree, type TreeNode } from './org-tree'
import { AddButton, DeleteDialog, OrgFormPanel, RowActions, TabToolbar } from './org-ui'

type PanelState =
  | { readonly mode: 'create'; readonly parentId: string | null }
  | { readonly mode: 'edit'; readonly item: Department }

const departmentTree = (departments: readonly Department[]) =>
  buildTree(
    departments,
    (department) => department.id,
    (department) => department.parent_id,
    (a, b) => a.name.localeCompare(b.name, 'id'),
  )

/** Tab Departemen: daftar referensi tenant, bertingkat (induk → subdepartemen). */
export function DepartmentsTab({ canManage }: { readonly canManage: boolean }) {
  const query = useQuery(departmentsQuery)
  const [panel, setPanel] = useState<PanelState | null>(null)
  const [deleting, setDeleting] = useState<Department | null>(null)
  const create = () => {
    setPanel({ mode: 'create', parentId: null })
  }

  let body
  if (query.isPending) {
    body = (
      <LoadingRegion label="Memuat departemen" className="p-4">
        <SkeletonText lines={6} />
      </LoadingRegion>
    )
  } else if (query.isError) {
    body = <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  } else if (query.data.length === 0) {
    body = (
      <EmptyState
        icon={FolderTree}
        title="Belum ada departemen"
        description={
          canManage
            ? 'Tambahkan departemen teratas dulu, lalu subdepartemen di bawahnya.'
            : 'Departemen belum diatur oleh HR.'
        }
        action={canManage ? <AddButton onClick={create}>Tambah departemen</AddButton> : null}
      />
    )
  } else {
    body = (
      <DepartmentList
        nodes={departmentTree(query.data)}
        level={1}
        {...(canManage
          ? {
              actions: {
                onAddChild: (parent: Department) => {
                  setPanel({ mode: 'create', parentId: parent.id })
                },
                onEdit: (item: Department) => {
                  setPanel({ mode: 'edit', item })
                },
                onDelete: setDeleting,
              },
            }
          : {})}
      />
    )
  }

  return (
    <div className="flex flex-col gap-4">
      <TabToolbar
        summary={query.data ? `${query.data.length} departemen` : null}
        action={canManage ? <AddButton onClick={create}>Tambah departemen</AddButton> : null}
      />
      <div className="rounded-lg border border-line bg-surface shadow-card">{body}</div>
      {panel ? (
        <DepartmentPanel
          key={panel.mode === 'edit' ? panel.item.id : `new-${panel.parentId ?? 'root'}`}
          state={panel}
          departments={query.data ?? []}
          onClose={() => {
            setPanel(null)
          }}
        />
      ) : null}
      <DeleteDialog
        target={deleting}
        onClose={() => {
          setDeleting(null)
        }}
        title={(department) => deleteTitle('Departemen', department.name)}
        description="Departemen hilang dari daftar. Departemen yang masih punya karyawan aktif atau subdepartemen tidak bisa dihapus."
        confirmLabel="Hapus departemen"
        onDelete={(department) => orgClient.departments.remove(department.id)}
        deletedMessage={(department) => deletedToast('Departemen', department.name)}
      />
    </div>
  )
}

interface TreeActions {
  readonly onAddChild: (parent: Department) => void
  readonly onEdit: (item: Department) => void
  readonly onDelete: (item: Department) => void
}

/**
 * Pohon departemen sebagai daftar bersarang (`ul` di dalam `li`): pembaca layar menyebut
 * tingkat dan jumlah butir tanpa pola ARIA tree yang butuh navigasi panah.
 */
function DepartmentList({
  nodes,
  level,
  actions,
}: {
  readonly nodes: readonly TreeNode<Department>[]
  readonly level: number
  readonly actions?: TreeActions
}) {
  return (
    <ul
      className={level === 1 ? 'divide-y divide-line' : 'border-l border-line pl-4'}
      aria-label={level === 1 ? 'Struktur departemen' : undefined}
    >
      {nodes.map(({ item, children }) => (
        <li key={item.id} className={level === 1 ? 'px-4 py-2' : 'pt-2'}>
          <div className="flex flex-wrap items-center justify-between gap-2 py-1">
            <div className="flex min-w-0 flex-col">
              <span className="font-semibold text-ink">{item.name}</span>
              <span className="text-caption text-ink-muted">
                {item.cost_center ? `Pusat biaya ${item.cost_center}` : 'Tanpa pusat biaya'}
                {children.length > 0 ? ` · ${children.length} subdepartemen` : ''}
              </span>
            </div>
            {actions ? (
              <RowActions
                name={item.name}
                onEdit={() => {
                  actions.onEdit(item)
                }}
                onDelete={() => {
                  actions.onDelete(item)
                }}
              >
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={`Tambah subdepartemen di ${item.name}`}
                  onClick={() => {
                    actions.onAddChild(item)
                  }}
                >
                  <Plus aria-hidden="true" />
                  Subdepartemen
                </Button>
              </RowActions>
            ) : null}
          </div>
          {children.length > 0 ? (
            <DepartmentList nodes={children} level={level + 1} {...(actions ? { actions } : {})} />
          ) : null}
        </li>
      ))}
    </ul>
  )
}

/** Pilihan induk: semua departemen kecuali dirinya dan turunannya (mencegah lingkaran). */
function parentOptions(departments: readonly Department[], self: Department | null) {
  const excluded = new Set<string>()
  if (self) {
    excluded.add(self.id)
    let grew = true
    while (grew) {
      grew = false
      for (const department of departments) {
        if (
          department.parent_id !== null &&
          excluded.has(department.parent_id) &&
          !excluded.has(department.id)
        ) {
          excluded.add(department.id)
          grew = true
        }
      }
    }
  }
  return flattenTree(departmentTree(departments))
    .filter(({ item }) => !excluded.has(item.id))
    .map(({ item, depth }) => ({ value: item.id, label: `${'— '.repeat(depth)}${item.name}` }))
}

function DepartmentPanel({
  state,
  departments,
  onClose,
}: {
  readonly state: PanelState
  readonly departments: readonly Department[]
  readonly onClose: () => void
}) {
  const item = state.mode === 'edit' ? state.item : null
  const parentId = state.mode === 'edit' ? state.item.parent_id : state.parentId
  const parentName = departments.find((department) => department.id === parentId)?.name
  const form = useAppForm(departmentSchema, {
    name: item?.name ?? '',
    parent_id: parentId ?? '',
    cost_center: item?.cost_center ?? '',
  })

  let title = 'Tambah departemen'
  if (item) title = editTitle('Departemen', item.name)
  else if (parentName) title = `Tambah subdepartemen di ${parentName}`

  return (
    <OrgFormPanel
      open
      onClose={onClose}
      title={title}
      submitLabel={item ? 'Simpan departemen' : 'Tambah departemen'}
      form={form}
      onSave={(values) =>
        item ? orgClient.departments.update(item.id, values) : orgClient.departments.create(values)
      }
      savedMessage={(values) => savedToast('Departemen', values.name)}
    >
      <TextField name="name" label="Nama departemen" hint="Contoh: Keuangan" required />
      <SelectField
        name="parent_id"
        label="Induk"
        placeholder="Tanpa induk (tingkat teratas)"
        options={parentOptions(departments, item)}
      />
      <TextField name="cost_center" label="Pusat biaya" hint="Kode akuntansi, contoh: CC-410" />
    </OrgFormPanel>
  )
}
