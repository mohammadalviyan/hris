import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { CalendarDays, ChevronLeft, ChevronRight, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { SelectField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { LoadingRegion, SkeletonText } from '@/components/skeleton'
import { StatusBadge } from '@/components/status-badge'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'
import { meQueryOptions } from '@/features/auth/session'
import { deletedToast, deleteTitle, withObjectWord } from '@/features/org/org-format'
import { AddButton } from '@/features/org/org-ui'
import { entitiesQuery } from '@/features/org/org-queries'
import { formatDateWithWeekday, formatLongDate } from '@/lib/format'

import {
  attendanceClient,
  attendanceKeys,
  type Holiday,
  holidaysQuery,
} from '../attendance/attendance-api'
import { type CompanyHolidayInput, companyHolidaySchema } from '../attendance/attendance-schemas'
import { SettingsFormPanel, TabIntro } from '../settings-ui'
import { currentYear, groupByMonth, HOLIDAY_KIND, holidayCounts } from './holiday-list'

/**
 * S03 (sebagian) Hari libur: libur nasional dan cuti bersama dari data platform (hanya baca,
 * dengan dasar hukumnya) digabung dengan libur perusahaan yang dikelola HR, per tahun.
 */
export function HolidaysTab({
  year,
  onYearChange,
}: {
  readonly year: number
  readonly onYearChange: (year: number) => void
}) {
  const me = useSuspenseQuery(meQueryOptions).data
  const isSuperAdmin = me?.roles.includes('super_admin') ?? false
  const query = useQuery(holidaysQuery(year))
  const [adding, setAdding] = useState(false)
  const [deleting, setDeleting] = useState<Holiday | null>(null)
  const thisYear = currentYear()
  const add = (
    <AddButton
      onClick={() => {
        setAdding(true)
      }}
    >
      Tambah libur perusahaan
    </AddButton>
  )

  return (
    <div className="flex flex-col gap-4">
      <TabIntro action={add}>
        Libur nasional dan cuti bersama mengikuti keputusan pemerintah dan tidak bisa diubah.
        Tambahkan libur perusahaan, misalnya ulang tahun perusahaan, untuk semua atau satu entitas.
      </TabIntro>
      <nav aria-label="Pilih tahun" className="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="icon-sm"
          aria-label={`Tahun sebelumnya, ${year - 1}`}
          onClick={() => {
            onYearChange(year - 1)
          }}
        >
          <ChevronLeft aria-hidden="true" />
        </Button>
        <h2 className="min-w-16 text-center text-title-2 text-ink tabular-nums" aria-live="polite">
          {year}
        </h2>
        <Button
          variant="outline"
          size="icon-sm"
          aria-label={`Tahun berikutnya, ${year + 1}`}
          onClick={() => {
            onYearChange(year + 1)
          }}
        >
          <ChevronRight aria-hidden="true" />
        </Button>
        {year === thisYear ? null : (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              onYearChange(thisYear)
            }}
          >
            Kembali ke {thisYear}
          </Button>
        )}
      </nav>
      <HolidayList
        year={year}
        query={query}
        canDelete={(holiday) =>
          holiday.kind === 'company' &&
          holiday.id !== null &&
          (holiday.entity_id !== null || isSuperAdmin)
        }
        onDelete={setDeleting}
        emptyAction={add}
      />
      {adding ? (
        <CompanyHolidayPanel
          year={year}
          allowAllEntities={isSuperAdmin}
          existing={query.data ?? []}
          onClose={() => {
            setAdding(false)
          }}
        />
      ) : null}
      <DeleteHolidayDialog
        target={deleting}
        onClose={() => {
          setDeleting(null)
        }}
      />
    </div>
  )
}

