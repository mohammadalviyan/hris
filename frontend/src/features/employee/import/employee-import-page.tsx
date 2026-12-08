/**
 * K04 Impor karyawan (HRIS-012), `/karyawan/impor?impor=<id>`: unggah CSV, petakan kolom,
 * periksa hasil validasi server per baris, lalu impor baris yang valid. File dibaca dan
 * divalidasi server; impor (baris terenkripsi) tersimpan di server 24 jam, jadi halaman bisa
 * dimuat ulang lewat `?impor=`. Tidak ada isi file di Web Storage.
 */
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getRouteApi, Link } from '@tanstack/react-router'
import { ArrowLeft, Download, FileSearch, LoaderCircle, Upload } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

import { ApiError } from '@/api/client'
import { Banner } from '@/components/banner'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PageHeader } from '@/components/page-header'
import { LoadingRegion, Skeleton, SkeletonText } from '@/components/skeleton'
import { Stepper } from '@/components/stepper'
import { Button } from '@/components/ui/button'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useScopeMissing } from '@/features/access/use-access'
import { describeError } from '@/lib/errors'

import { createIncludesSalary } from '../form/employee-form-values'
import { employeeKeys } from '../list/employee-list-query'
import { downloadCsv } from './csv'
import {
  commitImport,
  deleteImport,
  type EmployeeImport,
  importKeys,
  importQuery,
  importTemplateQuery,
  type ImportTemplate,
  saveMapping,
  uploadImport,
} from './import-api'
import {
  carryOverMapping,
  type FieldMapping,
  type LocalPreview,
  mappingFromColumns,
  mappingPayload,
  type MappingErrors,
  sameMapping,
  serverMappingErrors,
} from './import-mapping'
import { uploadErrorMessage } from './import-messages'
import { reportCsv, reportFileName } from './import-report'
import { ImportRowsTable, type RowFilter } from './import-rows-table'
import { readPreview } from './local-file'
import { MappingStep } from './mapping-step'
import { UploadStep } from './upload-step'

const route = getRouteApi('/app/karyawan/impor')
const formatter = new Intl.NumberFormat('id-ID')
const format = (value: number) => formatter.format(value)

const STEPS = [
  { id: 'unggah', label: 'Unggah file' },
  { id: 'petakan', label: 'Petakan kolom' },
  { id: 'periksa', label: 'Periksa data' },
  { id: 'selesai', label: 'Selesai' },
] as const

type StepId = (typeof STEPS)[number]['id']

const DESCRIPTIONS: Record<StepId, string> = {
  unggah: 'Pilih file CSV berisi data karyawan baru, satu karyawan per baris.',
  petakan: 'Cocokkan kolom di file dengan data karyawan.',
  periksa: 'Hanya baris valid yang diimpor; baris bermasalah dilewati.',
  selesai: 'Hasil impor per baris. Laporan bisa diunduh sebagai CSV.',
}

const REVIEW_FILTERS: readonly [RowFilter, ...RowFilter[]] = [
  { id: 'semua', label: 'Semua', match: () => true, emptyTitle: 'Tidak ada baris' },
  {
    id: 'valid',
    label: 'Valid',
    match: (row) => row.status === 'valid',
    emptyTitle: 'Tidak ada baris valid',
  },
  {
    id: 'bermasalah',
    label: 'Bermasalah',
    match: (row) => row.status === 'invalid',
    emptyTitle: 'Tidak ada baris bermasalah',
  },
]

const RESULT_FILTERS: readonly [RowFilter, ...RowFilter[]] = [
  { id: 'semua', label: 'Semua', match: () => true, emptyTitle: 'Tidak ada baris' },
  {
    id: 'ditambahkan',
    label: 'Ditambahkan',
    match: (row) => row.status === 'created',
    emptyTitle: 'Belum ada karyawan yang ditambahkan',
  },
  {
    id: 'tidak-diimpor',
    label: 'Tidak diimpor',
    match: (row) => row.status === 'invalid' || row.status === 'failed',
    emptyTitle: 'Semua baris diimpor',
  },
]

