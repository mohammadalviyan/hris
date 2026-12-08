import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock } from 'lucide-react'
import { useState } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTable } from '@/components/data-table/data-table'
import { dataTableColumns } from '@/components/data-table/data-table-features'
import { EmptyState } from '@/components/empty-state'
import { TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { useToast } from '@/components/toast-context'
import { AddButton, RowActions } from '@/features/org/org-ui'
import { deleteTitle, editTitle, savedToast, deletedToast } from '@/features/org/org-format'
import { type Editing, useEditing } from '@/features/org/use-editing'

import { SettingsFormPanel, TabIntro } from '../settings-ui'
import {
  attendanceClient,
  invalidateAttendance,
  schedulesQuery,
  type WorkSchedule,
} from './attendance-api'
import { type ScheduleFormInput, SCHEDULE_LIMITS, scheduleSchema } from './attendance-schemas'
import { WeekdaysField } from './choice-fields'
import {
  displayTime,
  formatScheduleSummary,
  formatTolerance,
  formatWorkdays,
  parseTime,
} from './schedule-format'

const col = dataTableColumns<WorkSchedule>()

function usage(count: number): string {
  return count > 0 ? `Dipakai ${count} cabang` : 'Belum dipakai cabang'
}

function columns(handlers: {
  readonly onEdit: (schedule: WorkSchedule) => void
  readonly onDelete: (schedule: WorkSchedule) => void
}) {
  return [
    col.accessor('name', {
      header: 'Jadwal',
      cell: ({ row }) => (
        <span className="flex flex-col">
          <span className="font-semibold">{row.original.name}</span>
          <span className="text-caption text-ink-muted">{usage(row.original.branch_count)}</span>
        </span>
      ),
    }),
    col.accessor('days_of_week', {
      header: 'Hari kerja',
      cell: ({ getValue }) => formatWorkdays(getValue()),
    }),
    col.display({
      id: 'hours',
      header: 'Jam kerja',
      cell: ({ row }) => (
        <span className="whitespace-nowrap tabular-nums">
          {displayTime(row.original.start_time)}–{displayTime(row.original.end_time)}
        </span>
      ),
    }),
    col.accessor('break_minutes', {
      header: 'Istirahat',
      meta: { align: 'end' },
      cell: ({ getValue }) => (getValue() > 0 ? `${getValue()} menit` : 'Tanpa istirahat'),
    }),
    col.accessor('late_tolerance_min', {
      header: 'Toleransi telat',
      meta: { align: 'end' },
      cell: ({ getValue }) => formatTolerance(getValue()),
    }),
    col.display({
      id: 'actions',
      header: () => <span className="sr-only">Aksi</span>,
      cell: ({ row }) => (
        <RowActions
          name={row.original.name}
          onEdit={() => {
            handlers.onEdit(row.original)
          }}
          onDelete={() => {
            handlers.onDelete(row.original)
          }}
        />
      ),
    }),
  ]
}

/** S02 Jadwal kerja: daftar referensi seluruh tenant, dipakai kebijakan kehadiran cabang. */
export function WorkSchedulesTab() {
  const query = useQuery(schedulesQuery)
  const panel = useEditing<WorkSchedule>()
  const [deleting, setDeleting] = useState<WorkSchedule | null>(null)
  const [tableColumns] = useState(() => columns({ onEdit: panel.edit, onDelete: setDeleting }))
  const add = <AddButton onClick={panel.create}>Tambah jadwal</AddButton>

  return (
    <div className="flex flex-col gap-4">
      <TabIntro action={add}>
        Hari dan jam kerja, istirahat, serta toleransi telat. Jam dibaca dalam zona waktu tiap
        cabang yang memakainya.
      </TabIntro>
      <DataTable
        label="Daftar jadwal kerja"
        columns={tableColumns}
        data={query.data}
        getRowId={(schedule) => schedule.id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => void query.refetch()}
        manualSorting={false}
        emptyState={
          <EmptyState
            icon={CalendarClock}
            title="Belum ada jadwal kerja"
            description="Buat jadwal dulu, misalnya Senin–Jumat 08:00–17:00, lalu pilih jadwal itu di Kehadiran cabang."
            action={add}
          />
        }
      />
      {panel.editing ? (
        <SchedulePanel
          key={panel.editing.mode === 'edit' ? panel.editing.item.id : 'new'}
          editing={panel.editing}
          onClose={panel.close}
        />
      ) : null}
      <DeleteScheduleDialog
        target={deleting}
        onClose={() => {
          setDeleting(null)
        }}
      />
    </div>
  )
}

function DeleteScheduleDialog({
  target,
  onClose,
}: {
  readonly target: WorkSchedule | null
  readonly onClose: () => void
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  // Judul tetap tampil selama animasi tutup walau target sudah dikosongkan.
  const [last, setLast] = useState<WorkSchedule | null>(target)
  if (target !== null && target !== last) setLast(target)
  const item = target ?? last

  return (
    <ConfirmDialog
      open={target !== null}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
      title={item ? deleteTitle('Jadwal', item.name) : ''}
      description={
        item && item.branch_count > 0
          ? `Jadwal ini masih dipakai ${item.branch_count} cabang dan tidak bisa dihapus. Ganti jadwal cabang itu di tab Kehadiran cabang lebih dulu.`
          : 'Jadwal hilang dari daftar dan tidak bisa dipilih lagi untuk cabang.'
      }
      confirmLabel="Hapus jadwal"
      onConfirm={async () => {
        if (!item) return
        // Penolakan 409 (masih dipakai, termasuk cabang di luar lingkup) tampil di dialog.
        await attendanceClient.schedules.remove(item.id)
        await invalidateAttendance(queryClient)
        toast.show({ message: deletedToast('Jadwal', item.name), tone: 'success' })
      }}
    />
  )
}

function initialValues(item: WorkSchedule | null): ScheduleFormInput {
  return {
    name: item?.name ?? '',
    days_of_week: item ? [...item.days_of_week] : [1, 2, 3, 4, 5],
    start_time: item ? displayTime(item.start_time) : '08:00',
    end_time: item ? displayTime(item.end_time) : '17:00',
    break_minutes: String(item?.break_minutes ?? 60),
    late_tolerance_min: String(item?.late_tolerance_min ?? 15),
  }
}

function SchedulePanel({
  editing,
  onClose,
}: {
  readonly editing: Editing<WorkSchedule>
  readonly onClose: () => void
}) {
  const item = editing.mode === 'edit' ? editing.item : null
  const form = useAppForm(scheduleSchema, initialValues(item))

  return (
    <SettingsFormPanel
      onClose={onClose}
      title={item ? editTitle('Jadwal', item.name) : 'Tambah jadwal kerja'}
      description={
        item && item.branch_count > 0
          ? `Berlaku untuk ${item.branch_count} cabang mulai perhitungan kehadiran berikutnya. Kehadiran yang sudah tercatat tidak dihitung ulang.`
          : undefined
      }
      submitLabel={item ? 'Simpan jadwal' : 'Tambah jadwal'}
      form={form}
      onSave={(values) =>
        item
          ? attendanceClient.schedules.update(item.id, values)
          : attendanceClient.schedules.create(values)
      }
      invalidate={invalidateAttendance}
      savedMessage={(values) => savedToast('Jadwal', values.name)}
    >
      <TextField
        name="name"
        label="Nama jadwal"
        hint="Contoh: Kantor pusat, Shift pagi"
        maxLength={SCHEDULE_LIMITS.nameMax}
        required
      />
      <WeekdaysField<ScheduleFormInput> name="days_of_week" label="Hari kerja" />
      <div className="grid gap-4 sm:grid-cols-2">
        <TimeField name="start_time" label="Jam masuk" />
        <TimeField name="end_time" label="Jam pulang" />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          name="break_minutes"
          label="Istirahat (menit)"
          inputMode="numeric"
          autoComplete="off"
          required
          hint={`0 sampai ${SCHEDULE_LIMITS.breakMax} menit`}
        />
        <TextField
          name="late_tolerance_min"
          label="Toleransi telat (menit)"
          inputMode="numeric"
          autoComplete="off"
          required
          hint={`Clock-in setelah jam masuk + toleransi dihitung terlambat. 0 sampai ${SCHEDULE_LIMITS.toleranceMax} menit.`}
        />
      </div>
      <ScheduleSummary />
    </SettingsFormPanel>
  )
}

/** Jam 24 jam diketik bebas ("8", "08.00"); dirapikan ke "08:00" saat keluar dari field. */
function TimeField({
  name,
  label,
}: {
  readonly name: 'start_time' | 'end_time'
  readonly label: string
}) {
  const { setValue, getValues } = useFormContext<ScheduleFormInput>()
  return (
    <TextField<ScheduleFormInput>
      name={name}
      label={label}
      inputMode="numeric"
      autoComplete="off"
      required
      hint="Format 24 jam, contoh: 08:00"
      onBlurCapture={() => {
        const parsed = parseTime(getValues(name))
        if (parsed !== null && parsed !== getValues(name)) {
          setValue(name, parsed, { shouldDirty: true })
        }
      }}
    />
  )
}

/** Ringkasan seperti di daftar, diperbarui saat mengisi, agar hasilnya terlihat sebelum simpan. */
function ScheduleSummary() {
  const { control } = useFormContext<ScheduleFormInput>()
  const [days, start, end, rest] = useWatch<
    ScheduleFormInput,
    ['days_of_week', 'start_time', 'end_time', 'break_minutes']
  >({ control, name: ['days_of_week', 'start_time', 'end_time', 'break_minutes'] })
  const startTime = parseTime(start)
  const endTime = parseTime(end)
  const breakMinutes = /^\d+$/.test(rest.trim()) ? Number(rest) : null
  const complete = days.length > 0 && startTime && endTime && breakMinutes !== null
  return (
    <div className="rounded-md bg-surface-page px-3 py-2.5 text-table">
      <span className="text-ink-muted">Ringkasan: </span>
      <span className="text-ink">
        {complete
          ? formatScheduleSummary({
              days_of_week: days,
              start_time: startTime,
              end_time: endTime,
              break_minutes: breakMinutes,
            })
          : 'lengkapi hari, jam, dan istirahat'}
      </span>
    </div>
  )
}
