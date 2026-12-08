import {
  Camera,
  CircleAlert,
  CircleCheck,
  LoaderCircle,
  RotateCw,
  TriangleAlert,
} from 'lucide-react'
import type { Ref } from 'react'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import type { CameraErrorKind } from './camera'
import { CAMERA_PROBLEMS } from './camera-messages'
import type { LightLevel } from './frame'
import type { CameraState } from './use-camera'

/**
 * Jendela kamera 3:4 dengan bingkai oval. Preview dicerminkan (seperti cermin); foto yang dikirim
 * tidak. Bingkai statis tanpa animasi, jadi aman untuk pengguna yang mengurangi gerakan.
 */
export function CameraViewport({
  state,
  videoRef,
  onStart,
}: {
  readonly state: CameraState
  readonly videoRef: Ref<HTMLVideoElement>
  readonly onStart: () => void
}) {
  return (
    <div className="relative mx-auto aspect-[3/4] w-full max-w-80 overflow-hidden rounded-lg bg-ink">
      {state.status === 'live' ? (
        <>
          <video
            ref={videoRef}
            data-testid="camera-video"
            aria-label="Pratinjau kamera depan"
            autoPlay
            muted
            playsInline
            className="absolute inset-0 size-full -scale-x-100 object-cover"
          />
          <FaceFrameOverlay />
        </>
      ) : state.status === 'error' ? (
        <CameraProblemPanel kind={state.error} onRetry={onStart} />
      ) : (
        <CameraOffPanel starting={state.status === 'starting'} onStart={onStart} />
      )}
    </div>
  )
}

function FaceFrameOverlay() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 300 400"
      preserveAspectRatio="xMidYMid slice"
      className="pointer-events-none absolute inset-0 size-full"
    >
      <defs>
        <mask id="face-frame-mask">
          <rect width="300" height="400" fill="white" />
          <ellipse cx="150" cy="190" rx="105" ry="140" fill="black" />
        </mask>
      </defs>
      <rect width="300" height="400" fill="black" fillOpacity="0.45" mask="url(#face-frame-mask)" />
      <ellipse
        cx="150"
        cy="190"
        rx="105"
        ry="140"
        fill="none"
        stroke="white"
        strokeWidth="3"
        strokeDasharray="10 8"
      />
      {/* Garis bantu sejajar mata. */}
      <line
        x1="80"
        y1="165"
        x2="220"
        y2="165"
        stroke="white"
        strokeOpacity="0.5"
        strokeWidth="1.5"
      />
    </svg>
  )
}

function CameraOffPanel({
  starting,
  onStart,
}: {
  readonly starting: boolean
  readonly onStart: () => void
}) {
  return (
    <div className="absolute inset-0 flex flex-col items-center justify-center gap-4 bg-surface-page p-5 text-center">
      <Camera aria-hidden="true" className="size-10 text-ink-muted" />
      <p className="text-body text-ink">
        Browser akan meminta izin kamera. Pilih <strong>Izinkan</strong>.
      </p>
      <Button
        size="lg"
        className="w-full"
        aria-busy={starting || undefined}
        onClick={() => {
          if (!starting) onStart()
        }}
      >
        {starting ? (
          <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
        ) : (
          <Camera aria-hidden="true" />
        )}
        {starting ? 'Menyalakan kamera…' : 'Nyalakan kamera'}
      </Button>
    </div>
  )
}

function CameraProblemPanel({
  kind,
  onRetry,
}: {
  readonly kind: CameraErrorKind
  readonly onRetry: () => void
}) {
  const problem = CAMERA_PROBLEMS[kind]
  return (
    <div
      role="alert"
      data-camera-error={kind}
      className="absolute inset-0 flex flex-col gap-3 overflow-y-auto bg-surface p-5"
    >
      <div className="flex items-start gap-2 text-status-merah-fg">
        <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <p className="text-title-2">{problem.title}</p>
      </div>
      <ol className="flex list-decimal flex-col gap-1.5 pl-5 text-table text-ink">
        {problem.steps.map((step) => (
          <li key={step}>{step}</li>
        ))}
      </ol>
      {problem.retry ? (
        <Button size="lg" variant="outline" className="mt-auto w-full" onClick={onRetry}>
          <RotateCw aria-hidden="true" />
          Coba lagi
        </Button>
      ) : null}
    </div>
  )
}

const LIGHT_TEXT: Record<LightLevel, { readonly label: string; readonly hint?: string }> = {
  ok: { label: 'Cahaya cukup' },
  dark: {
    label: 'Terlalu gelap',
    hint: 'Pindah ke tempat lebih terang atau hadapkan wajah ke sumber cahaya.',
  },
  bright: {
    label: 'Terlalu terang',
    hint: 'Hindari cahaya langsung ke kamera, mis. jendela di belakang Anda.',
  },
}

/**
 * Indikator kualitas sebelum foto diambil: cahaya dari piksel video, posisi dari bingkai oval.
 * Hanya petunjuk; foto tetap bisa diambil, penilaian akhir dari server per pose.
 */
export function QualityHints({ light }: { readonly light: LightLevel | null }) {
  const text = light ? LIGHT_TEXT[light] : null
  return (
    <ul aria-label="Kualitas gambar" className="flex flex-col gap-1.5 text-table">
      <li aria-live="polite" className="flex items-start gap-2" data-light={light ?? 'unknown'}>
        {light === null ? (
          <LoaderCircle
            aria-hidden="true"
            className="mt-0.5 size-4 shrink-0 text-ink-muted motion-safe:animate-spin"
          />
        ) : light === 'ok' ? (
          <CircleCheck aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-status-hijau-fg" />
        ) : (
          <TriangleAlert
            aria-hidden="true"
            className="mt-0.5 size-4 shrink-0 text-status-kuning-fg"
          />
        )}
        <span>
          <span className={cn('font-semibold', light && light !== 'ok' && 'text-status-kuning-fg')}>
            {text ? text.label : 'Memeriksa cahaya…'}
          </span>
          {text?.hint ? <span className="block text-ink-muted">{text.hint}</span> : null}
        </span>
      </li>
      <li className="flex items-start gap-2">
        <span
          aria-hidden="true"
          className="mt-0.5 size-4 shrink-0 rounded-full border-2 border-dashed border-ink-muted"
        />
        <span>
          <span className="font-semibold">Posisi</span>
          <span className="block text-ink-muted">
            Seluruh wajah di dalam bingkai oval, tanpa masker, topi, atau kacamata hitam.
          </span>
        </span>
      </li>
    </ul>
  )
}
