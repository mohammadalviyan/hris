/** Tab K02 yang hanya menampilkan data: Ringkasan, Data pribadi, Pekerjaan, Kontrak, Keluarga & pajak, BPJS & rekening. */
import { useQuery } from '@tanstack/react-query'

import { SensitiveValue } from '@/components/sensitive-value'
import { StatusBadge } from '@/components/status-badge'
import { formatDate, formatNumber } from '@/lib/format'

import {
  DetailList,
  EffectiveBadge,
  HistoryItem,
  HistoryList,
  QueryContent,
  Section,
} from './detail-ui'
import { DownloadButton } from './download-button'
import {
  employeeClient,
  type EmployeeContract,
  type EmployeeDetail,
  type EmployeeJob,
  type RevealField,
} from './employee-api'
import {
  bankName,
  EMPTY_VALUE,
  orEmpty,
  CONTRACT_TYPE_LABELS,
  FAMILY_RELATION_LABELS,
  GENDER_LABELS,
  MARITAL_LABELS,
  RELIGION_LABELS,
  todayIso,
  WORK_PATTERN_LABELS,
} from './employee-labels'
import {
  bankAccountsQuery,
  bpjsQuery,
  contractsQuery,
  familyQuery,
  jobsQuery,
  taxProfileQuery,
} from './employee-queries'

/**
 * `onReveal` untuk `SensitiveValue` bila pemanggil boleh membuka data identitas (Super Admin, HR
 * Admin; `access.reveal_identity`). Tanpa hak itu tidak ada tombol Tampilkan.
 */
function revealer(employee: EmployeeDetail, field: RevealField, bankAccountId?: string) {
  if (!employee.access.reveal_identity) return undefined
  return async () =>
    (await employeeClient.reveal(employee.id, field, bankAccountId)) ?? 'Belum diisi'
}

function SensitiveField({
  employee,
  label,
  masked,
  field,
  bankAccountId,
}: {
  readonly employee: EmployeeDetail
  readonly label: string
  readonly masked: string
  readonly field: RevealField
  readonly bankAccountId?: string
}) {
  const onReveal = revealer(employee, field, bankAccountId)
  return <SensitiveValue label={label} masked={masked} {...(onReveal ? { onReveal } : {})} />
}

function remainingDays(days: number | null): string {
  if (days === null) return EMPTY_VALUE
  return days === 0 ? 'Berakhir hari ini' : `${formatNumber(days)} hari lagi`
}

function contractPeriod(contract: Pick<EmployeeContract, 'start_date' | 'end_date'>): string {
  return contract.end_date
    ? `${formatDate(contract.start_date)} – ${formatDate(contract.end_date)}`
    : `Sejak ${formatDate(contract.start_date)}, tanpa batas waktu`
}

export function SummaryTab({ employee }: { readonly employee: EmployeeDetail }) {
  const job = employee.current_job
  const contract = employee.current_contract
  return (
    <Section title="Ringkasan">
      <DetailList
        items={[
          { label: 'Jabatan', value: orEmpty(job?.position?.name) },
          { label: 'Departemen', value: orEmpty(job?.department?.name) },
          { label: 'Cabang', value: orEmpty(job?.branch.name) },
          { label: 'Entitas', value: orEmpty(job?.entity.name) },
          { label: 'Atasan langsung', value: orEmpty(job?.manager?.full_name) },
          { label: 'Tanggal masuk', value: formatDate(employee.join_date) },
          {
            label: 'Status kerja',
            value: contract ? CONTRACT_TYPE_LABELS[contract.type] : EMPTY_VALUE,
          },
          {
            label: 'Kontrak berakhir',
            value: contract?.end_date
              ? `${formatDate(contract.end_date)} (${remainingDays(contract.days_remaining)})`
              : EMPTY_VALUE,
          },
          { label: 'Email kerja', value: employee.email },
          { label: 'Telepon', value: orEmpty(employee.phone) },
        ]}
      />
    </Section>
  )
}

