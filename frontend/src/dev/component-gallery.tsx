/**
 * Galeri komponen bersama (`/dev/komponen`, hanya build dev, tidak ada di menu). Setiap komponen
 * tampil dengan state siap, loading, kosong, dan error agar bisa dicek visual dan aksesibilitasnya
 * tanpa data dari API. Data di sini contoh (docs/07-ui-screens.md#data-contoh-seed-dev).
 */
import type { RowSelectionState, SortingState } from '@tanstack/react-table'
import { CalendarPlus, Plus, Search, UserPlus } from 'lucide-react'
import { type ReactNode, useId, useMemo, useState } from 'react'
import { z } from 'zod'

import { ApiError } from '@/api/client'
import { Banner } from '@/components/banner'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { dataTableColumns } from '@/components/data-table/data-table-features'
import { DataTable } from '@/components/data-table/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Form, FormField, FormSubmit, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { PageHeader } from '@/components/page-header'
import { HIDDEN_VALUE, SensitiveValue } from '@/components/sensitive-value'
import { SidePanel, SidePanelClose } from '@/components/side-panel'
import { LoadingRegion, Skeleton, SkeletonText } from '@/components/skeleton'
import { StatCard, StatCardLink } from '@/components/stat-card'
import { StatusBadge } from '@/components/status-badge'
import { Stepper } from '@/components/stepper'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  ALL_ENTITIES,
  selectionLabel,
  selectionTimeZone,
  type WorkContextOptions,
  type WorkContextSelection,
} from '@/features/work-context/work-context'
import { WorkContextPickerView } from '@/features/work-context/work-context-picker'
import {
  formatDate,
  formatDateTime,
  formatRupiah,
  formatRupiahCompact,
  formatTimeWithZone,
} from '@/lib/format'
import { fixedDigits } from '@/lib/zod-id'

type DemoState = 'ready' | 'loading' | 'empty' | 'error'

const STATE_LABELS: Record<DemoState, string> = {
  ready: 'Siap',
  loading: 'Loading',
  empty: 'Kosong',
  error: 'Error',
}

const DEMO_ERROR = new ApiError(500, undefined)

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

/** Pemilih state contoh (radio) di kepala setiap bagian galeri. */
function StatePicker({
  value,
  onChange,
  states = ['ready', 'loading', 'empty', 'error'],
}: {
  readonly value: DemoState
  readonly onChange: (state: DemoState) => void
  readonly states?: readonly DemoState[]
}) {
  const name = useId()
  return (
    <fieldset className="flex flex-wrap items-center gap-1 rounded-md border border-line bg-surface-page p-1">
      <legend className="sr-only">State contoh</legend>
      {states.map((state) => (
        <label
          key={state}
          className="flex h-8 cursor-pointer items-center rounded-sm px-3 text-caption font-semibold text-ink-muted has-checked:bg-surface has-checked:text-ink has-checked:shadow-card has-focus-visible:outline-2 has-focus-visible:outline-focus"
        >
          <input
            type="radio"
            name={name}
            className="sr-only"
            checked={value === state}
            onChange={() => {
              onChange(state)
            }}
          />
          {STATE_LABELS[state]}
        </label>
      ))}
    </fieldset>
  )
}

function Section({
  title,
  description,
  state,
  onStateChange,
  states,
  children,
}: {
  readonly title: string
  readonly description?: string
  readonly state?: DemoState
  readonly onStateChange?: (state: DemoState) => void
  readonly states?: readonly DemoState[]
  readonly children: ReactNode
}) {
  const headingId = useId()
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h2 id={headingId} className="text-title-2 text-ink">
            {title}
          </h2>
          {description ? <p className="text-table text-ink-muted">{description}</p> : null}
        </div>
        {state && onStateChange ? (
          <StatePicker value={state} onChange={onStateChange} {...(states ? { states } : {})} />
        ) : null}
      </div>
      {children}
    </section>
  )
}

