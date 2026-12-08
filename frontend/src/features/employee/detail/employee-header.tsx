import { useQueryClient } from '@tanstack/react-query'
import { ChevronDown, Printer, UserX } from 'lucide-react'
import { useState } from 'react'
import { z } from 'zod'

import { Banner } from '@/components/banner'
import { TextareaField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { StatusBadge } from '@/components/status-badge'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { formatDate } from '@/lib/format'

import { EditEmployeeButton } from '../form/employee-follow-up'
import { employeeClient, type EmployeeDetail, type EmployeeWarning } from './employee-api'
import {
  CONTRACT_TYPE_LABELS,
  initials,
  joinIndonesian,
  MISSING_FIELD_LABELS,
  todayIso,
} from './employee-labels'
import { invalidateEmployee } from './employee-queries'
import { FormPanel } from './form-panel'

/**
 * Header K02: foto, nama, jabatan, departemen, cabang, status, tombol Ubah (form K03, HRIS-011),
 * dan menu Lainnya (Nonaktifkan, Cetak).
 */
export function EmployeeHeader({ employee }: { readonly employee: EmployeeDetail }) {
  const job = employee.current_job
  const placement = [job?.position?.name, job?.department?.name, job?.branch.name].filter(
    (part): part is string => Boolean(part),
  )
  const contract = employee.current_contract

  return (
    <div className="flex flex-wrap items-start justify-between gap-4">
      <div className="flex min-w-0 flex-[1_1_280px] items-start gap-4">
        <Avatar name={employee.full_name} photoUrl={employee.photo_url} />
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-title-1 break-words text-ink">{employee.full_name}</h1>
          <p className="text-body break-words text-ink-muted">
            {placement.length > 0 ? placement.join(' · ') : 'Jabatan belum berlaku'}
          </p>
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <span className="text-table text-ink-muted">
              No. karyawan{' '}
              <span className="font-semibold text-ink">{employee.employee_number}</span>
            </span>
            {employee.status === 'active' ? (
              <StatusBadge tone="hijau">Aktif</StatusBadge>
            ) : (
              <StatusBadge tone="abu">
                {employee.end_date ? `Nonaktif sejak ${formatDate(employee.end_date)}` : 'Nonaktif'}
              </StatusBadge>
            )}
            {contract ? (
              <StatusBadge tone="biru">{CONTRACT_TYPE_LABELS[contract.type]}</StatusBadge>
            ) : null}
          </div>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <EditEmployeeButton employee={employee} />
        <MoreMenu employee={employee} />
      </div>
    </div>
  )
}

function Avatar({ name, photoUrl }: { readonly name: string; readonly photoUrl: string | null }) {
  if (photoUrl) {
    // Nama tampil di sebelahnya, jadi foto dekoratif bagi pembaca layar.
    return <img src={photoUrl} alt="" className="size-16 shrink-0 rounded-full object-cover" />
  }
  return (
    <span
      aria-hidden="true"
      className="flex size-16 shrink-0 items-center justify-center rounded-full bg-brand-50 text-title-2 text-brand-700"
    >
      {initials(name)}
    </span>
  )
}

function MoreMenu({ employee }: { readonly employee: EmployeeDetail }) {
  const [deactivating, setDeactivating] = useState(false)
  const canDeactivate = employee.access.edit && employee.status === 'active'

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="outline">
            Lainnya
            <ChevronDown aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-56">
          {canDeactivate ? (
            <DropdownMenuItem
              onSelect={() => {
                setDeactivating(true)
              }}
            >
              <UserX aria-hidden="true" />
              Nonaktifkan karyawan
            </DropdownMenuItem>
          ) : null}
          <DropdownMenuItem
            onSelect={() => {
              window.print()
            }}
          >
            <Printer aria-hidden="true" />
            Cetak halaman
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {canDeactivate ? (
        <DeactivatePanel
          employee={employee}
          open={deactivating}
          onClose={() => {
            setDeactivating(false)
          }}
        />
      ) : null}
    </>
  )
}

const deactivateSchema = z
  .object({
    end_date: z.string().min(1, 'Isi tanggal berhenti.'),
    end_reason: z.string().trim().max(500),
  })
  .transform((values) => ({
    end_date: values.end_date,
    end_reason: values.end_reason === '' ? undefined : values.end_reason,
  }))

function DeactivatePanel({
  employee,
  open,
  onClose,
}: {
  readonly employee: EmployeeDetail
  readonly open: boolean
  readonly onClose: () => void
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const form = useAppForm(deactivateSchema, { end_date: todayIso(), end_reason: '' })

  return (
    <FormPanel
      open={open}
      onClose={() => {
        form.reset()
        onClose()
      }}
      title={`Nonaktifkan ${employee.full_name}?`}
      description="Status karyawan menjadi nonaktif sejak tanggal berhenti. Data dan riwayatnya tetap tersimpan."
      submitLabel="Nonaktifkan karyawan"
      form={form}
      onSave={async (values) => {
        await employeeClient.deactivate(employee.id, values)
        await invalidateEmployee(queryClient, employee.id)
        toast.show({ message: `${employee.full_name} dinonaktifkan`, tone: 'success' })
        onClose()
      }}
    >
      <TextField
        name="end_date"
        label="Tanggal berhenti"
        type="date"
        required
        hint={`Tidak boleh sebelum tanggal masuk (${formatDate(employee.join_date)}).`}
      />
      <TextareaField name="end_reason" label="Alasan berhenti" hint="Contoh: Mengundurkan diri" />
    </FormPanel>
  )
}

const WARNING_TITLES: Partial<Record<string, string>> = {
  contract_ending_soon: 'Kontrak segera berakhir',
  pkwt_total_exceeded: 'Total PKWT lebih dari 5 tahun',
  salary_missing: 'Gaji belum diatur',
  face_not_enrolled: 'Wajah belum didaftarkan',
}

/**
 * Peringatan di header K02 dari `warnings` dan `missing_fields`. Kode tanpa judul di
 * `WARNING_TITLES` (termasuk kode baru dari API) tetap tampil dengan pesan dari API.
 */
export function HeaderWarnings({
  employee,
  onOpenSalary,
}: {
  readonly employee: EmployeeDetail
  readonly onOpenSalary: () => void
}) {
  const missing = employee.missing_fields.map((field) => MISSING_FIELD_LABELS[field])
  if (employee.warnings.length === 0 && missing.length === 0) return null

  return (
    <div aria-label="Peringatan" role="group" className="flex flex-col gap-2">
      {employee.warnings.map((warning) => (
        <WarningBanner
          key={`${warning.code}-${warning.contract_id ?? ''}`}
          warning={warning}
          action={
            warning.code === 'salary_missing' && employee.access.view_salary ? (
              <Button size="sm" variant="outline" onClick={onOpenSalary}>
                Atur gaji
              </Button>
            ) : undefined
          }
        />
      ))}
      {missing.length > 0 ? (
        <Banner tone="warning" title="Data wajib belum lengkap">
          Lengkapi {joinIndonesian(missing)}.
        </Banner>
      ) : null}
    </div>
  )
}

function WarningBanner({
  warning,
  action,
}: {
  readonly warning: EmployeeWarning
  readonly action?: React.ReactNode
}) {
  const title = WARNING_TITLES[warning.code]
  return (
    <Banner tone="warning" {...(title ? { title } : {})} {...(action ? { action } : {})}>
      {warning.message}
    </Banner>
  )
}
