import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { CircleCheck, Clock, RotateCcw, ScanFace, UserX } from 'lucide-react'
import { type ReactNode, type RefObject, useEffect, useRef, useState } from 'react'

import { ApiError } from '@/api/client'
import { Banner } from '@/components/banner'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PageHeader } from '@/components/page-header'
import { LoadingRegion, Skeleton, SkeletonText } from '@/components/skeleton'
import { StatusBadge } from '@/components/status-badge'
import { Stepper } from '@/components/stepper'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'
import { MENU_ROUTES } from '@/features/access/menu'
import { isForbiddenError } from '@/features/access/forbidden'
import { describeError } from '@/lib/errors'
import { formatDateTime, formatLongDate, formatTimeWithZone } from '@/lib/format'

import { ConsentStep } from './consent-step'
import {
  type ConsentText,
  consentTextQuery,
  type FaceEnrollmentStatus,
  faceKeys,
  faceStatusQuery,
  grantConsent,
  rejectedPoses,
  revokeConsent,
  uploadPoses,
} from './face-api'
import { poseResultsFromFieldErrors, toPoseResults, uploadErrorMessage } from './face-messages'
import { type PosePhotos, PoseRecorder, type PoseResults } from './pose-recorder'
import type { PoseId } from './poses'

const without = <T extends PosePhotos | PoseResults>(value: T, pose: PoseId): T =>
  Object.fromEntries(Object.entries(value).filter(([key]) => key !== pose)) as T

const STEPS = [
  { id: 'consent', label: 'Persetujuan' },
  { id: 'record', label: 'Rekam wajah' },
  { id: 'done', label: 'Selesai' },
] as const

const STEP_DESCRIPTION = [
  'Baca cara data wajah Anda dipakai dan disimpan, lalu setujui.',
  'Ambil 3 foto: depan, sedikit kiri, dan sedikit kanan.',
  undefined,
] as const

/**
 * T04 Daftarkan wajah. Langkah dihitung dari status server (belum ada persetujuan → Persetujuan,
 * ada persetujuan tapi belum terdaftar → Rekam wajah), jadi muat ulang halaman melanjutkan dari
 * tempat yang benar. Foto hanya ada di state halaman ini dan hilang saat halaman ditutup.
 */
export function FaceEnrollmentPage() {
  const status = useQuery({ ...faceStatusQuery, throwOnError: false })

  return (
    <div className="mx-auto flex w-full max-w-xl flex-col gap-5">
      <PageHeader
        title="Daftarkan wajah"
        description="Wajah Anda dipakai untuk memastikan yang clock-in adalah Anda sendiri."
      />
      {status.isPending ? (
        <LoadingRegion label="Memuat status pendaftaran wajah" className="flex flex-col gap-4">
          <Skeleton className="h-6 w-56" />
          <div className="rounded-lg border border-line bg-surface p-4">
            <SkeletonText lines={4} />
          </div>
        </LoadingRegion>
      ) : status.isError ? (
        <StatusError
          error={status.error}
          retrying={status.isFetching}
          onRetry={() => void status.refetch()}
        />
      ) : (
        <FaceEnrollment status={status.data} />
      )}
    </div>
  )
}

function StatusError({
  error,
  retrying,
  onRetry,
}: {
  readonly error: unknown
  readonly retrying: boolean
  readonly onRetry: () => void
}) {
  if (isForbiddenError(error)) {
    return (
      <div className="rounded-lg border border-line bg-surface shadow-card">
        <EmptyState
          icon={UserX}
          title="Akun belum tertaut ke data karyawan"
          description="Pendaftaran wajah hanya untuk akun yang tertaut ke data karyawan. Minta HR menautkan akun Anda, lalu buka halaman ini lagi."
        />
      </div>
    )
  }
  return (
    <div className="rounded-lg border border-line bg-surface shadow-card">
      <ErrorState
        error={error}
        title="Status pendaftaran wajah belum dapat dimuat"
        onRetry={onRetry}
        retrying={retrying}
      />
    </div>
  )
}

/** Persetujuan aktif untuk teks versi yang berlaku sekarang. */
function hasCurrentConsent(status: FaceEnrollmentStatus): boolean {
  return status.consent !== null && status.consent.text_version === status.current_text_version
}

