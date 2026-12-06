import { type DataTableColumn, dataTableColumns } from '@/components/data-table/data-table-features'
import { StatusBadge } from '@/components/status-badge'
import { formatDate } from '@/lib/format'

import {
  CONTRACT_TYPE_LABELS,
  EMPLOYEE_STATUS_LABELS,
  EMPLOYEE_STATUS_TONES,
  SALARY_STATUS_LABELS,
} from './employee-labels'
import type { EmployeeListItem } from './employee-list-query'
import { EmployeeAvatar } from './employee-avatar'
import { PathLink } from './path-link'

const col = dataTableColumns<EmployeeListItem>()
const EMPTY = '—'

/** Path detail K02 (route dibuat HRIS-010). */
export function employeePath(id: string): `/${string}` {
  return `/karyawan/${encodeURIComponent(id)}`
}

/**
 * Kolom K01: foto + nama + jabatan, No. karyawan, Departemen, Cabang, Status kerja, Tanggal
 * masuk, Status. Id kolom sama dengan nilai `sort` API. Kolom Gaji (status, tanpa nominal) hanya
 * untuk peran yang boleh melihat gaji.
 */
export function employeeColumns(withSalary: boolean): DataTableColumn<EmployeeListItem>[] {
  const columns: DataTableColumn<EmployeeListItem>[] = [
    col.accessor('full_name', {
      header: 'Nama',
      meta: { cellClassName: 'min-w-56' },
      cell: ({ row }) => {
        const employee = row.original
        return (
          <div className="flex items-center gap-3">
            <EmployeeAvatar name={employee.full_name} photoUrl={employee.photo_url} />
            <div className="flex min-w-0 flex-col">
              <PathLink
                href={employeePath(employee.id)}
                className="font-semibold text-ink underline-offset-2 hover:text-brand-600 hover:underline"
              >
                {employee.full_name}
              </PathLink>
              <span className="text-caption text-ink-muted">
                {employee.position?.name ?? 'Jabatan belum diatur'}
              </span>
            </div>
          </div>
        )
      },
    }),
    col.accessor('employee_number', { header: 'No. karyawan' }),
    col.accessor((row) => row.department?.name ?? null, {
      id: 'department',
      header: 'Departemen',
      cell: ({ getValue }) => getValue<string | null>() ?? EMPTY,
    }),
    col.accessor((row) => row.branch?.name ?? null, {
      id: 'branch',
      header: 'Cabang',
      cell: ({ getValue }) => getValue<string | null>() ?? EMPTY,
    }),
    col.accessor('contract_type', {
      header: 'Status kerja',
      cell: ({ row }) =>
        row.original.contract_type ? CONTRACT_TYPE_LABELS[row.original.contract_type] : EMPTY,
    }),
    col.accessor('join_date', {
      header: 'Tanggal masuk',
      cell: ({ row }) => formatDate(row.original.join_date),
    }),
    col.accessor('status', {
      header: 'Status',
      cell: ({ row }) => (
        <StatusBadge tone={EMPLOYEE_STATUS_TONES[row.original.status]}>
          {EMPLOYEE_STATUS_LABELS[row.original.status]}
        </StatusBadge>
      ),
    }),
  ]
  if (withSalary) {
    columns.push(
      col.accessor('salary_status', {
        header: 'Gaji',
        enableSorting: false,
        cell: ({ row }) => {
          const status = row.original.salary_status
          if (status === null) return EMPTY
          return status === 'missing' ? (
            <StatusBadge tone="kuning">{SALARY_STATUS_LABELS.missing}</StatusBadge>
          ) : (
            <span className="text-ink-muted">Sudah diatur</span>
          )
        },
      }),
    )
  }
  return columns
}