function HolidayList({
  year,
  query,
  canDelete,
  onDelete,
  emptyAction,
}: {
  readonly year: number
  readonly query: ReturnType<typeof useQuery<Holiday[]>>
  readonly canDelete: (holiday: Holiday) => boolean
  readonly onDelete: (holiday: Holiday) => void
  readonly emptyAction: React.ReactNode
}) {
  const shell = 'rounded-lg border border-line bg-surface shadow-card'
  if (query.isPending) {
    return (
      <LoadingRegion label={`Memuat hari libur ${year}`} className={`${shell} p-5`}>
        <SkeletonText lines={6} />
      </LoadingRegion>
    )
  }
  if (query.isError) {
    return (
      <div className={shell}>
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      </div>
    )
  }
  const holidays = query.data
  const counts = holidayCounts(holidays)
  const platformMissing = counts.national === 0 && counts.collective_leave === 0

  if (holidays.length === 0) {
    return (
      <div className={shell}>
        <EmptyState
          icon={CalendarDays}
          title={`Belum ada hari libur ${year}`}
          description="Libur nasional dan cuti bersama tahun ini belum diisi pengelola platform. Libur perusahaan bisa ditambahkan sekarang."
          action={emptyAction}
        />
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-3">
      <p className="text-table text-ink-muted">
        {counts.national} libur nasional · {counts.collective_leave} cuti bersama · {counts.company}{' '}
        libur perusahaan
      </p>
      {platformMissing ? (
        <p
          role="status"
          className="rounded-md border border-status-kuning-line bg-status-kuning-bg px-4 py-3 text-table text-status-kuning-fg"
        >
          Libur nasional dan cuti bersama {year} belum tersedia. Pengelola platform mengisinya
          setelah keputusan pemerintah terbit; sampai itu, hanya libur perusahaan yang dihitung.
        </p>
      ) : null}
      <div className={shell}>
        {groupByMonth(holidays).map((group) => (
          <section
            key={group.month}
            aria-labelledby={`libur-${group.month}`}
            className="border-b border-line px-5 py-4 last:border-b-0"
          >
            <h3 id={`libur-${group.month}`} className="mb-2 text-label font-semibold text-ink">
              {group.label}
            </h3>
            <ul className="flex flex-col divide-y divide-line">
              {group.items.map((holiday) => (
                <HolidayRow
                  key={`${holiday.kind}-${holiday.id ?? ''}-${holiday.date}-${holiday.name}`}
                  holiday={holiday}
                  {...(canDelete(holiday)
                    ? {
                        onDelete: () => {
                          onDelete(holiday)
                        },
                      }
                    : {})}
                />
              ))}
            </ul>
          </section>
        ))}
      </div>
    </div>
  )
}

function HolidayRow({
  holiday,
  onDelete,
}: {
  readonly holiday: Holiday
  readonly onDelete?: () => void
}) {
  const kind = HOLIDAY_KIND[holiday.kind]
  const detail =
    holiday.kind === 'company'
      ? (holiday.entity_name ?? 'Semua entitas')
      : holiday.source
        ? `Dasar: ${holiday.source}`
        : null
  return (
    <li className="flex flex-wrap items-start gap-x-4 gap-y-1 py-2.5">
      <time
        dateTime={holiday.date}
        className="w-32 shrink-0 text-table text-ink tabular-nums"
        aria-label={formatLongDate(holiday.date)}
      >
        {formatDateWithWeekday(holiday.date)}
      </time>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="text-body text-ink">{holiday.name}</span>
        <span className="flex flex-wrap items-center gap-2">
          <StatusBadge tone={kind.tone}>{kind.label}</StatusBadge>
          {detail ? <span className="text-caption text-ink-muted">{detail}</span> : null}
        </span>
      </div>
      {onDelete ? (
        <Button
          variant="ghost"
          size="sm"
          aria-label={`Hapus ${holiday.name}, ${formatDateWithWeekday(holiday.date)}`}
          className="text-status-merah-fg"
          onClick={onDelete}
        >
          <Trash2 aria-hidden="true" />
          Hapus
        </Button>
      ) : null}
    </li>
  )
}

function DeleteHolidayDialog({
  target,
  onClose,
}: {
  readonly target: Holiday | null
  readonly onClose: () => void
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [last, setLast] = useState<Holiday | null>(target)
  if (target !== null && target !== last) setLast(target)
  const item = target ?? last

  return (
    <ConfirmDialog
      open={target !== null}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
      title={item ? deleteTitle('Libur', item.name) : ''}
      description={
        item
          ? `${formatLongDate(item.date)} kembali menjadi hari kerja biasa untuk ${item.entity_name ?? 'semua entitas'}. Kehadiran yang sudah tercatat tidak dihitung ulang.`
          : ''
      }
      confirmLabel="Hapus libur"
      onConfirm={async () => {
        if (!item?.id) return
        await attendanceClient.companyHolidays.remove(item.id)
        await queryClient.invalidateQueries({ queryKey: attendanceKeys.holidays })
        toast.show({ message: deletedToast('Libur', item.name), tone: 'success' })
      }}
    />
  )
}

function CompanyHolidayPanel({
  year,
  allowAllEntities,
  existing,
  onClose,
}: {
  readonly year: number
  readonly allowAllEntities: boolean
  readonly existing: readonly Holiday[]
  readonly onClose: () => void
}) {
  const entities = useQuery(entitiesQuery)
  const form = useAppForm(companyHolidaySchema(year, allowAllEntities), {
    date: '',
    name: '',
    entity_id: '',
  })

  return (
    <SettingsFormPanel
      onClose={onClose}
      title="Tambah libur perusahaan"
      submitLabel="Tambah libur"
      form={form}
      onSave={(values) =>
        attendanceClient.companyHolidays.create({
          date: values.date,
          name: values.name,
          ...(values.entity_id ? { entity_id: values.entity_id } : {}),
        })
      }
      invalidate={(queryClient) =>
        queryClient.invalidateQueries({ queryKey: attendanceKeys.holidays })
      }
      savedMessage={(values) => `${withObjectWord('Libur', values.name)} ditambahkan`}
    >
      <HolidayDateField year={year} existing={existing} />
      <TextField<CompanyHolidayInput>
        name="name"
        label="Nama libur"
        hint="Contoh: Ulang tahun perusahaan"
        maxLength={120}
        required
      />
      <SelectField<CompanyHolidayInput>
        name="entity_id"
        label="Berlaku untuk"
        required={!allowAllEntities}
        {...(allowAllEntities
          ? { placeholder: 'Semua entitas' }
          : { placeholder: entities.isPending ? 'Memuat entitas…' : 'Pilih entitas' })}
        options={(entities.data ?? []).map((entity) => ({
          value: entity.id,
          label: entity.legal_name,
        }))}
        hint={
          entities.isError
            ? 'Daftar entitas belum dapat dimuat. Tutup panel lalu coba lagi.'
            : allowAllEntities
              ? 'Kosongkan untuk semua entitas, atau pilih satu PT.'
              : 'Libur untuk semua entitas hanya bisa ditambahkan Super Admin.'
        }
      />
    </SettingsFormPanel>
  )
}

/** Tanggal dengan nama hari sebagai konfirmasi, dan peringatan bila sudah ada libur di tanggal itu. */
function HolidayDateField({
  year,
  existing,
}: {
  readonly year: number
  readonly existing: readonly Holiday[]
}) {
  const { control } = useFormContext<CompanyHolidayInput>()
  const date = useWatch<CompanyHolidayInput, 'date'>({ control, name: 'date' })
  const valid = /^\d{4}-\d{2}-\d{2}$/.test(date) && date.startsWith(`${year}-`)
  const sameDay = valid ? existing.filter((holiday) => holiday.date === date) : []
  const weekday = valid ? formatLongDate(date) : null
  const weekend = weekday !== null && (weekday.startsWith('Sabtu') || weekday.startsWith('Minggu'))

  let warning: string | undefined
  if (sameDay.length > 0) {
    warning = `Tanggal ini sudah ${sameDay.map((holiday) => `${HOLIDAY_KIND[holiday.kind].label.toLowerCase()} (${holiday.name})`).join(', ')}.`
  } else if (weekend) {
    warning = 'Tanggal ini jatuh di akhir pekan.'
  }

  return (
    <TextField<CompanyHolidayInput>
      name="date"
      label="Tanggal"
      type="date"
      min={`${year}-01-01`}
      max={`${year}-12-31`}
      required
      hint={weekday ?? `Tanggal di tahun ${year}`}
      warning={warning}
    />
  )
}