function Card({
  children,
  className,
}: {
  readonly children: ReactNode
  readonly className?: string
}) {
  return (
    <div
      className={`flex min-w-0 flex-col gap-3 rounded-lg border border-line bg-surface p-4 shadow-card ${className ?? ''}`}
    >
      {children}
    </div>
  )
}

export function ComponentGallery() {
  return (
    <>
      <PageHeader
        title="Galeri komponen"
        description="Komponen bersama HRIS dengan contoh state siap, loading, kosong, dan error. Hanya tersedia di mode pengembangan."
      />
      <FormattersSection />
      <StatusBadgeSection />
      <StatCardSection />
      <StepperSection />
      <DataTableSection />
      <FormSection />
      <SidePanelSection />
      <ConfirmDialogSection />
      <ToastBannerSection />
      <SensitiveValueSection />
      <WorkContextSection />
      <StatesSection />
    </>
  )
}

function FormattersSection() {
  const instant = '2026-12-04T01:05:00Z'
  const rows: [string, string][] = [
    ['formatRupiah(12500000)', formatRupiah(12_500_000)],
    ['formatRupiahCompact(3680000000)', formatRupiahCompact(3_680_000_000)],
    ['formatRupiahCompact(412300000)', formatRupiahCompact(412_300_000)],
    ['formatDate(…)', formatDate(instant)],
    ['formatTimeWithZone(…, Asia/Jakarta)', formatTimeWithZone(instant, 'Asia/Jakarta')],
    ['formatTimeWithZone(…, Asia/Makassar)', formatTimeWithZone(instant, 'Asia/Makassar')],
    ['formatTimeWithZone(…, Asia/Jayapura)', formatTimeWithZone(instant, 'Asia/Jayapura')],
  ]
  return (
    <Section title="Format" description="Rupiah tanpa float, tanggal, jam 24-jam per zona cabang.">
      <Card>
        <dl className="grid gap-x-6 gap-y-2 text-table sm:grid-cols-[auto_1fr]">
          {rows.map(([code, value]) => (
            <div key={code} className="contents">
              <dt className="font-mono text-caption text-ink-muted">{code}</dt>
              <dd className="font-semibold text-ink tabular-nums">{value}</dd>
            </div>
          ))}
        </dl>
      </Card>
    </Section>
  )
}

function StatusBadgeSection() {
  const [state, setState] = useState<DemoState>('ready')
  return (
    <Section title="StatusBadge" state={state} onStateChange={setState}>
      <Card>
        {state === 'ready' ? (
          <div className="flex flex-wrap gap-2">
            <StatusBadge status="pending" />
            <StatusBadge status="approved" />
            <StatusBadge status="rejected" />
            <StatusBadge status="draft" />
            <StatusBadge status="locked" />
            <StatusBadge tone="hijau">Slip terbit</StatusBadge>
            <StatusBadge tone="ungu">Sakit</StatusBadge>
          </div>
        ) : state === 'loading' ? (
          <LoadingRegion label="Memuat status" className="flex gap-2">
            <Skeleton className="h-6 w-20 rounded-full" />
            <Skeleton className="h-6 w-24 rounded-full" />
          </LoadingRegion>
        ) : state === 'empty' ? (
          <span className="text-table text-ink-muted">—</span>
        ) : (
          <ErrorState compact error={DEMO_ERROR} title="Status belum dapat dimuat" />
        )}
      </Card>
    </Section>
  )
}