function FaceEnrollment({ status }: { readonly status: FaceEnrollmentStatus }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  // Pendaftaran ulang dari kartu status, atau hasil unggah yang baru saja berhasil.
  const [reenrolling, setReenrolling] = useState(false)
  const [justEnrolled, setJustEnrolled] = useState(false)
  const focusTarget = useRef<HTMLDivElement>(null)

  const revoke = async () => {
    try {
      await revokeConsent()
    } catch (error) {
      // 409: tidak ada persetujuan aktif (sudah dicabut di tab lain); hasil akhirnya sama.
      if (!(error instanceof ApiError && error.status === 409)) throw error
    }
    setReenrolling(false)
    setJustEnrolled(false)
    await queryClient.invalidateQueries({ queryKey: faceKeys.status })
    toast.show({ message: 'Persetujuan dicabut. Data wajah Anda sudah dihapus.', tone: 'success' })
    focusTarget.current?.focus()
  }

  const revokeAction = <RevokeConsent enrolled={status.enrolled} onConfirm={revoke} />

  if (justEnrolled && status.enrolled) {
    return (
      <div ref={focusTarget} tabIndex={-1} className="flex flex-col gap-5 outline-none">
        <Stepper steps={STEPS} current={STEPS.length} label="Tahap pendaftaran wajah" />
        <EnrollmentDone status={status} />
      </div>
    )
  }

  if (status.enrolled && !reenrolling) {
    return (
      <div ref={focusTarget} tabIndex={-1} className="outline-none">
        <EnrolledStatus
          status={status}
          onReenroll={() => {
            setReenrolling(true)
          }}
          revokeAction={revokeAction}
        />
      </div>
    )
  }

  return (
    <EnrollmentFlow
      ref={focusTarget}
      status={status}
      reenrolling={reenrolling}
      onCancelReenroll={() => {
        setReenrolling(false)
      }}
      onEnrolled={() => {
        setReenrolling(false)
        setJustEnrolled(true)
      }}
      revokeAction={revokeAction}
    />
  )
}

function EnrollmentFlow({
  ref,
  status,
  reenrolling,
  onCancelReenroll,
  onEnrolled,
  revokeAction,
}: {
  readonly ref: RefObject<HTMLDivElement | null>
  readonly status: FaceEnrollmentStatus
  readonly reenrolling: boolean
  readonly onCancelReenroll: () => void
  readonly onEnrolled: () => void
  readonly revokeAction: ReactNode
}) {
  const step = hasCurrentConsent(status) ? 1 : 0
  const previousStep = useRef(step)
  // Form persetujuan hilang setelah disimpan; fokus pindah ke awal langkah berikutnya.
  useEffect(() => {
    if (previousStep.current === step) return
    previousStep.current = step
    ref.current?.focus()
  }, [step, ref])

  return (
    <div ref={ref} tabIndex={-1} className="flex flex-col gap-5 outline-none">
      <Stepper
        steps={STEPS}
        current={step}
        description={STEP_DESCRIPTION[step]}
        label="Tahap pendaftaran wajah"
      />
      {step === 0 ? (
        <ConsentSection status={status} />
      ) : (
        <RecordSection status={status} onEnrolled={onEnrolled} />
      )}
      {reenrolling ? (
        <Button variant="ghost" className="self-start" onClick={onCancelReenroll}>
          Batal daftar ulang
        </Button>
      ) : null}
      {status.consent ? <div className="border-t border-line pt-4">{revokeAction}</div> : null}
    </div>
  )
}

function ConsentSection({ status }: { readonly status: FaceEnrollmentStatus }) {
  const queryClient = useQueryClient()
  const text = useQuery(consentTextQuery)
  const [staleVersion, setStaleVersion] = useState(false)
  const grant = useMutation({
    mutationFn: (consent: ConsentText) => grantConsent(consent.version),
    onSuccess: async (consent) => {
      queryClient.setQueryData(faceKeys.status, (previous: FaceEnrollmentStatus | undefined) =>
        previous ? { ...previous, consent } : previous,
      )
      await queryClient.invalidateQueries({ queryKey: faceKeys.status })
    },
    onError: async (error) => {
      // 422: versi teks sudah tidak berlaku. Muat teks terbaru dan minta persetujuan lagi.
      if (error instanceof ApiError && error.status === 422) {
        setStaleVersion(true)
        await queryClient.invalidateQueries({ queryKey: faceKeys.all })
      }
    },
  })

  if (text.isPending) {
    return (
      <LoadingRegion
        label="Memuat teks persetujuan"
        className="rounded-lg border border-line bg-surface p-4"
      >
        <Skeleton className="mb-4 h-5 w-64" />
        <SkeletonText lines={6} />
      </LoadingRegion>
    )
  }
  if (text.isError) {
    return (
      <div className="rounded-lg border border-line bg-surface">
        <ErrorState
          error={text.error}
          title="Teks persetujuan belum dapat dimuat"
          onRetry={() => void text.refetch()}
          retrying={text.isFetching}
        />
      </div>
    )
  }

  const consent = text.data
  const notice = staleVersion
    ? 'Teks persetujuan baru saja diperbarui. Baca versi terbaru di bawah, lalu setujui lagi.'
    : status.consent && status.consent.text_version !== status.current_text_version
      ? `Teks persetujuan diperbarui sejak Anda menyetujuinya pada ${formatLongDate(status.consent.granted_at)}. Setujui versi terbaru untuk mendaftarkan wajah.`
      : undefined
  const submitError =
    grant.isError && !(grant.error instanceof ApiError && grant.error.status === 422)
      ? describeError(grant.error).message
      : null

  return (
    <ConsentStep
      key={consent.version}
      consent={consent}
      notice={notice}
      submitting={grant.isPending}
      submitError={submitError}
      onAgree={() => {
        if (grant.isPending) return
        setStaleVersion(false)
        grant.mutate(consent)
      }}
    />
  )
}

