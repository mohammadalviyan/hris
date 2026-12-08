import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { MapPin, Settings2 } from 'lucide-react'
import { useState } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'

import { DataTable } from '@/components/data-table/data-table'
import { dataTableColumns } from '@/components/data-table/data-table-features'
import { EmptyState } from '@/components/empty-state'
import { SelectField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useScopeMissing } from '@/features/access/use-access'
import { formatCoordinates, formatMeters, formatTimeZone } from '@/features/org/org-format'

import { SettingsFormPanel, TabIntro } from '../settings-ui'
import {
  attendanceClient,
  type AttendancePolicy,
  type AttendancePolicyInput,
  type BranchAttendancePolicy,
  invalidateAttendance,
  invalidateBranches,
  policiesQuery,
  schedulesQuery,
  type WorkSchedule,
} from './attendance-api'
import {
  type BranchAttendanceInput,
  type BranchAttendanceOutput,
  branchAttendanceSchema,
  coordinateInput,
  parseCoordinate,
} from './attendance-schemas'
import { CheckboxField } from './choice-fields'
import { GeofenceFields } from './geofence-fields'
import { formatScheduleSummary } from './schedule-format'

const col = dataTableColumns<BranchAttendancePolicy>()

function ScheduleCell({ row }: { readonly row: BranchAttendancePolicy }) {
  const schedules = useQuery(schedulesQuery)
  if (!row.policy) return <StatusBadge tone="kuning">Belum diatur</StatusBadge>
  const schedule = schedules.data?.find((item) => item.id === row.policy?.schedule_id)
  return (
    <span className="flex flex-col">
      <span className="font-semibold">{row.policy.schedule_name}</span>
      {schedule ? (
        <span className="text-caption text-ink-muted">{formatScheduleSummary(schedule)}</span>
      ) : null}
    </span>
  )
}

function RulesCell({ row }: { readonly row: BranchAttendancePolicy }) {
  const { policy } = row
  if (!policy) return <span className="text-ink-muted">—</span>
  const rules = [
    policy.require_face ? 'Wajib wajah' : null,
    policy.require_geofence ? 'Wajib di lokasi' : null,
    policy.allow_outside_with_reason ? 'Di luar lokasi dengan alasan' : null,
  ].filter((rule) => rule !== null)
  if (rules.length === 0) return <span className="text-ink-muted">Tanpa wajah dan lokasi</span>
  return (
    <ul className="flex flex-wrap gap-1">
      {rules.map((rule) => (
        <li key={rule}>
          <StatusBadge tone="biru">{rule}</StatusBadge>
        </li>
      ))}
    </ul>
  )
}

function LocationCell({ row }: { readonly row: BranchAttendancePolicy }) {
  if (row.latitude === null || row.longitude === null) {
    return <span className="text-ink-muted">Belum diatur</span>
  }
  return (
    <span className="flex flex-col">
      <span className="tabular-nums">{formatCoordinates(row.latitude, row.longitude)}</span>
      <span className="text-caption text-ink-muted">
        Radius {formatMeters(row.geofence_radius_m)}
      </span>
    </span>
  )
}

function columns(onEdit: (row: BranchAttendancePolicy) => void) {
  return [
    col.accessor('branch_name', {
      header: 'Cabang',
      cell: ({ row }) => (
        <span className="flex flex-col">
          <span className="font-semibold">{row.original.branch_name}</span>
          <span className="text-caption text-ink-muted">
            {row.original.entity_name} · {formatTimeZone(row.original.time_zone)}
          </span>
        </span>
      ),
    }),
    col.display({
      id: 'schedule',
      header: 'Jadwal kerja',
      cell: ({ row }) => <ScheduleCell row={row.original} />,
    }),
    col.display({
      id: 'rules',
      header: 'Aturan clock-in',
      cell: ({ row }) => <RulesCell row={row.original} />,
    }),
    col.display({
      id: 'location',
      header: 'Titik geofence',
      cell: ({ row }) => <LocationCell row={row.original} />,
    }),
    col.display({
      id: 'actions',
      header: () => <span className="sr-only">Aksi</span>,
      cell: ({ row }) => (
        <span className="flex justify-end">
          <Button
            variant="ghost"
            size="sm"
            aria-label={`Atur kehadiran ${row.original.branch_name}`}
            onClick={() => {
              onEdit(row.original)
            }}
          >
            <Settings2 aria-hidden="true" />
            Atur
          </Button>
        </span>
      ),
    }),
  ]
}

/**
 * S02 Kehadiran cabang: satu baris per cabang dalam lingkup, dengan jadwal kerja, aturan clock-in
 * (wajib wajah, wajib di lokasi, di luar lokasi dengan alasan), dan titik geofence.
 */
