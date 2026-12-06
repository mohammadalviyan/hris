import { useQuery } from '@tanstack/react-query'
import { Building2 } from 'lucide-react'
import { useState } from 'react'

import { DataTable } from '@/components/data-table/data-table'
import { dataTableColumns } from '@/components/data-table/data-table-features'
import { EmptyState } from '@/components/empty-state'
import { TextareaField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { SensitiveValue } from '@/components/sensitive-value'

import { type Entity, orgClient } from './org-api'
import { editTitle, formatRate, rateToPercentInput, savedToast } from './org-format'
import { entitiesQuery } from './org-queries'
import { entitySchema } from './org-schemas'
import { AddButton, OrgFormPanel, RowActions, TabToolbar } from './org-ui'
import { type Editing, useEditing } from './use-editing'

const col = dataTableColumns<Entity>()

function columns(onEdit: ((entity: Entity) => void) | null) {
  // Pemegang organization.manage boleh membuka NPWP (tercatat di log audit).
  const reveal = onEdit !== null
  return [
    col.accessor('legal_name', {
      header: 'Nama legal',
      cell: ({ row }) => (
        <span className="flex flex-col">
          <span className="font-semibold">{row.original.legal_name}</span>
          {row.original.address ? (
            <span className="text-caption text-ink-muted">{row.original.address}</span>
          ) : null}
        </span>
      ),
    }),
    col.accessor('npwp_masked', {
      header: 'NPWP',
      cell: ({ row }) => {
        const { id, npwp_masked: masked, legal_name: name } = row.original
        if (!masked) return '—'
        return (
          <SensitiveValue
            label={`NPWP ${name}`}
            masked={masked}
            {...(reveal
              ? {
                  onReveal: async () => (await orgClient.entities.reveal(id)) ?? masked,
                }
              : {})}
          />
        )
      },
    }),
    col.accessor('bpjs_tk_number', {
      header: 'BPJS Ketenagakerjaan',
      cell: ({ getValue }) => getValue() ?? '—',
    }),
    col.accessor('bpjs_kes_number', {
      header: 'BPJS Kesehatan',
      cell: ({ getValue }) => getValue() ?? '—',
    }),
    col.accessor('jkk_risk_rate', {
      header: 'Tarif JKK',
      meta: { align: 'end' },
      cell: ({ getValue }) => {
        // Entitas lama bisa belum punya tarif; tampil sebagai belum diisi.
        const rate = getValue()
        return rate === null ? (
          <span className="text-ink-muted">Belum diisi</span>
        ) : (
          formatRate(rate)
        )
      },
    }),
    ...(onEdit
      ? [
          col.display({
            id: 'actions',
            header: () => <span className="sr-only">Aksi</span>,
            cell: ({ row }) => (
              <RowActions
                name={row.original.legal_name}
                onEdit={() => {
                  onEdit(row.original)
                }}
              />
            ),
          }),
        ]
      : []),
  ]
}

const READ_COLUMNS = columns(null)

/**
 * Tab Entitas: PT dalam scope pengguna, dengan NPWP ter-mask, nomor BPJS, dan tarif JKK.
 * Tambah entitas hanya Super Admin (`settings.company`); ubah untuk `organization.manage`.
 */
export function EntitiesTab({
  canManage,
  canCreate,
}: {
  readonly canManage: boolean
  readonly canCreate: boolean
}) {
  const query = useQuery(entitiesQuery)
  const panel = useEditing<Entity>()
  const [manageColumns] = useState(() => columns(panel.edit))
  const addButton = canCreate ? <AddButton onClick={panel.create}>Tambah entitas</AddButton> : null

  return (
    <div className="flex flex-col gap-4">
      <TabToolbar summary={query.data ? `${query.data.length} entitas` : null} action={addButton} />
      <DataTable
        label="Daftar entitas"
        columns={canManage ? manageColumns : READ_COLUMNS}
        data={query.data}
        getRowId={(entity) => entity.id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => void query.refetch()}
        emptyState={
          <EmptyState
            icon={Building2}
            title="Belum ada entitas"
            description={
              canCreate
                ? 'Tambahkan PT beserta NPWP dan nomor BPJS-nya agar cabang dan payroll bisa diatur.'
                : 'Belum ada entitas dalam lingkup data Anda. Entitas ditambahkan oleh Super Admin.'
            }
            action={addButton}
          />
        }
      />
      {panel.editing ? (
        <EntityPanel
          key={panel.editing.mode === 'edit' ? panel.editing.item.id : 'new'}
          editing={panel.editing}
          onClose={panel.close}
        />
      ) : null}
    </div>
  )
}

function EntityPanel({
  editing,
  onClose,
}: {
  readonly editing: Editing<Entity>
  readonly onClose: () => void
}) {
  const item = editing.mode === 'edit' ? editing.item : null
  const form = useAppForm(entitySchema(item === null), {
    legal_name: item?.legal_name ?? '',
    npwp: '',
    bpjs_tk_number: item?.bpjs_tk_number ?? '',
    bpjs_kes_number: item?.bpjs_kes_number ?? '',
    address: item?.address ?? '',
    jkk_risk_rate: item?.jkk_risk_rate ? rateToPercentInput(item.jkk_risk_rate) : '',
  })

  return (
    <OrgFormPanel
      open
      onClose={onClose}
      title={item ? editTitle('Entitas', item.legal_name) : 'Tambah entitas'}
      submitLabel={item ? 'Simpan entitas' : 'Tambah entitas'}
      form={form}
      onSave={(values) =>
        item ? orgClient.entities.update(item.id, values) : orgClient.entities.create(values)
      }
      savedMessage={(values) => savedToast('Entitas', values.legal_name)}
    >
      <TextField
        name="legal_name"
        label="Nama legal"
        hint="Sesuai akta, contoh: PT Nusantara Teknologi"
        required
      />
      <TextField
        name="npwp"
        label="NPWP"
        inputMode="numeric"
        autoComplete="off"
        required={!item}
        hint={
          item
            ? `Tersimpan: ${item.npwp_masked ?? '—'}. Kosongkan bila tidak berubah.`
            : '16 digit tanpa titik, contoh: 0123456789012000'
        }
      />
      <TextField
        name="bpjs_tk_number"
        label="Nomor BPJS Ketenagakerjaan"
        inputMode="numeric"
        hint="Nomor pendaftaran perusahaan, angka saja"
      />
      <TextField
        name="bpjs_kes_number"
        label="Nomor BPJS Kesehatan"
        inputMode="numeric"
        hint="Kode badan usaha, angka saja"
      />
      <TextField
        name="jkk_risk_rate"
        label="Tarif JKK (%)"
        inputMode="decimal"
        required
        hint="Persen dari upah menurut tingkat risiko lingkungan kerja: 0,24, 0,54, 0,89, 1,27, atau 1,74"
      />
      <TextareaField name="address" label="Alamat" />
    </OrgFormPanel>
  )
}