/** Tampilan yang dipilih pengguna; `auto` = mengikuti status impor. */
type View = 'auto' | 'unggah' | 'petakan'

export function EmployeeImportPage() {
  const me = route.useRouteContext({ select: (context) => context.user })
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const queryClient = useQueryClient()
  const scopeMissing = useScopeMissing()
  const includeSalary = createIncludesSalary(me)
  const importId = search.impor

  const template = useQuery({ ...importTemplateQuery, enabled: !scopeMissing })
  const current = useQuery({
    ...importQuery(importId ?? ''),
    enabled: importId !== undefined && !scopeMissing,
  })

  const [view, setView] = useState<View>('auto')
  const [preview, setPreview] = useState<LocalPreview | null>(null)
  const [uploadError, setUploadError] = useState<string | null>(null)
  // Pemetaan yang sedang diubah di layar; `null` = pemetaan server.
  const [draftMapping, setDraftMapping] = useState<FieldMapping | null>(null)
  const [mappingErrors, setMappingErrors] = useState<MappingErrors>({})
  const [mappingError, setMappingError] = useState<string | null>(null)

  const data = importId === undefined ? undefined : current.data
  const step: StepId | null =
    importId === undefined || view === 'unggah'
      ? 'unggah'
      : !data
        ? null
        : data.status === 'committing' || data.status === 'committed'
          ? 'selesai'
          : data.status === 'needs_mapping' || view === 'petakan'
            ? 'petakan'
            : 'periksa'

  const headingRef = useRef<HTMLHeadingElement>(null)
  const previousStep = useRef(step)
  useEffect(() => {
    if (previousStep.current !== null && step !== null && previousStep.current !== step) {
      headingRef.current?.focus()
    }
    previousStep.current = step
  }, [step])

  // Daftar dan detail karyawan dimuat ulang setelah commit selesai.
  const committed = data?.status === 'committed'
  useEffect(() => {
    if (committed) {
      void queryClient.invalidateQueries({
        queryKey: employeeKeys.all,
        predicate: (query) => query.queryKey[1] !== 'imports',
      })
    }
  }, [committed, queryClient])

  const openImport = (next: EmployeeImport, nextView: View) => {
    queryClient.setQueryData(importKeys.detail(next.id), next)
    setDraftMapping(null)
    setMappingErrors({})
    setMappingError(null)
    setView(nextView)
    void navigate({ search: { impor: next.id } })
  }

  const upload = useMutation({
    mutationFn: async ({
      file,
      templateColumns,
    }: {
      file: File
      templateColumns: ImportTemplate
    }) => {
      const replaced = view === 'unggah' ? data : undefined
      const [created, localPreview] = await Promise.all([uploadImport(file), readPreview(file)])
      let result = created
      if (replaced && replaced.status !== 'committed' && replaced.status !== 'committing') {
        const carried = carryOverMapping(replaced, created, templateColumns.columns)
        if (!sameMapping(carried, mappingFromColumns(created.columns))) {
          // Bila gagal, tebakan server untuk file baru tetap dipakai dan bisa diubah manual.
          result = await saveMapping(created.id, mappingPayload(created.columns, carried)).catch(
            () => created,
          )
        }
        // Impor lama dibuang agar tidak memakai jatah 5 impor aktif; gagal pun tidak masalah.
        void deleteImport(replaced.id).catch(() => undefined)
      }
      return { result, localPreview, replacedFile: replaced !== undefined }
    },
    onMutate: () => {
      setUploadError(null)
    },
    onSuccess: ({ result, localPreview, replacedFile }) => {
      setPreview(localPreview)
      openImport(result, replacedFile && result.status === 'validated' ? 'auto' : 'petakan')
    },
    onError: (error, { file, templateColumns }) => {
      setUploadError(
        uploadErrorMessage(error, file.name, {
          maxBytes: templateColumns.max_bytes,
          maxRows: templateColumns.max_rows,
        }),
      )
    },
  })

  const mappingMutation = useMutation({
    mutationFn: ({ id, payload }: { id: string; payload: ReturnType<typeof mappingPayload> }) =>
      saveMapping(id, payload),
    onMutate: () => {
      setMappingError(null)
      setMappingErrors({})
    },
    onSuccess: (result) => {
      queryClient.setQueryData(importKeys.detail(result.id), result)
      setDraftMapping(null)
      if (result.status === 'validated') setView('auto')
    },
    onError: (error, { payload }) => {
      if (error instanceof ApiError && error.status === 422) {
        const byField = serverMappingErrors(error.fieldErrors, payload)
        setMappingErrors(byField)
        if (Object.keys(byField).length > 0) return
      }
      setMappingError(
        error instanceof ApiError && error.status === 409
          ? 'Impor ini sudah di-commit atau sedang berjalan, jadi pemetaannya tidak bisa diubah.'
          : describeError(error).message,
      )
    },
  })

  const cancel = useMutation({
    mutationFn: (id: string) => deleteImport(id),
    onSuccess: (_, id) => {
      queryClient.removeQueries({ queryKey: importKeys.detail(id) })
      setView('auto')
      setPreview(null)
      void navigate({ search: {} })
    },
  })

  const startOver = () => {
    setView('auto')
    setPreview(null)
    setUploadError(null)
    void navigate({ search: {} })
  }

  const canCancel =
    importId !== undefined && data !== undefined && step !== 'selesai' && view !== 'unggah'

  const header = (
    <>
      <Link
        to="/karyawan"
        className="inline-flex items-center gap-1.5 self-start rounded-sm text-table font-semibold text-brand-600 hover:text-brand-700"
      >
        <ArrowLeft aria-hidden="true" className="size-4" />
        Kembali ke daftar karyawan
      </Link>
      <PageHeader
        title="Impor karyawan"
        description={
          includeSalary
            ? 'Tambah banyak karyawan sekaligus dari file CSV.'
            : 'Tambah banyak karyawan sekaligus dari file CSV. Gaji diisi oleh Payroll Admin setelah impor.'
        }
        actions={
          canCancel ? (
            <Button
              variant="ghost"
              aria-busy={cancel.isPending || undefined}
              onClick={() => {
                if (!cancel.isPending) cancel.mutate(data.id)
              }}
            >
              Batalkan impor
            </Button>
          ) : null
        }
      />
      {cancel.isError ? (
        <Banner tone="error" title="Impor belum dibatalkan">
          {cancel.error instanceof ApiError && cancel.error.status === 409
            ? 'Impor sedang disimpan dan tidak bisa dibatalkan lagi.'
            : describeError(cancel.error).message}
        </Banner>
      ) : null}
    </>
  )

  if (scopeMissing) {
    return (
      <div className="flex min-w-0 flex-col gap-4">
        {header}
        <ScopeNotSetNotice />
      </div>
    )
  }

  const index = STEPS.findIndex((item) => item.id === step)
  const stepLabel = STEPS[index]?.label

  let body
  if (template.isPending || (step === null && current.isPending)) {
    body = <StepSkeleton />
  } else if (template.error) {
    body = (
      <Card>
        <ErrorState
          error={template.error}
          title="Panduan impor belum dapat dimuat"
          retrying={template.isFetching}
          onRetry={() => void template.refetch()}
        />
      </Card>
    )
  } else if (step === null) {
    body =
      current.error instanceof ApiError && current.error.status === 404 ? (
        <Card>
          <EmptyState
            icon={FileSearch}
            title="Impor tidak ditemukan"
            description="Impor terhapus otomatis 24 jam setelah diunggah, atau sudah dibatalkan. Impor hanya bisa dibuka oleh pengunggahnya."
            action={<Button onClick={startOver}>Mulai impor baru</Button>}
          />
        </Card>
      ) : (
        <Card>
          <ErrorState
            error={current.error}
            title="Hasil impor belum dapat dimuat"
            retrying={current.isFetching}
            onRetry={() => void current.refetch()}
          />
        </Card>
      )
  } else if (step === 'unggah') {
    body = (
      <UploadStep
        template={template.data}
        includeSalary={includeSalary}
        uploading={upload.isPending}
        error={uploadError}
        replacing={view === 'unggah' && data ? data.file_name : null}
        onFile={(file) => {
          if (!upload.isPending) upload.mutate({ file, templateColumns: template.data })
        }}
        onCancelReplace={() => {
          setUploadError(null)
          setView('auto')
        }}
      />
    )
  } else if (data && step === 'petakan') {
    const mapping = draftMapping ?? mappingFromColumns(data.columns)
    body = (
      <MappingStep
        key={data.id}
        data={data}
        template={template.data.columns}
        preview={preview}
        includeSalary={includeSalary}
        mapping={mapping}
        serverErrors={mappingErrors}
        onChange={(next) => {
          setDraftMapping(next)
          setMappingErrors({})
        }}
        onReplaceFile={() => {
          setUploadError(null)
          setView('unggah')
        }}
        submitting={mappingMutation.isPending}
        submitError={mappingError}
        onSubmit={() => {
          if (
            data.status === 'validated' &&
            sameMapping(mapping, mappingFromColumns(data.columns))
          ) {
            setView('auto')
            return
          }
          if (!mappingMutation.isPending) {
            mappingMutation.mutate({ id: data.id, payload: mappingPayload(data.columns, mapping) })
          }
        }}
      />
    )
  } else if (data && step === 'periksa') {
    body = (
      <ReviewStep
        data={data}
        template={template.data}
        includeSalary={includeSalary}
        onEditMapping={() => {
          setView('petakan')
        }}
        onReplaceFile={() => {
          setUploadError(null)
          setView('unggah')
        }}
        onCommitted={(result) => {
          queryClient.setQueryData(importKeys.detail(result.id), result)
        }}
      />
    )
  } else if (data) {
    body = <ResultStep data={data} template={template.data} onStartOver={startOver} />
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      {header}
      <Stepper
        steps={STEPS}
        current={step === 'selesai' && committed ? STEPS.length : Math.max(index, 0)}
        label="Langkah impor karyawan"
        description={step ? DESCRIPTIONS[step] : ''}
      />
      {stepLabel ? (
        <h2 ref={headingRef} tabIndex={-1} className="text-title-2 text-ink outline-none">
          {stepLabel}
        </h2>
      ) : null}
      {body}
    </div>
  )
}

