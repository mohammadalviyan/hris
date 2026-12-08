/**
 * Ambil frame dari `<video>` kamera: JPEG untuk dikirim, dan sampel kecil untuk cek cahaya.
 * Frame tidak dicerminkan: preview di layar dicerminkan dengan CSS agar terasa seperti cermin,
 * tetapi foto yang dikirim tetap orientasi asli kamera.
 */

/** Sisi terpanjang foto yang dikirim. Cukup untuk pencocokan wajah, ukuran unggah tetap kecil. */
export const MAX_PHOTO_SIDE = 1280
export const JPEG_QUALITY = 0.9
/** Sisi terpendek minimum yang diterima server (kode `too_small`). */
export const MIN_PHOTO_SIDE = 320

/** Kamera memberi gambar lebih kecil dari `MIN_PHOTO_SIDE`; foto tidak dibuat. */
export class PhotoTooSmallError extends Error {
  constructor() {
    super('Resolusi kamera terlalu kecil')
    this.name = 'PhotoTooSmallError'
  }
}

/** Ukuran sampel untuk menghitung kecerahan (cukup kecil agar murah dihitung tiap ~0,5 dtk). */
const SAMPLE_WIDTH = 48
const SAMPLE_HEIGHT = 64

export function fitWithin(width: number, height: number, maxSide: number) {
  const scale = Math.min(1, maxSide / Math.max(width, height))
  return { width: Math.round(width * scale), height: Math.round(height * scale) }
}

/** Foto JPEG dari frame video saat ini, hanya di memori. */
export async function captureJpeg(video: HTMLVideoElement): Promise<Blob> {
  const { videoWidth, videoHeight } = video
  if (!videoWidth || !videoHeight) throw new Error('Kamera belum siap')
  const size = fitWithin(videoWidth, videoHeight, MAX_PHOTO_SIDE)
  if (Math.min(size.width, size.height) < MIN_PHOTO_SIDE) throw new PhotoTooSmallError()
  const canvas = document.createElement('canvas')
  canvas.width = size.width
  canvas.height = size.height
  const context = canvas.getContext('2d')
  if (!context) throw new Error('Canvas tidak tersedia')
  context.drawImage(video, 0, 0, size.width, size.height)
  const blob = await new Promise<Blob | null>((resolve) => {
    canvas.toBlob(resolve, 'image/jpeg', JPEG_QUALITY)
  })
  // Lepaskan buffer piksel segera; canvas tidak pernah dipasang ke DOM.
  canvas.width = 0
  canvas.height = 0
  if (!blob) throw new Error('Foto gagal dibuat')
  return blob
}

/**
 * Rata-rata luma (0–255) dari area tengah frame, tempat bingkai wajah berada. `null` bila
 * frame belum ada atau canvas tidak tersedia (mis. jsdom).
 */
export function sampleFaceAreaLuma(
  video: HTMLVideoElement,
  canvas: HTMLCanvasElement,
): number | null {
  const { videoWidth, videoHeight } = video
  if (!videoWidth || !videoHeight) return null
  const context = canvas.getContext('2d', { willReadFrequently: true })
  if (!context) return null
  canvas.width = SAMPLE_WIDTH
  canvas.height = SAMPLE_HEIGHT
  // Potongan tengah dengan rasio 3:4, kira-kira bingkai oval di layar.
  const cropHeight = videoHeight * 0.8
  const cropWidth = Math.min(videoWidth, cropHeight * 0.75)
  const sx = (videoWidth - cropWidth) / 2
  const sy = (videoHeight - cropHeight) / 2
  context.drawImage(video, sx, sy, cropWidth, cropHeight, 0, 0, SAMPLE_WIDTH, SAMPLE_HEIGHT)
  return meanLuma(context.getImageData(0, 0, SAMPLE_WIDTH, SAMPLE_HEIGHT).data)
}

/** Rata-rata luma Rec. 601 dari piksel RGBA. */
export function meanLuma(pixels: Uint8ClampedArray): number {
  const count = Math.floor(pixels.length / 4)
  if (count === 0) return 0
  let total = 0
  for (let index = 0; index < count * 4; index += 4) {
    total +=
      0.299 * (pixels[index] ?? 0) +
      0.587 * (pixels[index + 1] ?? 0) +
      0.114 * (pixels[index + 2] ?? 0)
  }
  return total / count
}

export type LightLevel = 'dark' | 'bright' | 'ok'

/** Batas kasar; penilaian akhir tetap dari server per pose. */
export const LUMA_DARK = 70
export const LUMA_BRIGHT = 215

export function assessLight(luma: number): LightLevel {
  if (luma < LUMA_DARK) return 'dark'
  if (luma > LUMA_BRIGHT) return 'bright'
  return 'ok'
}
