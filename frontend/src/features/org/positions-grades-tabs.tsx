import { useQuery } from '@tanstack/react-query'
import { Award, BriefcaseBusiness } from 'lucide-react'
import { useState } from 'react'

import { DataTable } from '@/components/data-table/data-table'
import { dataTableColumns } from '@/components/data-table/data-table-features'
import { EmptyState } from '@/components/empty-state'
import { SelectField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { HIDDEN_VALUE } from '@/components/sensitive-value'
import { formatRupiah } from '@/lib/format'

import { type Department, type Grade, orgClient, type Position } from './org-api'
import { deletedToast, deleteTitle, editTitle, savedToast } from './org-format'
import { departmentsQuery, gradesQuery, positionsQuery } from './org-queries'
import { gradeSchema, positionSchema } from './org-schemas'
import { buildTree, flattenTree } from './org-tree'
import { AddButton, DeleteDialog, OrgFormPanel, RowActions, TabToolbar } from './org-ui'
import { type Editing, useEditing } from './use-editing'

interface RowHandlers<T> {
  readonly onEdit: (item: T) => void
  /** Tanpa ini hanya tombol Ubah (mis. Payroll Admin pada grade). */
  readonly onDelete?: (item: T) => void
}

function actionsColumn<T extends { readonly id: string; readonly name: string }>(
  handlers: RowHandlers<T>,
) {
  return dataTableColumns<T>().display({
    id: 'actions',
    header: () => <span className="sr-only">Aksi</span>,
    cell: ({ row }) => (
      <RowActions
        name={row.original.name}
        onEdit={() => {
          handlers.onEdit(row.original)
        }}
        {...(handlers.onDelete
          ? {
              onDelete: () => {
                handlers.onDelete?.(row.original)
              },
            }
          : {})}
      />
    ),
  })
}

// ---------------------------------------------------------------------------------------------
// Jabatan

interface PositionRow extends Position {
  readonly department_name: string
}

const positionCol = dataTableColumns<PositionRow>()
const POSITION_COLUMNS = [
  positionCol.accessor('name', {
    header: 'Jabatan',
    cell: ({ getValue }) => <span className="font-semibold">{getValue()}</span>,
  }),
  positionCol.accessor('department_name', { header: 'Departemen' }),
]

/** Tab Jabatan: daftar referensi tenant; jabatan milik satu departemen atau lintas departemen. */
export function PositionsTab({ canManage }: { readonly canManage: boolean }) {
  const positions = useQuery(positionsQuery)
  const departments = useQuery(departmentsQuery)
  const panel = useEditing<Position>()
  const [deleting, setDeleting] = useState<Position | null>(null)
  const [manageColumns] = useState(() => [
    ...POSITION_COLUMNS,
    actionsColumn<PositionRow>({ onEdit: panel.edit, onDelete: setDeleting }),
  ])

  const departmentNames = new Map((departments.data ?? []).map((d) => [d.id, d.name]))
  const rows = positions.data?.map((position) => ({
    ...position,
    department_name:
      position.department_id === null
        ? 'Lintas departemen'
        : (departmentNames.get(position.department_id) ?? '—'),
  }))

  return (
    <div className="flex flex-col gap-4">
      <TabToolbar
        summary={rows ? `${rows.length} jabatan` : null}
        action={canManage ? <AddButton onClick={panel.create}>Tambah jabatan</AddButton> : null}
      />
      <DataTable
        label="Daftar jabatan"
        columns={canManage ? manageColumns : POSITION_COLUMNS}
        data={departments.isPending ? undefined : rows}
        getRowId={(position) => position.id}
        loading={positions.isPending || departments.isPending}
        error={positions.error ?? departments.error}
        onRetry={() => {
          void positions.refetch()
          void departments.refetch()
        }}
        emptyState={
          <EmptyState
            icon={BriefcaseBusiness}
            title="Belum ada jabatan"
            description={
              canManage
                ? 'Tambahkan jabatan per departemen, contoh: Staf Keuangan.'
                : 'Jabatan belum diatur oleh HR.'
            }
            action={canManage ? <AddButton onClick={panel.create}>Tambah jabatan</AddButton> : null}
          />
        }
      />
      {panel.editing ? (
        <PositionPanel
          key={panel.editing.mode === 'edit' ? panel.editing.item.id : 'new'}
          editing={panel.editing}
          departments={departments.data ?? []}
          onClose={panel.close}
        />
      ) : null}
      <DeleteDialog
        target={deleting}
        onClose={() => {
          setDeleting(null)
        }}
        title={(position) => deleteTitle('Jabatan', position.name)}
        description="Jabatan hilang dari daftar dan tidak bisa dipilih untuk karyawan baru. Jabatan yang masih dipakai karyawan aktif tidak bisa dihapus."
        confirmLabel="Hapus jabatan"
        onDelete={(position) => orgClient.positions.remove(position.id)}
        deletedMessage={(position) => deletedToast('Jabatan', position.name)}
      />
    </div>
  )
}

function PositionPanel({
  editing,
  departments,
  onClose,
}: {
  readonly editing: Editing<Position>
  readonly departments: readonly Department[]
  readonly onClose: () => void
}) {
  const item = editing.mode === 'edit' ? editing.item : null
  const form = useAppForm(positionSchema, {
    name: item?.name ?? '',
    department_id: item?.department_id ?? '',
  })
  const options = flattenTree(
    buildTree(
      departments,
      (d) => d.id,
      (d) => d.parent_id,
      (a, b) => a.name.localeCompare(b.name, 'id'),
    ),
  ).map(({ item: department, depth }) => ({
    value: department.id,
    label: `${'— '.repeat(depth)}${department.name}`,
  }))

  return (
    <OrgFormPanel
      open
      onClose={onClose}
      title={item ? editTitle('Jabatan', item.name) : 'Tambah jabatan'}
      submitLabel={item ? 'Simpan jabatan' : 'Tambah jabatan'}
      form={form}
      onSave={(values) =>
        item ? orgClient.positions.update(item.id, values) : orgClient.positions.create(values)
      }
      savedMessage={(values) => savedToast('Jabatan', values.name)}
    >
      <TextField name="name" label="Nama jabatan" hint="Contoh: Staf Keuangan" required />
      <SelectField
        name="department_id"
        label="Departemen"
        placeholder="Lintas departemen"
        options={options}
        hint="Pilih Lintas departemen untuk jabatan yang dipakai di beberapa departemen"
      />
    </OrgFormPanel>
  )
}

// ---------------------------------------------------------------------------------------------
// Grade

function formatRange(grade: Grade): string {
  // Peran tanpa employees.salary.view: nominal tidak dikirim server.
  if (grade.salary_range_hidden) return HIDDEN_VALUE
  const { salary_min: min, salary_max: max } = grade
  if (min !== null && max !== null) return `${formatRupiah(min)} – ${formatRupiah(max)}`
  if (min !== null) return `Mulai ${formatRupiah(min)}`
  if (max !== null) return `Sampai ${formatRupiah(max)}`
  return '—'
}

const gradeCol = dataTableColumns<Grade>()
const GRADE_COLUMNS = [
  gradeCol.accessor('name', {
    header: 'Grade',
    cell: ({ getValue }) => <span className="font-semibold">{getValue()}</span>,
  }),
  gradeCol.display({
    id: 'range',
    header: 'Rentang gaji pokok',
    meta: { align: 'end' },
    cell: ({ row }) =>
      row.original.salary_range_hidden ? (
        <span>
          <span aria-hidden="true">{HIDDEN_VALUE}</span>
          <span className="sr-only">Disembunyikan</span>
        </span>
      ) : (
        <span className="tabular-nums">{formatRange(row.original)}</span>
      ),
  }),
]

/**
 * Tab Grade: daftar referensi tenant dengan rentang gaji pokok. Pemegang izin gaji (Super Admin,
 * Payroll Admin) melihat dan mengubah rentangnya; `organization.manage` (Super Admin, HR Admin)
 * menambah, mengganti nama, dan menghapus grade. HR Admin tidak pernah melihat atau mengirim
 * rentang gaji; Payroll Admin hanya mengubah rentang.
 */
export function GradesTab({
  canManage,
  canManageSalary,
}: {
  readonly canManage: boolean
  readonly canManageSalary: boolean
}) {
  const query = useQuery(gradesQuery)
  const panel = useEditing<Grade>()
  const [deleting, setDeleting] = useState<Grade | null>(null)
  const [manageColumns] = useState(() => [
    ...GRADE_COLUMNS,
    actionsColumn<Grade>({ onEdit: panel.edit, onDelete: setDeleting }),
  ])
  const [salaryColumns] = useState(() => [
    ...GRADE_COLUMNS,
    actionsColumn<Grade>({ onEdit: panel.edit }),
  ])
  let columns = GRADE_COLUMNS
  if (canManage) columns = manageColumns
  else if (canManageSalary) columns = salaryColumns

  return (
    <div className="flex flex-col gap-4">
      <TabToolbar
        summary={query.data ? `${query.data.length} grade` : null}
        action={canManage ? <AddButton onClick={panel.create}>Tambah grade</AddButton> : null}
      />
      <DataTable
        label="Daftar grade"
        columns={columns}
        data={query.data}
        getRowId={(grade) => grade.id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => void query.refetch()}
        emptyState={
          <EmptyState
            icon={Award}
            title="Belum ada grade"
            description={
              canManage
                ? 'Tambahkan grade untuk pengelompokan jabatan, contoh: G3.'
                : 'Grade belum diatur oleh HR.'
            }
            action={canManage ? <AddButton onClick={panel.create}>Tambah grade</AddButton> : null}
          />
        }
      />
      {panel.editing ? (
        <GradePanel
          key={panel.editing.mode === 'edit' ? panel.editing.item.id : 'new'}
          editing={panel.editing}
          canManage={canManage}
          canManageSalary={canManageSalary}
          onClose={panel.close}
        />
      ) : null}
      <DeleteDialog
        target={deleting}
        onClose={() => {
          setDeleting(null)
        }}
        title={(grade) => deleteTitle('Grade', grade.name)}
        description="Grade hilang dari daftar dan tidak bisa dipilih untuk karyawan baru. Grade yang masih dipakai karyawan aktif tidak bisa dihapus."
        confirmLabel="Hapus grade"
        onDelete={(grade) => orgClient.grades.remove(grade.id)}
        deletedMessage={(grade) => deletedToast('Grade', grade.name)}
      />
    </div>
  )
}

const rupiahInput = (value: number | null) =>
  value === null ? '' : String(value).replace(/\B(?=(\d{3})+(?!\d))/g, '.')

function GradePanel({
  editing,
  canManage,
  canManageSalary,
  onClose,
}: {
  readonly editing: Editing<Grade>
  readonly canManage: boolean
  readonly canManageSalary: boolean
  readonly onClose: () => void
}) {
  const item = editing.mode === 'edit' ? editing.item : null
  const form = useAppForm(gradeSchema, {
    name: item?.name ?? '',
    salary_min: rupiahInput(item?.salary_min ?? null),
    salary_max: rupiahInput(item?.salary_max ?? null),
  })

  return (
    <OrgFormPanel
      open
      onClose={onClose}
      title={item ? editTitle('Grade', item.name) : 'Tambah grade'}
      submitLabel={item ? 'Simpan grade' : 'Tambah grade'}
      form={form}
      onSave={(values) => {
        // Tanpa employees.salary.manage nominal tidak dikirim sama sekali (server menjawab 403);
        // tanpa organization.manage nama tidak dikirim (Payroll Admin hanya mengubah rentang).
        const salary = canManageSalary
          ? { salary_min: values.salary_min, salary_max: values.salary_max }
          : {}
        if (!item) return orgClient.grades.create({ name: values.name, ...salary })
        return orgClient.grades.update(
          item.id,
          canManage ? { name: values.name, ...salary } : salary,
        )
      }}
      savedMessage={(values) => savedToast('Grade', values.name)}
    >
      {canManage ? (
        <TextField name="name" label="Nama grade" hint="Contoh: G3" required />
      ) : (
        <div className="flex flex-col gap-1">
          <span className="text-label text-ink">Nama grade</span>
          <span className="text-body text-ink">{item?.name}</span>
          <span className="text-caption text-ink-muted">Nama grade diubah oleh HR Admin.</span>
        </div>
      )}
      {canManageSalary ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            name="salary_min"
            label="Gaji pokok minimum (Rp)"
            inputMode="numeric"
            hint="Contoh: 8.000.000"
          />
          <TextField
            name="salary_max"
            label="Gaji pokok maksimum (Rp)"
            inputMode="numeric"
            hint="Contoh: 12.000.000"
          />
        </div>
      ) : (
        <p className="text-caption text-ink-muted">
          Rentang gaji pokok diisi oleh Payroll Admin atau Super Admin.
        </p>
      )}
    </OrgFormPanel>
  )
}