function ReviewStep({
  data,
  template,
  includeSalary,
  onEditMapping,
  onReplaceFile,
  onCommitted,
}: {
  readonly data: EmployeeImport
  readonly template: ImportTemplate
  readonly includeSalary: boolean
  readonly onEditMapping: () => void
  readonly onReplaceFile: () => void
  readonly onCommitted: (result: EmployeeImport) => void
}) {
  const { valid, invalid, total } = data.counts
  const employees = `${format(valid)} karyawan`

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body text-ink">
        <span className="font-semibold">{data.file_name}</span>: {format(total)} baris,{' '}
        <span className="font-semibold text-status-hijau-fg">{format(valid)} valid</span>,{' '}
        <span className={invalid > 0 ? 'font-semibold text-status-merah-fg' : undefined}>
          {format(invalid)} bermasalah
        </span>
        .
      </p>
      {valid === 0 ? (
        <Banner tone="error" title="Tidak ada baris yang bisa diimpor">
          Semua baris bermasalah. Perbaiki file sesuai keterangan di tabel, lalu unggah file
          perbaikan.
        </Banner>
      ) : invalid > 0 ? (
        <Banner tone="warning" title={`${format(invalid)} baris bermasalah akan dilewati`}>
          Perbaiki di file lalu unggah file perbaikan, atau impor {format(valid)} baris valid
          sekarang dan impor sisanya nanti.
        </Banner>
      ) : null}

      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
          <Button variant="outline" onClick={onEditMapping}>
            Ubah pemetaan
          </Button>
          <Button variant={valid === 0 ? 'default' : 'outline'} onClick={onReplaceFile}>
            <Upload aria-hidden="true" />
            Unggah file perbaikan
          </Button>
          {invalid > 0 ? (
            <ReportButton data={data} template={template} label="Unduh daftar error" />
          ) : null}
        </div>
        {valid > 0 ? (
          <ConfirmDialog
            tone="primary"
            trigger={<Button>Impor {employees}</Button>}
            title={`Impor ${employees}?`}
            description={
              <div className="flex flex-col gap-2">
                <p>
                  Karyawan baru dibuat dari {format(valid)} baris valid
                  {invalid > 0
                    ? `. ${format(invalid)} baris bermasalah dilewati dan tidak diimpor.`
                    : '.'}
                </p>
                {includeSalary ? null : (
                  <p>Gaji belum diatur; gaji diisi oleh Payroll Admin di detail karyawan.</p>
                )}
                <p>
                  Impor tidak bisa dibatalkan setelah dimulai. Data yang salah diubah per karyawan.
                </p>
              </div>
            }
            confirmLabel={`Impor ${employees}`}
            onConfirm={async () => {
              onCommitted(await commitImport(data.id))
            }}
          />
        ) : null}
      </div>

      <ImportRowsTable
        key={`${data.id}-${String(invalid > 0)}`}
        data={data}
        template={template.columns}
        filters={REVIEW_FILTERS}
        initialFilter={invalid > 0 ? 'bermasalah' : 'semua'}
        label="Hasil pemeriksaan baris"
      />
    </div>
  )
}