function StatCardSection() {
  const [state, setState] = useState<DemoState>('ready')
  const loading = state === 'loading'
  const error = state === 'error' ? DEMO_ERROR : undefined
  const empty = state === 'empty'
  const retry = () => {
    setState('ready')
  }
  return (
    <Section
      title="StatCard"
      description="Kartu angka bisa diklik ke daftar terfilter."
      state={state}
      onStateChange={setState}
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCardLink
          to="/"
          label="Hadir hari ini"
          value={empty ? '0/0' : '212/240'}
          comparison={empty ? 'Belum ada karyawan' : '+3 vs kemarin'}
          loading={loading}
          error={error}
          onRetry={retry}
        />
        <StatCard
          label="Terlambat"
          value={empty ? '0' : '9'}
          comparison="Sama dengan kemarin"
          loading={loading}
          error={error}
          onRetry={retry}
        />
        <StatCard
          label="Total neto Desember"
          value={empty ? '—' : formatRupiahCompact(3_680_000_000)}
          comparison={empty ? 'Payroll belum dihitung' : '+2,1% vs November'}
          loading={loading}
          error={error}
          onRetry={retry}
        />
        <StatCard
          label="Belum clock-in"
          value={empty ? '0' : '19'}
          loading={loading}
          error={error}
          onRetry={retry}
        />
      </div>
    </Section>
  )
}

const PAYROLL_STEPS = [
  { id: 'draft', label: 'Draf' },
  { id: 'review', label: 'Ditinjau' },
  { id: 'approved', label: 'Disetujui' },
  { id: 'locked', label: 'Dikunci' },
  { id: 'published', label: 'Slip terbit' },
] as const

function StepperSection() {
  const [state, setState] = useState<DemoState>('ready')
  const [current, setCurrent] = useState(1)
  return (
    <Section title="Stepper" state={state} onStateChange={setState}>
      <Card>
        {state === 'ready' ? (
          <>
            <Stepper
              label="Status payroll run"
              steps={PAYROLL_STEPS}
              current={current}
              description={
                current < PAYROLL_STEPS.length
                  ? `Tahap ${PAYROLL_STEPS[current]?.label.toLowerCase() ?? ''}: periksa peringatan sebelum lanjut.`
                  : 'Semua tahap selesai.'
              }
            />
            <div className="flex gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  setCurrent((value) => Math.max(0, value - 1))
                }}
              >
                Mundurkan tahap
              </Button>
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  setCurrent((value) => Math.min(PAYROLL_STEPS.length, value + 1))
                }}
              >
                Majukan tahap
              </Button>
            </div>
          </>
        ) : state === 'loading' ? (
          <LoadingRegion label="Memuat status payroll" className="flex flex-wrap gap-3">
            {PAYROLL_STEPS.map((step) => (
              <Skeleton key={step.id} className="h-6 w-20" />
            ))}
          </LoadingRegion>
        ) : state === 'empty' ? (
          <p className="text-table text-ink-muted">Belum ada payroll run untuk periode ini.</p>
        ) : (
          <ErrorState compact error={DEMO_ERROR} title="Status payroll belum dapat dimuat" />
        )}
      </Card>
    </Section>
  )
}

interface DemoEmployee {
  readonly id: string
  readonly name: string
  readonly position: string
  readonly number: string
  readonly department: string
  readonly branch: string
  readonly salary: number
  readonly joinedOn: string
  readonly status: 'active' | 'inactive'
}

const EMPLOYEES: readonly DemoEmployee[] = [
  {
    id: 'e1',
    name: 'Rizky Pratama',
    position: 'Software Engineer',
    number: 'NT-0012',
    department: 'Teknologi',
    branch: 'Jakarta',
    salary: 18_000_000,
    joinedOn: '2023-02-01',
    status: 'active',
  },
  {
    id: 'e2',
    name: 'Siti Nurhaliza',
    position: 'HR Generalist',
    number: 'NT-0031',
    department: 'Human Capital',
    branch: 'Bandung',
    salary: 12_500_000,
    joinedOn: '2022-07-18',
    status: 'active',
  },
  {
    id: 'e3',
    name: 'I Made Wirawan',
    position: 'Sales Manager',
    number: 'ND-0007',
    department: 'Penjualan',
    branch: 'Surabaya',
    salary: 24_750_000,
    joinedOn: '2021-11-01',
    status: 'active',
  },
  {
    id: 'e4',
    name: 'Theresia Simanjuntak',
    position: 'Staf Keuangan',
    number: 'NT-0045',
    department: 'Keuangan',
    branch: 'Jakarta',
    salary: 9_800_000,
    joinedOn: '2024-03-11',
    status: 'inactive',
  },
  {
    id: 'e5',
    name: 'Andi Saputra',
    position: 'Engineering Manager',
    number: 'NT-0003',
    department: 'Teknologi',
    branch: 'Bandung',
    salary: 35_000_000,
    joinedOn: '2020-01-06',
    status: 'active',
  },
]