function RecordSection({
  status,
  onEnrolled,
}: {
  readonly status: FaceEnrollmentStatus
  readonly onEnrolled: () => void
}) {
  const queryClient = useQueryClient()
  const [photos, setPhotos] = useState<PosePhotos>({})
  const [results, setResults] = useState<PoseResults>({})
  const [submitError, setSubmitError] = useState<string | null>(null)

  const upload = useMutation({
    mutationFn: uploadPoses,
    onSuccess: (result) => {
      queryClient.setQueryData(faceKeys.status, result.status)
      setPhotos({})
      setResults({})
      onEnrolled()
    },
    onError: async (error) => {
      const poses = rejectedPoses(error)
      const fromFields = poses ? null : poseResultsFromFieldErrors(error)
      if (poses && poses.length > 0) {
        setResults(toPoseResults(poses))
      } else if (fromFields) {
        setResults(fromFields)
      } else {
        setSubmitError(uploadErrorMessage(error))
      }
      // Sisa percobaan berkurang tiap unggah; 409 berarti persetujuan sudah tidak aktif.
      await queryClient.invalidateQueries({ queryKey: faceKeys.status })
    },
  })

  const submit = () => {
    if (upload.isPending) return
    const { front, left, right } = photos
    if (!front || !left || !right) return
    setSubmitError(null)
    setResults({})
    upload.mutate({ front, left, right })
  }

  return (
    <div className="flex flex-col gap-4">
      <AttemptsNotice status={status} />
      <PoseRecorder
        photos={photos}
        results={results}
        submitting={upload.isPending}
        submitError={submitError}
        onCapture={(pose, photo) => {
          setPhotos((previous) => ({ ...previous, [pose]: photo }))
        }}
        onRetake={(pose) => {
          setPhotos((previous) => without(previous, pose))
          setResults((previous) => without(previous, pose))
          setSubmitError(null)
        }}
        onSubmit={submit}
      />
    </div>
  )
}

/** Batas 10 percobaan per 60 menit: peringatan saat hampir habis, penjelasan saat habis. */
function AttemptsNotice({ status }: { readonly status: FaceEnrollmentStatus }) {
  if (status.attempts_remaining === 0) {
    return (
      <Banner tone="warning" title="Batas percobaan tercapai">
        Anda sudah mencoba 10 kali dalam satu jam.
        {status.attempts_reset_at
          ? ` Coba lagi mulai ${formatTimeWithZone(status.attempts_reset_at)}.`
          : ' Coba lagi nanti.'}{' '}
        Foto yang sudah diambil tetap ada selama halaman ini terbuka.
      </Banner>
    )
  }
  if (status.attempts_remaining <= 3) {
    return (
      <Banner tone="info">
        Sisa {status.attempts_remaining} percobaan dalam satu jam ini. Periksa cahaya dan posisi
        wajah sebelum mengirim.
      </Banner>
    )
  }
  return null
}