export function BranchAttendanceTab() {
  const scopeMissing = useScopeMissing()
  const query = useQuery({ ...policiesQuery, enabled: !scopeMissing })
  const [editing, setEditing] = useState<BranchAttendancePolicy | null>(null)
  const [tableColumns] = useState(() => columns(setEditing))

  if (scopeMissing) return <ScopeNotSetNotice />

  const unset = query.data?.filter((row) => row.policy === null).length ?? 0

  return (
    <div className="flex flex-col gap-4">
      <TabIntro>
        Jadwal kerja dan aturan clock-in tiap cabang, serta titik dan radius lokasi clock-in.
        {unset > 0
          ? ` ${unset} cabang belum diatur: karyawannya belum bisa clock-in sampai jadwalnya dipilih.`
          : ''}
      </TabIntro>
      <DataTable
        label="Kehadiran per cabang"
        columns={tableColumns}
        data={query.data}
        getRowId={(row) => row.branch_id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => void query.refetch()}
        manualSorting={false}
        emptyState={
          <EmptyState
            icon={MapPin}
            title="Belum ada cabang"
            description="Tambahkan cabang di Organisasi lebih dulu, lalu atur kehadirannya di sini."
            action={
              <Button asChild variant="outline">
                <Link to="/organisasi" search={{ tab: 'cabang' }}>
                  Buka Organisasi, tab Cabang
                </Link>
              </Button>
            }
          />
        }
      />
      {editing ? (
        <BranchAttendancePanel
          key={editing.branch_id}
          row={editing}
          onClose={() => {
            setEditing(null)
          }}
        />
      ) : null}
    </div>
  )
}

function initialValues(row: BranchAttendancePolicy): BranchAttendanceInput {
  return {
    schedule_id: row.policy?.schedule_id ?? '',
    // Cabang baru: wajib wajah dan lokasi aktif (kebijakan umum, docs/06-modules.md#kehadiran).
    require_face: row.policy?.require_face ?? true,
    require_geofence: row.policy?.require_geofence ?? row.latitude !== null,
    allow_outside_with_reason: row.policy?.allow_outside_with_reason ?? false,
    latitude: coordinateInput(row.latitude),
    longitude: coordinateInput(row.longitude),
    geofence_radius_m: String(row.geofence_radius_m),
  }
}

function samePolicy(next: AttendancePolicyInput, current: AttendancePolicy): boolean {
  return (
    next.schedule_id === current.schedule_id &&
    next.require_face === current.require_face &&
    next.require_geofence === current.require_geofence &&
    next.allow_outside_with_reason === current.allow_outside_with_reason
  )
}

/**
 * Simpan dua bagian dengan urutan yang lolos aturan server: titik dulu bila geofence diwajibkan
 * (kebijakan butuh titik), kebijakan dulu bila geofence tidak diwajibkan (titik boleh dihapus
 * setelah kebijakan tidak lagi mewajibkannya). Bagian yang tidak berubah tidak dikirim.
 */
async function saveBranchAttendance(row: BranchAttendancePolicy, values: BranchAttendanceOutput) {
  const location = {
    latitude: values.latitude,
    longitude: values.longitude,
    geofence_radius_m: values.geofence_radius_m,
  }
  const policy = {
    schedule_id: values.schedule_id,
    require_face: values.require_face,
    require_geofence: values.require_geofence,
    allow_outside_with_reason: values.allow_outside_with_reason,
  }
  const locationChanged =
    location.latitude !== row.latitude ||
    location.longitude !== row.longitude ||
    location.geofence_radius_m !== row.geofence_radius_m
  const policyChanged = !row.policy || !samePolicy(policy, row.policy)

  const saveLocation = async () => {
    if (locationChanged) await attendanceClient.branchLocation.update(row.branch_id, location)
  }
  const savePolicy = async () => {
    if (policyChanged) await attendanceClient.policies.set(row.branch_id, policy)
  }
  if (values.require_geofence) {
    await saveLocation()
    await savePolicy()
  } else {
    await savePolicy()
    await saveLocation()
  }
}