function ResultStep({
  data,
  template,
  onStartOver,
}: {
  readonly data: EmployeeImport
  readonly template: ImportTemplate
  readonly onStartOver: () => void
}) {
  const { created, failed, invalid, valid } = data.counts
  if (data.status === 'committing') {
    return (
      <Card>
        <div role="status" className="flex flex-col items-center gap-3 px-4 py-8 text-center">
          <LoaderCircle
            aria-hidden="true"
            className="size-6 text-brand-600 motion-safe:animate-spin"
          />
          <p className="text-title-2 text-ink">Menyimpan karyawan…</p>
          <p className="max-w-md text-body text-ink-muted">
            {format(created)} dari {format(created + failed + valid)} baris tersimpan. Halaman ini
            diperbarui otomatis; Anda boleh meninggalkannya, impor tetap berjalan.
          </p>
        </div>
      </Card>
    )
  }

  return (
    <div className="flex flex-col gap-4">
      <Banner
        tone={created > 0 ? 'success' : 'warning'}
        title={`${format(created)} karyawan ditambahkan`}
      >
        Dari {data.file_name}.{failed > 0 ? ` ${format(failed)} baris gagal disimpan.` : ''}
        {invalid > 0 ? ` ${format(invalid)} baris bermasalah dilewati.` : ''}
        {failed + invalid > 0 ? ' Lihat keterangannya di laporan.' : ''}
      </Banner>
      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
        <ReportButton data={data} template={template} label="Unduh laporan" />
        <Button asChild variant="outline">
          <Link to="/karyawan">Lihat daftar karyawan</Link>
        </Button>
        <Button variant="outline" onClick={onStartOver}>
          <Upload aria-hidden="true" />
          Impor file lain
        </Button>
      </div>
      <ImportRowsTable
        data={data}
        template={template.columns}
        filters={RESULT_FILTERS}
        initialFilter={failed + invalid > 0 ? 'tidak-diimpor' : 'semua'}
        label="Hasil impor per baris"
      />
    </div>
  )
}

function ReportButton({
  data,
  template,
  label,
}: {
  readonly data: EmployeeImport
  readonly template: ImportTemplate
  readonly label: string
}) {
  return (
    <Button
      variant="outline"
      onClick={() => {
        downloadCsv(reportFileName(data), reportCsv(data, template.columns))
      }}
    >
      <Download aria-hidden="true" />
      {label}
    </Button>
  )
}

function Card({ children }: { readonly children: React.ReactNode }) {
  return <div className="rounded-lg border border-line bg-surface shadow-card">{children}</div>
}

function StepSkeleton() {
  return (
    <LoadingRegion label="Memuat impor" className="flex flex-col gap-4">
      <Skeleton className="h-48 w-full rounded-lg" />
      <SkeletonText lines={3} />
    </LoadingRegion>
  )
}