function EnrolledStatus({
  status,
  onReenroll,
  revokeAction,
}: {
  readonly status: FaceEnrollmentStatus
  readonly onReenroll: () => void
  readonly revokeAction: ReactNode
}) {
  const staleConsent = !hasCurrentConsent(status)
  return (
    <section
      aria-labelledby="face-status-heading"
      className="flex flex-col gap-4 rounded-lg border border-line bg-surface p-4 shadow-card"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="face-status-heading" className="text-title-2 text-ink">
          Status wajah
        </h2>
        <StatusBadge tone="hijau">Wajah terdaftar</StatusBadge>
      </div>
      <FaceFacts status={status} />
      {staleConsent ? (
        <Banner tone="info">
          Teks persetujuan sudah diperbarui. Clock-in tetap bisa dipakai; Anda diminta menyetujui
          versi terbaru saat mendaftar ulang.
        </Banner>
      ) : null}
      <div className="flex flex-col gap-2 sm:flex-row">
        <Button asChild size="lg" className="w-full sm:w-auto">
          <Link to={MENU_ROUTES.clock_in.path}>
            <Clock aria-hidden="true" />
            Clock-in sekarang
          </Link>
        </Button>
        <Button variant="outline" size="lg" className="w-full sm:w-auto" onClick={onReenroll}>
          <RotateCcw aria-hidden="true" />
          Daftar ulang
        </Button>
      </div>
      <div className="border-t border-line pt-4">{revokeAction}</div>
    </section>
  )
}

function FaceFacts({ status }: { readonly status: FaceEnrollmentStatus }) {
  return (
    <dl className="grid grid-cols-1 gap-x-4 gap-y-2 text-table sm:grid-cols-[auto_1fr]">
      {status.enrolled_at ? (
        <>
          <dt className="text-ink-muted">Didaftarkan</dt>
          <dd className="text-ink">{formatDateTime(status.enrolled_at)}</dd>
        </>
      ) : null}
      {status.quality_score !== null ? (
        <>
          <dt className="text-ink-muted">Kualitas foto</dt>
          <dd className="text-ink">{status.quality_score}/100</dd>
        </>
      ) : null}
      {status.consent ? (
        <>
          <dt className="text-ink-muted">Persetujuan</dt>
          <dd className="text-ink">
            Versi {status.consent.text_version}, disetujui{' '}
            {formatDateTime(status.consent.granted_at)}
          </dd>
        </>
      ) : null}
    </dl>
  )
}

function EnrollmentDone({ status }: { readonly status: FaceEnrollmentStatus }) {
  return (
    <section
      aria-labelledby="face-done-heading"
      className="flex flex-col items-center gap-4 rounded-lg border border-line bg-surface p-5 text-center shadow-card"
    >
      <span className="flex size-12 items-center justify-center rounded-full bg-status-hijau-bg text-status-hijau-fg">
        <CircleCheck aria-hidden="true" className="size-6" />
      </span>
      <div role="status" className="flex flex-col gap-1">
        <h2 id="face-done-heading" className="text-title-2 text-ink">
          Wajah terdaftar
        </h2>
        <p className="text-body text-ink-muted">Mulai sekarang Anda bisa clock-in dengan wajah.</p>
      </div>
      <div className="w-full text-left">
        <FaceFacts status={status} />
      </div>
      <Button asChild size="lg" className="w-full">
        <Link to={MENU_ROUTES.clock_in.path}>
          <Clock aria-hidden="true" />
          Clock-in sekarang
        </Link>
      </Button>
    </section>
  )
}

function RevokeConsent({
  enrolled,
  onConfirm,
}: {
  readonly enrolled: boolean
  readonly onConfirm: () => Promise<void>
}) {
  return (
    <div className="flex flex-col items-start gap-1.5">
      <p className="text-caption text-ink-muted">
        Tidak ingin memakai wajah untuk clock-in lagi? Cabut persetujuan kapan saja.
      </p>
      <ConfirmDialog
        trigger={
          <Button variant="outline" className="text-status-merah-fg">
            <ScanFace aria-hidden="true" />
            Cabut persetujuan
          </Button>
        }
        title="Cabut persetujuan data wajah?"
        description={
          <div className="flex flex-col gap-2">
            <p>
              {enrolled
                ? 'Data wajah Anda dihapus permanen dan clock-in dengan wajah dinonaktifkan.'
                : 'Persetujuan dicabut dan foto wajah tidak bisa didaftarkan.'}
            </p>
            <p>
              Untuk absen, Anda perlu mengajukan absen manual yang disetujui atasan, sampai Anda
              menyetujui dan mendaftarkan wajah lagi.
            </p>
          </div>
        }
        confirmLabel={enrolled ? 'Cabut dan hapus wajah' : 'Cabut persetujuan'}
        onConfirm={onConfirm}
      />
    </div>
  )
}