const col = dataTableColumns<DemoEmployee>()
const EMPLOYEE_COLUMNS = [
  col.accessor('name', {
    header: 'Nama',
    cell: ({ row }) => (
      <span className="flex flex-col">
        <span className="font-semibold">{row.original.name}</span>
        <span className="text-caption text-ink-muted">{row.original.position}</span>
      </span>
    ),
  }),
  col.accessor('number', { header: 'No. karyawan' }),
  col.accessor('department', { header: 'Departemen' }),
  col.accessor('branch', { header: 'Cabang' }),
  col.accessor('salary', {
    header: 'Gaji pokok',
    meta: { align: 'end' },
    cell: ({ getValue }) => formatRupiah(getValue()),
  }),
  col.accessor('joinedOn', {
    header: 'Tanggal masuk',
    cell: ({ getValue }) => formatDate(getValue()),
  }),
  col.accessor('status', {
    header: 'Status',
    enableSorting: false,
    cell: ({ getValue }) =>
      getValue() === 'active' ? (
        <StatusBadge tone="hijau">Aktif</StatusBadge>
      ) : (
        <StatusBadge tone="abu">Nonaktif</StatusBadge>
      ),
  }),
]

function DataTableSection() {
  const [state, setState] = useState<DemoState>('ready')
  const [search, setSearch] = useState('')
  const [branch, setBranch] = useState<string | null>(null)
  const [sorting, setSorting] = useState<SortingState>([])
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const [page, setPage] = useState(1)
  const [confirmIds, setConfirmIds] = useState<readonly string[] | null>(null)
  const toast = useToast()

  const filtered = useMemo(
    () =>
      EMPLOYEES.filter(
        (employee) =>
          (branch === null || employee.branch === branch) &&
          employee.name.toLowerCase().includes(search.trim().toLowerCase()),
      ),
    [branch, search],
  )
  const data = state === 'loading' ? undefined : state === 'empty' ? [] : filtered
  const filters = [
    ...(search.trim()
      ? [
          {
            id: 'q',
            label: `Cari: ${search.trim()}`,
            onRemove: () => {
              setSearch('')
            },
          },
        ]
      : []),
    ...(branch
      ? [
          {
            id: 'branch',
            label: `Cabang: ${branch}`,
            onRemove: () => {
              setBranch(null)
            },
          },
        ]
      : []),
  ]

  return (
    <Section
      title="DataTable"
      description="Cari, filter sebagai chip, urutkan, pilih banyak + aksi massal, paginasi cursor."
      state={state}
      onStateChange={setState}
    >
      <DataTable
        label="Daftar karyawan"
        columns={EMPLOYEE_COLUMNS}
        data={data}
        getRowId={(row) => row.id}
        loading={state === 'loading'}
        error={state === 'error' ? DEMO_ERROR : undefined}
        onRetry={() => {
          setState('ready')
        }}
        sorting={sorting}
        onSortingChange={setSorting}
        manualSorting={false}
        filters={state === 'empty' ? [] : filters}
        onClearFilters={() => {
          setSearch('')
          setBranch(null)
        }}
        toolbar={
          <>
            <div className="relative min-w-0 flex-[1_1_220px]">
              <Search
                aria-hidden="true"
                className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-faint"
              />
              <Input
                type="search"
                aria-label="Cari karyawan"
                placeholder="Cari nama karyawan"
                className="pl-9"
                value={search}
                onChange={(event) => {
                  setSearch(event.target.value)
                }}
              />
            </div>
            <Button
              variant="outline"
              aria-pressed={branch === 'Bandung'}
              onClick={() => {
                setBranch((value) => (value === 'Bandung' ? null : 'Bandung'))
              }}
            >
              Filter cabang Bandung
            </Button>
            <Button className="sm:ml-auto">
              <UserPlus aria-hidden="true" />
              Tambah karyawan
            </Button>
          </>
        }
        selection={{
          rowSelection,
          onRowSelectionChange: setRowSelection,
          rowLabel: (row) => row.name,
          bulkActions: (ids) => (
            <Button
              size="sm"
              variant="destructive"
              onClick={() => {
                setConfirmIds(ids)
              }}
            >
              Nonaktifkan {ids.length} karyawan
            </Button>
          ),
        }}
        pagination={{
          page,
          hasPrevious: page > 1,
          hasNext: page < 3,
          onPrevious: () => {
            setPage((value) => value - 1)
          },
          onNext: () => {
            setPage((value) => value + 1)
          },
        }}
        emptyState={
          <EmptyState
            icon={UserPlus}
            title="Belum ada karyawan"
            description="Tambahkan karyawan satu per satu atau impor dari file CSV."
            action={
              <>
                <Button>
                  <Plus aria-hidden="true" />
                  Tambah karyawan
                </Button>
                <Button variant="outline">Impor CSV</Button>
              </>
            }
          />
        }
      />
      <ConfirmDialog
        open={confirmIds !== null}
        onOpenChange={(open) => {
          if (!open) setConfirmIds(null)
        }}
        title={`Nonaktifkan ${confirmIds?.length ?? 0} karyawan?`}
        description="Karyawan nonaktif tidak bisa masuk dan tidak dihitung di payroll berikutnya. Data mereka tetap tersimpan untuk pajak dan laporan."
        confirmLabel="Nonaktifkan karyawan"
        onConfirm={async () => {
          await wait(600)
          setRowSelection({})
          toast.show({
            message: `${confirmIds?.length ?? 0} karyawan dinonaktifkan`,
            action: {
              onAction: () => {
                toast.show({ message: 'Penonaktifan dibatalkan', tone: 'info' })
              },
            },
          })
        }}
      />
    </Section>
  )
}