export function PersonalTab({ employee }: { readonly employee: EmployeeDetail }) {
  const birth = [employee.birth_place, employee.birth_date ? formatDate(employee.birth_date) : null]
    .filter(Boolean)
    .join(', ')
  return (
    <Section title="Data pribadi">
      <DetailList
        items={[
          {
            label: 'NIK',
            value: (
              <SensitiveField
                employee={employee}
                label="NIK"
                masked={employee.nik_masked}
                field="nik"
              />
            ),
          },
          { label: 'Tempat, tanggal lahir', value: orEmpty(birth) },
          {
            label: 'Jenis kelamin',
            value: employee.gender ? GENDER_LABELS[employee.gender] : EMPTY_VALUE,
          },
          {
            label: 'Agama',
            value: employee.religion ? RELIGION_LABELS[employee.religion] : EMPTY_VALUE,
          },
          {
            label: 'Status pernikahan',
            value: employee.marital_status ? MARITAL_LABELS[employee.marital_status] : EMPTY_VALUE,
          },
          { label: 'Email kerja', value: employee.email },
          { label: 'Telepon', value: orEmpty(employee.phone) },
          { label: 'Alamat', value: orEmpty(employee.address), wide: true },
        ]}
      />
    </Section>
  )
}

function jobItems(job: EmployeeJob) {
  return [
    { label: 'Departemen', value: orEmpty(job.department?.name) },
    { label: 'Cabang', value: job.branch.name },
    { label: 'Entitas', value: job.entity.name },
    { label: 'Grade', value: orEmpty(job.grade?.name) },
    { label: 'Atasan langsung', value: orEmpty(job.manager?.full_name) },
    { label: 'Pola kerja', value: WORK_PATTERN_LABELS[job.work_pattern] },
  ]
}

/** Terbaru dulu menurut tanggal berlaku. */
function newestFirst<T extends { readonly effective_from: string }>(rows: readonly T[]): T[] {
  return [...rows].sort((a, b) => b.effective_from.localeCompare(a.effective_from))
}

export function JobTab({ employee }: { readonly employee: EmployeeDetail }) {
  const jobs = useQuery(jobsQuery(employee.id))
  const job = employee.current_job
  return (
    <div className="flex flex-col gap-4">
      <Section title="Jabatan saat ini">
        {job ? (
          <DetailList
            items={[
              { label: 'Jabatan', value: orEmpty(job.position?.name) },
              { label: 'Berlaku sejak', value: formatDate(job.effective_from) },
              ...jobItems(job),
              { label: 'Tanggal masuk', value: formatDate(employee.join_date) },
            ]}
          />
        ) : (
          <p className="text-body text-ink-muted">
            Jabatan pertama belum berlaku. Lihat jadwalnya di riwayat jabatan.
          </p>
        )}
      </Section>
      <Section
        title="Riwayat jabatan"
        description="Mutasi, promosi, dan perubahan atasan menurut tanggal berlaku."
      >
        <QueryContent
          query={jobs}
          label="Memuat riwayat jabatan"
          isEmpty={(rows) => rows.length === 0}
          empty={{ title: 'Belum ada riwayat jabatan' }}
        >
          {(rows) => (
            <HistoryList label="Riwayat jabatan">
              {newestFirst(rows).map((row) => (
                <HistoryItem
                  key={row.id}
                  title={`${row.position?.name ?? 'Tanpa jabatan'} · berlaku ${formatDate(row.effective_from)}`}
                  badge={
                    <EffectiveBadge isCurrent={row.is_current} effectiveFrom={row.effective_from} />
                  }
                >
                  <DetailList items={jobItems(row)} />
                </HistoryItem>
              ))}
            </HistoryList>
          )}
        </QueryContent>
      </Section>
    </div>
  )
}

function ContractBadge({ contract }: { readonly contract: EmployeeContract }) {
  if (contract.is_current) return <StatusBadge tone="hijau">Berlaku</StatusBadge>
  if (contract.start_date > todayIso()) return <StatusBadge tone="biru">Akan berlaku</StatusBadge>
  return <StatusBadge tone="abu">Berakhir</StatusBadge>
}

