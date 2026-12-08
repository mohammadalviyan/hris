import { type RefObject, useEffect, useState } from 'react'

import { assessLight, type LightLevel, sampleFaceAreaLuma } from './frame'

const SAMPLE_INTERVAL_MS = 500
/** Bobot sampel baru pada rata-rata bergerak, agar indikator tidak berkedip. */
const SMOOTHING = 0.4

/**
 * Tingkat cahaya di area bingkai wajah, diukur dari piksel video tiap 0,5 detik selama `active`.
 * `null` sampai sampel pertama ada (atau bila canvas tidak tersedia).
 */
export function useLightLevel(
  video: RefObject<HTMLVideoElement | null>,
  active: boolean,
): LightLevel | null {
  const [level, setLevel] = useState<LightLevel | null>(null)
  useEffect(() => {
    if (!active) return undefined
    const canvas = document.createElement('canvas')
    let average: number | null = null
    const timer = globalThis.setInterval(() => {
      const element = video.current
      if (!element) return
      const luma = sampleFaceAreaLuma(element, canvas)
      if (luma === null) return
      average = average === null ? luma : average + SMOOTHING * (luma - average)
      setLevel(assessLight(average))
    }, SAMPLE_INTERVAL_MS)
    return () => {
      globalThis.clearInterval(timer)
      canvas.width = 0
      canvas.height = 0
      setLevel(null)
    }
  }, [video, active])
  return active ? level : null
}
