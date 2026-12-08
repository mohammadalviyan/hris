import { Camera, CircleAlert, CircleCheck, LoaderCircle, RotateCcw, Upload } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { CameraViewport, QualityHints } from './camera-view'
import { captureJpeg, PhotoTooSmallError } from './frame'
import { POSE_COUNT, poseAnnouncement, type PoseId, POSES } from './poses'
import { useCamera } from './use-camera'
import { BlobImage } from './blob-image'
import { useLightLevel } from './use-media-helpers'

export type PosePhotos = Partial<Record<PoseId, Blob>>

/** Penilaian server untuk satu pose setelah unggah. */
export interface PoseResult {
  readonly accepted: boolean
  /** Alasan ditolak dalam Bahasa Indonesia, sudah dipetakan dari kode server. */
  readonly message?: string
}

export type PoseResults = Partial<Record<PoseId, PoseResult>>

/**
 * Langkah 2 T04: rekam 3 pose berurutan, lalu tinjau dan kirim. Pose aktif = pose pertama yang
 * belum punya foto, jadi "Ulangi" pada satu pose cukup menghapus fotonya. Kamera mati saat
 * ketiga foto sudah ada dan menyala lagi otomatis saat pengguna mengulang satu pose.
 */
export function PoseRecorder({
  photos,
  results,
  onCapture,
  onRetake,
  onSubmit,
  submitting,
  submitError,
}: {
  readonly photos: PosePhotos
  readonly results: PoseResults
  readonly onCapture: (pose: PoseId, photo: Blob) => void
  readonly onRetake: (pose: PoseId) => void
  readonly onSubmit: () => void
  readonly submitting: boolean
  /** Pesan bila unggah gagal tanpa penilaian per pose; foto tetap ada. */
  readonly submitError?: string | null | undefined
}) {
  const activeIndex = POSES.findIndex((pose) => !photos[pose.id])
  const activePose = POSES[activeIndex]
  const reviewing = activePose === undefined
  const camera = useCamera()
  const { start: startCamera, stop: stopCamera } = camera
  const cameraWasOn = useRef(false)
  const reviewHeading = useRef<HTMLHeadingElement>(null)
  const captureHeading = useRef<HTMLHeadingElement>(null)
  const previousMode = useRef(reviewing)

  useEffect(() => {
    if (camera.state.status === 'live') cameraWasOn.current = true
  }, [camera.state.status])

  // Tinjau: kamera dimatikan. Ulangi satu pose: kamera menyala lagi bila izin sudah diberikan.
  useEffect(() => {
    if (reviewing) {
      stopCamera()
    } else if (cameraWasOn.current) {
      void startCamera()
    }
  }, [reviewing, startCamera, stopCamera])

  // Fokus dipindah ke judul bagian baru agar tidak hilang saat tombol yang diklik lenyap.
  useEffect(() => {
    if (previousMode.current === reviewing) return
    previousMode.current = reviewing
    ;(reviewing ? reviewHeading : captureHeading).current?.focus()
  }, [reviewing])

  const announcement = reviewing
    ? `Ketiga foto sudah diambil. Periksa, lalu kirim.`
    : poseAnnouncement(activeIndex)

  return (
    <div className="flex flex-col gap-4">
      <p aria-live="polite" className="sr-only">
        {announcement}
      </p>
      <PoseProgress photos={photos} results={results} activeIndex={activeIndex} />
      {activePose === undefined ? (
        <ReviewPhotos
          headingRef={reviewHeading}
          photos={photos}
          results={results}
          onRetake={onRetake}
          onSubmit={onSubmit}
          submitting={submitting}
          submitError={submitError}
        />
      ) : (
        <CaptureActivePose
          headingRef={captureHeading}
          pose={activePose}
          index={activeIndex}
          camera={camera}
          onCapture={onCapture}
        />
      )}
    </div>
  )
}