export function ContractTab({ employee }: { readonly employee: EmployeeDetail }) {
  const contracts = useQuery(contractsQuery(employee.id))
  const current = employee.current_contract
  const canDownload = employee.access.view_documents

  return (
    <div className="flex flex-col gap-4">
      <Section title="Kontrak saat ini">
        {current ? (
          <DetailList
            items={[
              { label: 'Jenis', value: CONTRACT_TYPE_LABELS[current.type] },
              { label: 'Masa berlaku', value: contractPeriod(current) },
              { label: 'Sisa hari', value: remainingDays(current.days_remaining) },
            ]}
          />
        ) : (
          <p className="text-body text-ink-muted">Belum ada kontrak yang berlaku hari ini.</p>
        )}
      </Section>
      <Section title="Riwayat kontrak">
        <QueryContent
          query={contracts}
          label="Memuat riwayat kontrak"
          isEmpty={(list) => list.items.length === 0}
          empty={{ title: 'Belum ada kontrak' }}
        >
          {(list) => (
            <HistoryList label="Riwayat kontrak">
              {[...list.items]
                .sort((a, b) => b.start_date.localeCompare(a.start_date))
                .map((contract) => (
                  <HistoryItem
                    key={contract.id}
                    title={CONTRACT_TYPE_LABELS[contract.type]}
                    badge={<ContractBadge contract={contract} />}
                  >
                    <DetailList
                      items={[
                        { label: 'Masa berlaku', value: contractPeriod(contract) },
                        {
                          label: 'Keterangan',
                          value: contract.extension_of_id
                            ? 'Perpanjangan kontrak sebelumnya'
                            : 'Kontrak baru',
                        },
                      ]}
                    />
                    {contract.has_document && canDownload ? (
                      <div>
                        <DownloadButton
                          label="Unduh dokumen kontrak"
                          accessibleLabel={`Unduh dokumen kontrak ${CONTRACT_TYPE_LABELS[contract.type]} mulai ${formatDate(contract.start_date)}`}
                          getUrl={() => employeeClient.contractDownload(employee.id, contract.id)}
                        />
                      </div>
                    ) : null}
                  </HistoryItem>
                ))}
            </HistoryList>
          )}
        </QueryContent>
      </Section>
    </div>
  )
}

