import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Pencil } from 'lucide-react'
import { useState } from 'react'

import { ErrorState } from '@/components/error-state'
import { SelectField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { LoadingRegion, SkeletonText } from '@/components/skeleton'
import { Button } from '@/components/ui/button'
import { tenantQueryOptions } from '@/features/auth/session'
import { orgClient, type Tenant } from '@/features/org/org-api'
import { formatTimeZone, TIME_ZONES } from '@/features/org/org-format'
import { tenantProfileQuery } from '@/features/org/org-queries'
import { tenantSchema } from '@/features/org/org-schemas'
import { OrgFormPanel } from '@/features/org/org-ui'

/**
 * S01 Profil perusahaan (sebagian): nama tampilan dan zona waktu bawaan tenant. Data legal per PT
 * ada di Organisasi › Entitas. Hanya Super Admin (`settings.company`).
 */
export function CompanyProfile() {
  const query = useQuery(tenantProfileQuery)
  const [editing, setEditing] = useState(false)

  let body
  if (query.isPending) {
    body = (
      <LoadingRegion label="Memuat profil perusahaan" className="px-5 pb-5">
        <SkeletonText lines={2} />
      </LoadingRegion>
    )
  } else if (query.isError) {
    body = <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  } else {
    body = (
      <dl className="grid gap-4 px-5 pb-5 sm:grid-cols-3">
        <Item label="Nama tampilan" value={query.data.name} />
        <Item label="Subdomain" value={query.data.slug} />
        <Item label="Zona waktu bawaan" value={formatTimeZone(query.data.timezone_default)} />
      </dl>
    )
  }

  return (
    <div className="flex flex-col gap-4 rounded-lg border border-line bg-surface shadow-card">
      <div className="flex flex-wrap items-start justify-between gap-3 px-5 pt-5">
        <div className="flex flex-col gap-1">
          <p className="text-body text-ink-muted">
            NPWP, nomor BPJS, dan alamat tiap PT diatur di{' '}
            <Link
              to="/organisasi"
              search={{ tab: 'entitas' }}
              className="text-brand-600 underline underline-offset-2"
            >
              Organisasi, tab Entitas
            </Link>
            .
          </p>
        </div>
        {query.data ? (
          <Button
            variant="outline"
            onClick={() => {
              setEditing(true)
            }}
          >
            <Pencil aria-hidden="true" />
            Ubah profil
          </Button>
        ) : null}
      </div>
      {body}
      {editing && query.data ? (
        <TenantPanel
          tenant={query.data}
          onClose={() => {
            setEditing(false)
          }}
        />
      ) : null}
    </div>
  )
}

function Item({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="text-caption text-ink-muted">{label}</dt>
      <dd className="text-body text-ink">{value}</dd>
    </div>
  )
}

function TenantPanel({
  tenant,
  onClose,
}: {
  readonly tenant: Tenant
  readonly onClose: () => void
}) {
  const queryClient = useQueryClient()
  const form = useAppForm(tenantSchema, {
    name: tenant.name,
    timezone_default: tenant.timezone_default,
  })
  return (
    <OrgFormPanel
      open
      onClose={onClose}
      title="Ubah profil perusahaan"
      submitLabel="Simpan profil"
      form={form}
      onSave={async (values) => {
        await orgClient.tenant.update(values)
        // Nama tampilan juga dipakai halaman Masuk (GET /auth/tenant) dan app shell.
        await queryClient.invalidateQueries({ queryKey: tenantQueryOptions.queryKey })
      }}
      savedMessage={() => 'Profil perusahaan disimpan'}
    >
      <TextField
        name="name"
        label="Nama tampilan"
        hint="Tampil di halaman Masuk dan di menu, contoh: Grup Nusantara. Nama terdaftar dan subdomain tidak berubah."
        required
      />
      <SelectField
        name="timezone_default"
        label="Zona waktu bawaan"
        required
        options={TIME_ZONES}
        hint="Dipakai bila cabang belum dipilih"
      />
    </OrgFormPanel>
  )
}