function PoseProgress({
  photos,
  results,
  activeIndex,
}: {
  readonly photos: PosePhotos
  readonly results: PoseResults
  readonly activeIndex: number
}) {
  return (
    <ol aria-label="Pose" className="grid grid-cols-3 gap-2">
      {POSES.map((pose, index) => {
        const rejected = results[pose.id]?.accepted === false && Boolean(photos[pose.id])
        const done = Boolean(photos[pose.id]) && !rejected
        const active = index === activeIndex
        return (
          <li
            key={pose.id}
            aria-current={active ? 'step' : undefined}
            className={cn(
              'flex min-w-0 items-center gap-1.5 rounded-md border px-2 py-1.5 text-caption',
              active && 'border-brand-600 font-bold text-ink',
              done && 'border-line text-ink',
              rejected && 'border-status-merah-fg text-status-merah-fg',
              !active && !done && !rejected && 'border-line text-ink-muted',
            )}
          >
            {rejected ? (
              <CircleAlert aria-hidden="true" className="size-3.5 shrink-0" />
            ) : done ? (
              <CircleCheck aria-hidden="true" className="size-3.5 shrink-0 text-brand-600" />
            ) : (
              <span aria-hidden="true" className="w-3.5 shrink-0 text-center font-bold">
                {index + 1}
              </span>
            )}
            <span className="truncate">{pose.label}</span>
            <span className="sr-only">
              {rejected
                ? '(perlu diulang)'
                : done
                  ? '(sudah diambil)'
                  : active
                    ? '(sekarang)'
                    : '(berikutnya)'}
            </span>
          </li>
        )
      })}
    </ol>
  )
}

function CaptureActivePose({
  headingRef,
  pose,
  index,
  camera,
  onCapture,
}: {
  readonly headingRef: React.RefObject<HTMLHeadingElement | null>
  readonly pose: (typeof POSES)[number]
  readonly index: number
  readonly camera: ReturnType<typeof useCamera>
  readonly onCapture: (pose: PoseId, photo: Blob) => void
}) {
  const live = camera.state.status === 'live'
  const light = useLightLevel(camera.video, live)
  const [capturing, setCapturing] = useState(false)
  const [captureError, setCaptureError] = useState<string | null>(null)

  const capture = async () => {
    const video = camera.video.current
    if (capturing || !video) return
    setCapturing(true)
    setCaptureError(null)
    try {
      const photo = await captureJpeg(video)
      onCapture(pose.id, photo)
    } catch (error) {
      setCaptureError(
        error instanceof PhotoTooSmallError
          ? 'Resolusi kamera terlalu kecil (minimal 320 piksel). Gunakan perangkat dengan kamera lain.'
          : 'Foto gagal diambil. Tunggu gambar kamera muncul, lalu ambil lagi.',
      )
    } finally {
      setCapturing(false)
    }
  }

  return (
    <section aria-labelledby="pose-instruction" className="flex flex-col gap-3">
      <div className="flex flex-col gap-0.5 text-center">
        <p className="text-caption text-ink-muted">
          Pose {index + 1} dari {POSE_COUNT}
        </p>
        <h2
          id="pose-instruction"
          ref={headingRef}
          tabIndex={-1}
          className="text-title-2 text-ink outline-none"
        >
          {pose.instruction}
        </h2>
        <p className="text-table text-ink-muted">{pose.hint}</p>
      </div>
      <CameraViewport
        state={camera.state}
        videoRef={camera.videoRef}
        onStart={() => void camera.start()}
      />
      {live ? (
        <>
          <QualityHints light={light} />
          {captureError ? (
            <p role="alert" className="text-table font-medium text-status-merah-fg">
              {captureError}
            </p>
          ) : null}
          <Button
            size="lg"
            className="w-full"
            aria-busy={capturing || undefined}
            onClick={() => void capture()}
          >
            {capturing ? (
              <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
            ) : (
              <Camera aria-hidden="true" />
            )}
            Ambil foto {pose.label.toLowerCase()}
          </Button>
        </>
      ) : null}
    </section>
  )
}

