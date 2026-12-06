import { useQuery } from '@tanstack/react-query'
import { MapPin } from 'lucide-react'
import { useState } from 'react'

import { DataTable } from '@/components/data-table/data-table'
import { dataTableColumns } from '@/components/data-table/data-table-features'
import { EmptyState } from '@/components/empty-state'
import { SelectField, TextareaField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'

import { type Branch, type Entity, type MinWageRegion, orgClient } from './org-api'
import {
  deletedToast,
  deleteTitle,
  editTitle,
  formatCoordinates,
  formatMeters,
  formatRegion,
  formatTimeZone,
  savedToast,
  TIME_ZONES,
} from './org-format'
import { branchesQuery, entitiesQuery, minWageRegionsQuery } from './org-queries'
import { branchSchema } from './org-schemas'
import { AddButton, DeleteDialog, OrgFormPanel, RowActions, TabToolbar } from './org-ui'
import { type Editing, useEditing } from './use-editing'

const col = dataTableColumns<Branch>()

/** Nama wilayah dari `GET /min-wage-regions`; selama memuat atau gagal, kodenya saja. */
function RegionName({ code }: { readonly code: string | null }) {
  const regions = useQuery(minWageRegionsQuery)
  if (code === null) return <span className="text-ink-muted">Belum diatur</span>
  const region = regions.data?.find((candidate) => candidate.code === code)
  return region ? formatRegion(region) : code
}

interface RowHandlers {
  readonly onEdit: (branch: Branch) => void
  readonly onDelete: (branch: Branch) => void
}

function columns(handlers: RowHandlers | null) {
  return [
    col.accessor('name', {
      header: 'Cabang',
      cell: ({ row }) => (
        <span className="flex flex-col">
          <span className="font-semibold">{row.original.name}</span>
          <span className="text-caption text-ink-muted">{row.original.entity_name}</span>
        </span>
      ),
    }),
    col.accessor('time_zone', {
      header: 'Zona waktu',
      cell: ({ getValue }) => formatTimeZone(getValue()),
    }),
    col.display({
      id: 'coordinates',
      header: 'Koordinat',
      cell: ({ row }) => {
        const { latitude, longitude } = row.original
        return latitude === null || longitude === null ? (
          <span className="text-ink-muted">Belum diatur</span>
        ) : (
          <span className="tabular-nums">{formatCoordinates(latitude, longitude)}</span>
        )
      },
    }),
    col.accessor('geofence_radius_m', {
      header: 'Radius geofence',
      meta: { align: 'end' },
      cell: ({ getValue }) => formatMeters(getValue()),
    }),
    col.accessor('min_wage_region_code', {
      header: 'Wilayah upah minimum',
      cell: ({ getValue }) => <RegionName code={getValue()} />,
    }),
    ...(handlers
      ? [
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
      : []),
  ]
}

const READ_COLUMNS = columns(null)

/** Tab Cabang: cabang dalam scope, dengan zona waktu, titik geofence, dan wilayah upah minimum. */
export function BranchesTab({ canManage }: { readonly canManage: boolean }) {
  const query = useQuery(branchesQuery)
  const panel = useEditing<Branch>()
  const [deleting, setDeleting] = useState<Branch | null>(null)
  const [manageColumns] = useState(() => columns({ onEdit: panel.edit, onDelete: setDeleting }))

  return (
    <div className="flex flex-col gap-4">
      <TabToolbar
        summary={query.data ? `${query.data.length} cabang` : null}
        action={canManage ? <AddButton onClick={panel.create}>Tambah cabang</AddButton> : null}
      />
      <DataTable
        label="Daftar cabang"
        columns={canManage ? manageColumns : READ_COLUMNS}
        data={query.data}
        getRowId={(branch) => branch.id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => void query.refetch()}
        emptyState={
          <EmptyState
            icon={MapPin}
            title="Belum ada cabang"
            description={
              canManage
                ? 'Tambahkan cabang beserta titik lokasi agar karyawan bisa clock-in di sana.'
                : 'Belum ada cabang dalam lingkup data Anda.'
            }
            action={canManage ? <AddButton onClick={panel.create}>Tambah cabang</AddButton> : null}
          />
        }
      />
      {panel.editing ? (
        <BranchPanel
          key={panel.editing.mode === 'edit' ? panel.editing.item.id : 'new'}
          editing={panel.editing}
          onClose={panel.close}
        />
      ) : null}
      <DeleteDialog
        target={deleting}
        onClose={() => {
          setDeleting(null)
        }}
        title={(branch) => deleteTitle('Cabang', branch.name)}
        description="Cabang hilang dari daftar dan pemilih cabang. Cabang yang masih punya karyawan aktif tidak bisa dihapus: pindahkan karyawannya lebih dulu."
        confirmLabel="Hapus cabang"
        onDelete={(branch) => orgClient.branches.remove(branch.id)}
        deletedMessage={(branch) => deletedToast('Cabang', branch.name)}
      />
    </div>
  )
}

/** Hanya entitas dalam scope entitas pengguna yang boleh menerima cabang baru. */
function entityOptions(entities: readonly Entity[] | undefined) {
  return (entities ?? []).map((entity) => ({ value: entity.id, label: entity.legal_name }))
}

function regionOptions(regions: readonly MinWageRegion[] | undefined, current: string | null) {
  const options = (regions ?? []).map((region) => ({
    value: region.code,
    label: formatRegion(region),
  }))
  // Kode lama yang sudah tidak ada di daftar tetap tampil agar tidak terhapus diam-diam.
  if (current !== null && !options.some((option) => option.value === current)) {
    options.unshift({ value: current, label: current })
  }
  return options
}

function BranchPanel({
  editing,
  onClose,
}: {
  readonly editing: Editing<Branch>
  readonly onClose: () => void
}) {
  const item = editing.mode === 'edit' ? editing.item : null
  const entities = useQuery({ ...entitiesQuery, enabled: item === null })
  const regions = useQuery(minWageRegionsQuery)
  const form = useAppForm(branchSchema, {
    entity_id: item?.entity_id ?? '',
    name: item?.name ?? '',
    address: item?.address ?? '',
    time_zone: item?.time_zone ?? 'Asia/Jakarta',
    latitude: item?.latitude == null ? '' : String(item.latitude).replace('.', ','),
    longitude: item?.longitude == null ? '' : String(item.longitude).replace('.', ','),
    geofence_radius_m: String(item?.geofence_radius_m ?? 100),
    min_wage_region_code: item?.min_wage_region_code ?? '',
  })

  return (
    <OrgFormPanel
      open
      onClose={onClose}
      title={item ? editTitle('Cabang', item.name) : 'Tambah cabang'}
      submitLabel={item ? 'Simpan cabang' : 'Tambah cabang'}
      form={form}
      onSave={(values) =>
        item ? orgClient.branches.update(item.id, values) : orgClient.branches.create(values)
      }
      savedMessage={(values) => savedToast('Cabang', values.name)}
    >
      {item ? (
        <div className="flex flex-col gap-1">
          <span className="text-label text-ink">Entitas</span>
          <span className="text-body text-ink">{item.entity_name}</span>
          <span className="text-caption text-ink-muted">
            Cabang tidak bisa dipindah ke entitas lain.
          </span>
        </div>
      ) : (
        <SelectField
          name="entity_id"
          label="Entitas"
          required
          placeholder={entities.isPending ? 'Memuat entitas…' : 'Pilih entitas'}
          options={entityOptions(entities.data)}
          {...(entities.isError
            ? { hint: 'Daftar entitas belum dapat dimuat. Tutup panel lalu coba lagi.' }
            : {})}
        />
      )}
      <TextField name="name" label="Nama cabang" hint="Contoh: Bandung" required />
      <SelectField
        name="time_zone"
        label="Zona waktu"
        required
        options={TIME_ZONES}
        hint="Jam clock-in dan rekap kehadiran cabang ini memakai zona ini"
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField name="latitude" label="Latitude" inputMode="decimal" hint="Contoh: -6,2088" />
        <TextField name="longitude" label="Longitude" inputMode="decimal" hint="Contoh: 106,8456" />
      </div>
      <TextField
        name="geofence_radius_m"
        label="Radius geofence (meter)"
        inputMode="numeric"
        required
        hint="Jarak maksimal dari titik cabang untuk clock-in. Bawaan 100 m."
      />
      <SelectField
        name="min_wage_region_code"
        label="Wilayah upah minimum"
        placeholder={regions.isPending ? 'Memuat wilayah…' : 'Belum diatur'}
        options={regionOptions(regions.data, item?.min_wage_region_code ?? null)}
        hint={
          regions.isError
            ? 'Daftar wilayah belum dapat dimuat. Tutup panel lalu coba lagi.'
            : 'UMK kabupaten/kota (atau UMP provinsi) untuk peringatan gaji di bawah upah minimum'
        }
      />
      <TextareaField name="address" label="Alamat" />
    </OrgFormPanel>
  )
}