const UMK_BANDUNG = 4_482_914

const employeeFormSchema = z.object({
  name: z.string().trim().min(1, 'Isi nama lengkap.'),
  nik: fixedDigits('NIK', 16),
  email: z
    .string()
    .trim()
    .min(1, 'Isi email kerja.')
    .pipe(z.email('Format email belum benar, contoh: nama@perusahaan.co.id.')),
  salary: z
    .string()
    .trim()
    .min(1, 'Isi gaji pokok.')
    .regex(/^\d+$/, 'Gaji pokok ditulis dalam rupiah penuh tanpa titik, contoh: 12500000.'),
})

function FormSection() {
  const toast = useToast()
  const [serverFails, setServerFails] = useState(false)
  const form = useAppForm(employeeFormSchema, { name: '', nik: '', email: '', salary: '' })
  const salary = form.watch('salary')
  const belowMinimum = /^\d+$/.test(salary) && BigInt(salary) < BigInt(UMK_BANDUNG)
  return (
    <Section
      title="Form"
      description="Label di atas, contoh format di bawah, error saat keluar dari field, ringkasan saat simpan. Tombol simpan tidak pernah nonaktif."
    >
      <Card className="max-w-xl">
        <Form
          form={form}
          aria-label="Data pribadi karyawan"
          onSubmit={async (values) => {
            await wait(700)
            if (serverFails) {
              throw new ApiError(422, {
                type: 'urn:hris:problem:validation',
                title: 'Isian tidak valid',
                status: 422,
                errors: [
                  { field: 'email', code: 'taken', message: 'Email sudah dipakai karyawan lain.' },
                ],
              })
            }
            toast.show({ message: `Karyawan ${values.name} disimpan` })
            form.reset()
          }}
        >
          <TextField name="name" label="Nama lengkap" required autoComplete="off" />
          <TextField
            name="nik"
            label="NIK"
            required
            inputMode="numeric"
            hint="16 digit sesuai KTP, contoh: 3174 0512 3456 0012"
          />
          <TextField
            name="email"
            label="Email kerja"
            required
            type="email"
            hint="Contoh: nama@perusahaan.co.id"
          />
          <FormField
            name="salary"
            label="Gaji pokok"
            required
            hint="Rupiah penuh tanpa titik, contoh: 12500000"
            warning={
              belowMinimum
                ? `Di bawah UMK Bandung ${formatRupiah(UMK_BANDUNG)}. Tetap bisa disimpan dengan alasan.`
                : undefined
            }
          >
            {(control) => <Input {...control} inputMode="numeric" />}
          </FormField>
          <label className="flex items-center gap-2 text-table text-ink">
            <input
              type="checkbox"
              checked={serverFails}
              onChange={(event) => {
                setServerFails(event.target.checked)
              }}
              className="size-4 accent-brand-600"
            />
            Contoh: server menolak email (422)
          </label>
          <div className="flex flex-wrap gap-2">
            <FormSubmit pendingLabel="Menyimpan karyawan…">Simpan karyawan</FormSubmit>
            <Button
              variant="outline"
              onClick={() => {
                form.reset()
              }}
            >
              Kosongkan form
            </Button>
          </div>
        </Form>
      </Card>
    </Section>
  )
}