function ReviewPhotos({
  headingRef,
  photos,
  results,
  onRetake,
  onSubmit,
  submitting,
  submitError,
}: {
  readonly headingRef: React.RefObject<HTMLHeadingElement | null>
  readonly photos: PosePhotos
  readonly results: PoseResults
  readonly onRetake: (pose: PoseId) => void
  readonly onSubmit: () => void
  readonly submitting: boolean
  readonly submitError?: string | null | undefined
}) {
  const firstRejected = POSES.find((pose) => results[pose.id]?.accepted === false)
  const rejectedCount = POSES.filter((pose) => results[pose.id]?.accepted === false).length

  return (
    <section aria-labelledby="review-heading" className="flex flex-col gap-3">
      <div className="flex flex-col gap-0.5">
        <h2
          id="review-heading"
          ref={headingRef}
          tabIndex={-1}
          className="text-title-2 text-ink outline-none"
        >
          {firstRejected ? 'Ada foto yang perlu diulang' : 'Periksa foto Anda'}
        </h2>
        <p className="text-table text-ink-muted">
          {firstRejected
            ? `Ulangi ${String(rejectedCount)} foto yang ditandai. Foto lain tidak perlu diambil lagi.`
            : 'Wajah terlihat jelas dan cukup terang di ketiga foto? Kirim untuk diperiksa.'}
        </p>
      </div>
      <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface">
        {POSES.map((pose) => (
          <PhotoRow
            key={pose.id}
            label={pose.label}
            photo={photos[pose.id]}
            result={results[pose.id]}
            disabled={submitting}
            onRetake={() => {
              onRetake(pose.id)
            }}
          />
        ))}
      </ul>
      {submitError ? (
        <Banner tone="error" title="Foto belum terkirim">
          {submitError} Foto Anda masih ada di halaman ini.
        </Banner>
      ) : null}
      {firstRejected ? (
        <Button
          size="lg"
          className="w-full"
          onClick={() => {
            onRetake(firstRejected.id)
          }}
        >
          <RotateCcw aria-hidden="true" />
          Ulangi foto yang ditandai
        </Button>
      ) : (
        <Button
          size="lg"
          className="w-full"
          aria-busy={submitting || undefined}
          onClick={() => {
            if (!submitting) onSubmit()
          }}
        >
          {submitting ? (
            <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
          ) : (
            <Upload aria-hidden="true" />
          )}
          {submitting
            ? 'Mengirim dan memeriksa foto…'
            : submitError
              ? 'Kirim ulang'
              : 'Kirim 3 foto'}
        </Button>
      )}
    </section>
  )
}

function PhotoRow({
  label,
  photo,
  result,
  disabled,
  onRetake,
}: {
  readonly label: string
  readonly photo: Blob | undefined
  readonly result: PoseResult | undefined
  readonly disabled: boolean
  readonly onRetake: () => void
}) {
  const rejected = result?.accepted === false
  return (
    <li
      className="flex items-center gap-3 p-3"
      data-pose-status={rejected ? 'rejected' : result ? 'accepted' : 'pending'}
    >
      <div
        className={cn(
          'aspect-[3/4] w-16 shrink-0 overflow-hidden rounded-md bg-surface-page',
          rejected && 'ring-2 ring-status-merah-fg',
        )}
      >
        {photo ? (
          <BlobImage
            blob={photo}
            alt={`Foto ${label.toLowerCase()}`}
            className="size-full -scale-x-100 object-cover"
          />
        ) : null}
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="text-table font-semibold text-ink">{label}</p>
        {rejected ? (
          <p className="flex items-start gap-1 text-caption text-status-merah-fg">
            <CircleAlert aria-hidden="true" className="mt-px size-3.5 shrink-0" />
            {result.message ?? 'Foto belum memenuhi syarat.'}
          </p>
        ) : result ? (
          <p className="flex items-center gap-1 text-caption text-status-hijau-fg">
            <CircleCheck aria-hidden="true" className="size-3.5 shrink-0" />
            Foto bagus
          </p>
        ) : null}
      </div>
      <Button
        variant="outline"
        className="shrink-0"
        disabled={disabled}
        aria-label={`Ulangi foto ${label.toLowerCase()}`}
        onClick={onRetake}
      >
        <RotateCcw aria-hidden="true" />
        Ulangi
      </Button>
    </li>
  )
}