export function FamilyTaxTab({ employee }: { readonly employee: EmployeeDetail }) {
  const tax = useQuery(taxProfileQuery(employee.id))
  const family = useQuery(familyQuery(employee.id))

  return (
    <div className="flex flex-col gap-4">
      <Section title="Profil pajak">
        <QueryContent
          query={tax}
          label="Memuat profil pajak"
          isEmpty={(state) => state.history.length === 0}
          empty={{
            title: 'Profil pajak belum diisi',
            description: 'Status PTKP dan NPWP dipakai untuk menghitung PPh 21.',
          }}
        >
          {(state) => (
            <>
              {state.current ? (
                <DetailList
                  items={[
                    { label: 'Status PTKP', value: state.current.ptkp_status },
                    { label: 'Kategori TER', value: `TER ${state.current.ter_category}` },
                    {
                      label: 'NPWP',
                      value: state.current.npwp_masked ? (
                        <SensitiveField
                          employee={employee}
                          label="NPWP"
                          masked={state.current.npwp_masked}
                          field="npwp"
                        />
                      ) : (
                        'Tanpa NPWP'
                      ),
                    },
                    { label: 'Berlaku sejak', value: formatDate(state.current.effective_from) },
                  ]}
                />
              ) : (
                <p className="text-body text-ink-muted">
                  Belum ada profil pajak yang berlaku hari ini.
                </p>
              )}
              {state.history.length > 1 || (state.history.length === 1 && !state.current) ? (
                <HistoryList label="Riwayat profil pajak">
                  {newestFirst(state.history).map((row) => (
                    <HistoryItem
                      key={row.effective_from}
                      title={`${row.ptkp_status} · berlaku ${formatDate(row.effective_from)}`}
                      badge={
                        <EffectiveBadge
                          isCurrent={row.is_current}
                          effectiveFrom={row.effective_from}
                        />
                      }
                    />
                  ))}
                </HistoryList>
              ) : null}
            </>
          )}
        </QueryContent>
      </Section>
      <Section title="Keluarga">
        <QueryContent
          query={family}
          label="Memuat data keluarga"
          isEmpty={(rows) => rows.length === 0}
          empty={{ title: 'Belum ada anggota keluarga' }}
        >
          {(rows) => (
            <ul aria-label="Anggota keluarga" className="flex flex-col gap-3">
              {rows.map((member) => (
                <li
                  key={member.id}
                  className="flex min-w-0 flex-col gap-1 rounded-md border border-line px-3.5 py-3"
                >
                  <p className="text-body font-semibold break-words text-ink">{member.name}</p>
                  <p className="text-table text-ink-muted">
                    {FAMILY_RELATION_LABELS[member.relation]}
                    {member.birth_date ? ` · lahir ${formatDate(member.birth_date)}` : ''}
                  </p>
                  {member.is_tax_dependent || member.is_bpjs_dependent ? (
                    <div className="flex flex-wrap gap-2 pt-1">
                      {member.is_tax_dependent ? (
                        <StatusBadge tone="biru">Tanggungan PTKP</StatusBadge>
                      ) : null}
                      {member.is_bpjs_dependent ? (
                        <StatusBadge tone="biru">Tanggungan BPJS</StatusBadge>
                      ) : null}
                    </div>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
        </QueryContent>
      </Section>
    </div>
  )
}

export function BpjsBankTab({ employee }: { readonly employee: EmployeeDetail }) {
  const bpjs = useQuery(bpjsQuery(employee.id))
  const accounts = useQuery(bankAccountsQuery(employee.id))

  return (
    <div className="flex flex-col gap-4">
      <Section title="BPJS">
        <QueryContent query={bpjs} label="Memuat data BPJS">
          {(data) => (
            <>
              {data.updated_at === null ? (
                <p className="text-body text-ink-muted">Data BPJS belum pernah disimpan.</p>
              ) : null}
              <DetailList
                items={[
                  { label: 'No. KPJ BPJS Ketenagakerjaan', value: orEmpty(data.bpjs_tk_number) },
                  { label: 'No. kartu BPJS Kesehatan', value: orEmpty(data.bpjs_kes_number) },
                  { label: 'Jaminan Pensiun', value: data.jp_enrolled ? 'Ikut' : 'Tidak ikut' },
                  {
                    label: 'Anggota keluarga tambahan BPJS Kesehatan',
                    value: `${formatNumber(data.extra_family_count)} orang`,
                  },
                ]}
              />
            </>
          )}
        </QueryContent>
      </Section>
      <Section title="Rekening bank">
        <QueryContent
          query={accounts}
          label="Memuat rekening bank"
          isEmpty={(rows) => rows.length === 0}
          empty={{ title: 'Belum ada rekening', description: 'Gaji ditransfer ke rekening utama.' }}
        >
          {(rows) => (
            <ul aria-label="Rekening bank" className="flex flex-col gap-3">
              {rows.map((account) => (
                <li
                  key={account.id}
                  className="flex min-w-0 flex-col gap-1 rounded-md border border-line px-3.5 py-3"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <p className="text-body font-semibold text-ink">
                      {bankName(account.bank_code)}
                    </p>
                    {account.is_primary ? <StatusBadge tone="hijau">Utama</StatusBadge> : null}
                  </div>
                  <p className="text-table break-words text-ink-muted">
                    a.n. {account.account_name}
                  </p>
                  <SensitiveField
                    employee={employee}
                    label={`Nomor rekening ${bankName(account.bank_code)}`}
                    masked={account.account_number_masked}
                    field="bank_account"
                    bankAccountId={account.id}
                  />
                </li>
              ))}
            </ul>
          )}
        </QueryContent>
      </Section>
    </div>
  )
}