const leaveSchema = z.object({
  reason: z.string().trim().min(1, 'Tulis alasan cuti.').max(500),
})

function SidePanelSection() {
  const [state, setState] = useState<DemoState>('ready')
  const [open, setOpen] = useState(false)
  const toast = useToast()
  const form = useAppForm(leaveSchema, { reason: '' })
  const close = () => {
    setOpen(false)
    form.reset()
  }
  return (
    <Section
      title="SidePanel"
      description="Fokus kembali ke tombol pemicu; Esc menawarkan simpan bila ada perubahan."
      state={state}
      onStateChange={setState}
    >
      <Card className="items-start">
        <Button
          onClick={() => {
            setOpen(true)
          }}
        >
          <CalendarPlus aria-hidden="true" />
          Ajukan cuti
        </Button>
      </Card>
      <SidePanel
        open={open}
        onOpenChange={(next) => {
          if (next) setOpen(true)
          else close()
        }}
        title="Ajukan cuti"
        description="Pengajuan dikirim ke atasan Anda, Andi Saputra."
        dirty={form.formState.isDirty}
        onSave={async () => {
          await wait(500)
          toast.show({ message: 'Draf cuti disimpan' })
        }}
        loading={state === 'loading'}
        error={state === 'error' ? DEMO_ERROR : undefined}
        onRetry={() => {
          setState('ready')
        }}
        {...(state === 'empty'
          ? {
              empty: {
                title: 'Jenis cuti belum diatur',
                description: 'Minta HR mengatur kebijakan cuti terlebih dahulu.',
              },
            }
          : {})}
        footer={
          state === 'ready' ? (
            <>
              <SidePanelClose asChild>
                <Button variant="outline">Batal</Button>
              </SidePanelClose>
              <Button type="submit" form="leave-form">
                Ajukan cuti
              </Button>
            </>
          ) : null
        }
      >
        <p className="rounded-md bg-surface-page px-3 py-2 text-table text-ink">
          3 hari kerja · sisa saldo setelah ini 6 hari
        </p>
        <Form
          id="leave-form"
          form={form}
          aria-label="Ajukan cuti"
          onSubmit={async () => {
            await wait(500)
            close()
            toast.show({ message: 'Cuti diajukan', action: { onAction: () => undefined } })
          }}
        >
          <FormField name="reason" label="Alasan" required hint="Maksimal 500 karakter">
            {(control) => (
              <textarea
                {...control}
                rows={4}
                className="w-full rounded-md border border-input bg-surface px-3 py-2 text-body text-ink outline-none placeholder:text-ink-faint aria-invalid:border-2 aria-invalid:border-status-merah-fg"
              />
            )}
          </FormField>
        </Form>
      </SidePanel>
    </Section>
  )
}

