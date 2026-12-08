/**
 * Akses kamera depan untuk T04 (dan nanti T01). Semua gambar hanya hidup di memori: stream dari
 * `getUserMedia`, frame di canvas, dan blob JPEG yang dikirim ke API kita. Tidak ada yang ditulis
 * ke localStorage, IndexedDB, atau layanan pihak ketiga.
 */

export type CameraErrorKind =
  | 'insecure'
  | 'unsupported'
  | 'denied'
  | 'not-found'
  | 'in-use'
  /** Kamera mati sendiri setelah menyala (aplikasi lain mengambilnya, tab di latar belakang). */
  | 'interrupted'
  | 'unknown'

export class CameraError extends Error {
  readonly kind: CameraErrorKind

  constructor(kind: CameraErrorKind, options: { cause?: unknown } = {}) {
    super(`Kamera tidak dapat dipakai (${kind})`, options)
    this.name = 'CameraError'
    this.kind = kind
  }
}

function errorName(error: unknown): string {
  return typeof error === 'object' &&
    error !== null &&
    'name' in error &&
    typeof error.name === 'string'
    ? error.name
    : ''
}

/** Petakan error `getUserMedia` (DOMException per nama) ke jenis yang punya teks pemulihan. */
export function classifyCameraError(error: unknown): CameraErrorKind {
  if (error instanceof CameraError) return error.kind
  switch (errorName(error)) {
    case 'NotAllowedError':
    case 'PermissionDeniedError':
      return 'denied'
    case 'SecurityError':
      return 'insecure'
    case 'NotFoundError':
    case 'DevicesNotFoundError':
    case 'OverconstrainedError':
      return 'not-found'
    case 'NotReadableError':
    case 'TrackStartError':
    case 'AbortError':
      return 'in-use'
    default:
      return 'unknown'
  }
}

const FRONT_CAMERA: MediaStreamConstraints = {
  audio: false,
  video: {
    facingMode: 'user',
    width: { ideal: 1280 },
    height: { ideal: 720 },
  },
}

/**
 * Nyalakan kamera depan. Bila perangkat tidak punya kamera `user` (mis. laptop dengan webcam
 * yang tidak melaporkan arah), dicoba sekali lagi dengan kamera apa pun.
 */
export async function openFrontCamera(): Promise<MediaStream> {
  if (!globalThis.isSecureContext) throw new CameraError('insecure')
  const media = globalThis.navigator.mediaDevices as MediaDevices | undefined
  if (typeof media?.getUserMedia !== 'function') throw new CameraError('unsupported')
  try {
    return await media.getUserMedia(FRONT_CAMERA)
  } catch (error) {
    if (errorName(error) === 'OverconstrainedError') {
      try {
        return await media.getUserMedia({ audio: false, video: true })
      } catch (retryError) {
        throw new CameraError(classifyCameraError(retryError), { cause: retryError })
      }
    }
    throw new CameraError(classifyCameraError(error), { cause: error })
  }
}

/** Matikan semua track (lampu kamera padam). Aman dipanggil berulang. */
export function stopStream(stream: MediaStream | null | undefined) {
  for (const track of stream?.getTracks() ?? []) track.stop()
}