function BranchAttendancePanel({
  row,
  onClose,
}: {
  readonly row: BranchAttendancePolicy
  readonly onClose: () => void
}) {
  const form = useAppForm(branchAttendanceSchema, initialValues(row))

  return (
    <SettingsFormPanel
      onClose={onClose}
      title={`Atur kehadiran ${row.branch_name}`}
      description={`${row.entity_name} · jam dibaca dalam ${formatTimeZone(row.time_zone)}`}
      submitLabel="Simpan pengaturan"
      form={form}
      onSave={(values) => saveBranchAttendance(row, values)}
      invalidate={async (queryClient) => {
        await Promise.all([invalidateAttendance(queryClient), invalidateBranches(queryClient)])
      }}
      savedMessage={() => `Kehadiran ${row.branch_name} disimpan`}
    >
      <ScheduleSelect current={row.policy} />
      <fieldset className="flex min-w-0 flex-col gap-3">
        <legend className="mb-1 text-body font-semibold text-ink">Aturan clock-in</legend>
        <CheckboxField<BranchAttendanceInput>
          name="require_face"
          label="Wajib verifikasi wajah"
          hint="Karyawan clock-in dengan swafoto yang dicocokkan ke wajah terdaftar."
        />
        <GeofenceRule />
      </fieldset>
      <GeofenceFields />
    </SettingsFormPanel>
  )
}

function scheduleOptions(schedules: readonly WorkSchedule[] | undefined) {
  return (schedules ?? []).map((schedule) => ({
    value: schedule.id,
    label: `${schedule.name} (${formatScheduleSummary(schedule)})`,
  }))
}

function ScheduleSelect({ current }: { readonly current: BranchAttendancePolicy['policy'] }) {
  const schedules = useQuery(schedulesQuery)
  const options = scheduleOptions(schedules.data)
  // Jadwal lama yang belum ada di daftar (masih dimuat atau gagal) tetap tampil namanya.
  if (current && !options.some((option) => option.value === current.schedule_id)) {
    options.unshift({ value: current.schedule_id, label: current.schedule_name })
  }
  const noSchedules = schedules.isSuccess && schedules.data.length === 0

  return (
    <div className="flex flex-col gap-1.5">
      <SelectField<BranchAttendanceInput>
        name="schedule_id"
        label="Jadwal kerja"
        required
        placeholder={schedules.isPending ? 'Memuat jadwal…' : 'Pilih jadwal'}
        options={options}
        {...(schedules.isError
          ? { hint: 'Daftar jadwal belum dapat dimuat. Tutup panel lalu coba lagi.' }
          : {})}
      />
      {noSchedules ? (
        <p className="text-caption text-ink-muted">
          Belum ada jadwal kerja.{' '}
          <Link
            to="/pengaturan"
            search={{ tab: 'jadwal-kerja' }}
            className="text-brand-600 underline underline-offset-2"
          >
            Buat jadwal di tab Jadwal kerja
          </Link>
          , lalu kembali ke sini.
        </p>
      ) : null}
    </div>
  )
}

/**
 * Wajib di lokasi + pilihan di luar lokasi dengan alasan (hanya bermakna bila lokasi diwajibkan).
 * Tanpa titik cabang, dijelaskan langsung di bawah pilihan beserta jalan ke field titiknya.
 */
function GeofenceRule() {
  const { control, setFocus } = useFormContext<BranchAttendanceInput>()
  const [requireGeofence, latitude, longitude] = useWatch<
    BranchAttendanceInput,
    ['require_geofence', 'latitude', 'longitude']
  >({ control, name: ['require_geofence', 'latitude', 'longitude'] })
  const hasPoint =
    parseCoordinate(latitude, -90, 90) !== null && parseCoordinate(longitude, -180, 180) !== null

  return (
    <>
      <CheckboxField<BranchAttendanceInput>
        name="require_geofence"
        label="Wajib clock-in di lokasi cabang"
        hint="Clock-in di luar radius geofence ditolak, kecuali diizinkan dengan alasan."
      >
        {requireGeofence && !hasPoint ? (
          <div className="flex flex-col items-start gap-1 rounded-md border border-status-kuning-line bg-status-kuning-bg px-3 py-2 text-caption text-status-kuning-fg">
            <p>
              Cabang ini belum punya titik lokasi. Tanpa titik, semua clock-in di cabang ini akan
              ditolak.
            </p>
            <Button
              type="button"
              variant="link"
              size="sm"
              className="h-auto p-0 text-status-kuning-fg underline"
              onClick={() => {
                setFocus('latitude', { shouldSelect: false })
              }}
            >
              Tentukan titik lokasi
            </Button>
          </div>
        ) : null}
      </CheckboxField>
      {requireGeofence ? (
        <CheckboxField<BranchAttendanceInput>
          name="allow_outside_with_reason"
          label="Izinkan clock-in di luar lokasi dengan alasan"
          hint="Karyawan menulis alasan; clock-in diterima dan menunggu persetujuan atasan."
          className="pl-6.5"
        />
      ) : null}
    </>
  )
}