function ConfirmDialogSection() {
  const [fails, setFails] = useState(false)
  const toast = useToast()
  return (
    <Section
      title="ConfirmDialog"
      description="Judul = aksi, isi = dampak, tombol = kata kerja. Bisa meminta ketik periode."
    >
      <Card className="items-start">
        <label className="flex items-center gap-2 text-table text-ink">
          <input
            type="checkbox"
            checked={fails}
            onChange={(event) => {
              setFails(event.target.checked)
            }}
            className="size-4 accent-brand-600"
          />
          Contoh: aksi gagal di server
        </label>
        <ConfirmDialog
          trigger={<Button variant="destructive">Kunci payroll</Button>}
          title="Kunci payroll Desember 2026?"
          description="240 slip akan final dan tidak bisa diubah; koreksi lewat run susulan."
          confirmLabel="Kunci payroll"
          requireText={{ value: 'Desember 2026', label: 'Ketik Desember 2026 untuk mengunci' }}
          onConfirm={async () => {
            await wait(700)
            if (fails) throw DEMO_ERROR
            toast.show({ message: 'Payroll Desember 2026 dikunci' })
          }}
        />
      </Card>
    </Section>
  )
}

function ToastBannerSection() {
  const toast = useToast()
  return (
    <Section
      title="Toast dan Banner"
      description="Toast untuk hasil aksi singkat (dengan Urungkan); banner untuk kondisi menetap."
    >
      <Card>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            onClick={() => {
              toast.show({
                message: 'Cuti diajukan',
                action: {
                  onAction: () => {
                    toast.show({ message: 'Pengajuan cuti dibatalkan', tone: 'info' })
                  },
                },
              })
            }}
          >
            Tampilkan toast dengan Urungkan
          </Button>
          <Button
            variant="outline"
            onClick={() => {
              toast.show({ message: 'Slip gaji belum dapat diunduh. Coba lagi.', tone: 'error' })
            }}
          >
            Tampilkan toast error
          </Button>
        </div>
        <Banner tone="warning" title="Payroll Desember belum dikunci">
          Kunci sebelum 28 Des 2026 agar slip terbit tepat waktu.
        </Banner>
        <Banner
          tone="error"
          title="Run lain di periode ini sudah dikunci"
          action={
            <Button size="sm" variant="outline">
              Hitung ulang
            </Button>
          }
        >
          Hitung ulang sebelum mengunci.
        </Banner>
        <Banner tone="info">Data hari libur 2027 sudah tersedia.</Banner>
        <Banner tone="success" onDismiss={() => undefined}>
          Impor selesai: 240 karyawan ditambahkan.
        </Banner>
      </Card>
    </Section>
  )
}

function SensitiveValueSection() {
  const [state, setState] = useState<DemoState>('ready')
  return (
    <Section
      title="SensitiveValue"
      description="Ter-mask secara default; tombol Tampilkan hanya untuk peran berhak (tercatat di log audit)."
      state={state}
      onStateChange={setState}
      states={['ready', 'loading', 'empty', 'error']}
    >
      <Card>
        {state === 'loading' ? (
          <LoadingRegion label="Memuat data identitas">
            <SkeletonText lines={3} />
          </LoadingRegion>
        ) : (
          <dl className="grid gap-x-6 gap-y-3 text-table sm:grid-cols-[10rem_1fr]">
            <dt className="text-ink-muted">NIK (HR Admin)</dt>
            <dd>
              {state === 'empty' ? (
                <span className="text-ink-muted">Belum diisi</span>
              ) : (
                <SensitiveValue
                  label="NIK"
                  masked="3174••••••••0012"
                  onReveal={async () => {
                    await wait(500)
                    if (state === 'error') throw DEMO_ERROR
                    return '3174051234560012'
                  }}
                />
              )}
            </dd>
            <dt className="text-ink-muted">NPWP (Atasan)</dt>
            <dd>
              <SensitiveValue label="NPWP" masked="09••••••••••3000" />
            </dd>
            <dt className="text-ink-muted">Gaji pokok (HR Admin)</dt>
            <dd>
              <SensitiveValue label="Gaji pokok" masked={HIDDEN_VALUE} />
            </dd>
            <dt className="text-ink-muted">Neto slip (karyawan)</dt>
            <dd>
              <SensitiveValue
                label="Neto"
                masked={HIDDEN_VALUE}
                revealLabel="Tampilkan nominal"
                onReveal={() => Promise.resolve(formatRupiah(15_840_250))}
              />
            </dd>
          </dl>
        )}
      </Card>
    </Section>
  )
}

const DEMO_OPTIONS: WorkContextOptions = {
  entities: [
    {
      id: 'nt',
      name: 'PT Nusantara Teknologi',
      selectable: true,
      branches: [
        { id: 'jkt', name: 'Jakarta (Kantor Pusat)', entityId: 'nt', timeZone: 'Asia/Jakarta' },
        { id: 'bdg', name: 'Bandung', entityId: 'nt', timeZone: 'Asia/Jakarta' },
      ],
    },
    {
      id: 'nd',
      name: 'PT Nusantara Digital',
      selectable: true,
      branches: [
        { id: 'sby', name: 'Surabaya', entityId: 'nd', timeZone: 'Asia/Jakarta' },
        { id: 'mks', name: 'Makassar', entityId: 'nd', timeZone: 'Asia/Makassar' },
        { id: 'jpr', name: 'Jayapura', entityId: 'nd', timeZone: 'Asia/Jayapura' },
      ],
    },
  ],
}

function WorkContextSection() {
  const [state, setState] = useState<DemoState>('ready')
  const [selection, setSelection] = useState<WorkContextSelection>(ALL_ENTITIES)
  const options = state === 'ready' ? DEMO_OPTIONS : { entities: [] }
  const timeZone = selectionTimeZone(selection, options)
  return (
    <Section
      title="Pemilih entitas/cabang"
      description="Versi header memakai daftar dari server (HRIS-007); sampai endpoint ada hanya Semua entitas."
      state={state}
      onStateChange={(next) => {
        setState(next)
        setSelection(ALL_ENTITIES)
      }}
    >
      <Card className="items-start">
        <WorkContextPickerView
          options={options}
          selection={selection}
          onSelect={setSelection}
          status={state === 'loading' ? 'pending' : state === 'error' ? 'error' : 'success'}
          onRetry={() => {
            setState('ready')
          }}
        />
        <p className="text-table text-ink">
          Terpilih: {selectionLabel(selection, options)} · jam cabang{' '}
          {formatTimeWithZone(new Date(), timeZone)} · {formatDateTime(new Date(), timeZone)}
        </p>
      </Card>
    </Section>
  )
}

function StatesSection() {
  return (
    <Section title="EmptyState, ErrorState, Skeleton">
      <div className="grid gap-3 md:grid-cols-3">
        <Card>
          <EmptyState
            headingLevel={3}
            title="Belum ada pengajuan"
            description="Pengajuan cuti dan lembur Anda akan tampil di sini."
            action={<Button>Ajukan cuti</Button>}
          />
        </Card>
        <Card>
          <ErrorState error={new TypeError('Failed to fetch')} onRetry={() => undefined} />
        </Card>
        <Card>
          <LoadingRegion label="Memuat ringkasan">
            <div className="flex flex-col gap-3">
              <Skeleton className="h-5 w-1/2" />
              <SkeletonText lines={4} />
            </div>
          </LoadingRegion>
        </Card>
      </div>
    </Section>
  )
}
