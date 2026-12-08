import { useCallback, useEffect, useRef, useState } from 'react'

import { type CameraErrorKind, classifyCameraError, openFrontCamera, stopStream } from './camera'

export type CameraState =
  | { readonly status: 'off' }
  | { readonly status: 'starting' }
  | { readonly status: 'live' }
  | { readonly status: 'error'; readonly error: CameraErrorKind }

/**
 * Siklus hidup kamera depan. Track selalu dimatikan saat `stop()`, saat komponen dilepas, dan
 * bila `start()` selesai setelah kamera tidak lagi diperlukan, sehingga lampu kamera tidak
 * tertinggal menyala.
 */
export function useCamera() {
  const [state, setState] = useState<CameraState>({ status: 'off' })
  const streamRef = useRef<MediaStream | null>(null)
  const videoRef = useRef<HTMLVideoElement | null>(null)
  // Naik setiap start/stop; hasil start yang sudah basi langsung dimatikan.
  const generation = useRef(0)

  const release = useCallback(() => {
    stopStream(streamRef.current)
    streamRef.current = null
    const video = videoRef.current
    if (video) video.srcObject = null
  }, [])

  const stop = useCallback(() => {
    generation.current += 1
    release()
    setState({ status: 'off' })
  }, [release])

  const start = useCallback(async () => {
    if (streamRef.current) return
    generation.current += 1
    const current = generation.current
    setState({ status: 'starting' })
    try {
      const stream = await openFrontCamera()
      if (current !== generation.current) {
        stopStream(stream)
        return
      }
      streamRef.current = stream
      for (const track of stream.getVideoTracks()) {
        track.addEventListener('ended', () => {
          if (streamRef.current !== stream) return
          release()
          setState({ status: 'error', error: 'interrupted' })
        })
      }
      setState({ status: 'live' })
    } catch (error) {
      if (current !== generation.current) return
      setState({ status: 'error', error: classifyCameraError(error) })
    }
  }, [release])

  // Pasang stream ke <video> setiap kali elemen atau stream berganti.
  const attachVideo = useCallback((video: HTMLVideoElement | null) => {
    videoRef.current = video
    if (video && streamRef.current && video.srcObject !== streamRef.current) {
      video.srcObject = streamRef.current
      // play() bisa ditolak bila elemen dilepas lebih dulu; autoPlay mencoba lagi.
      try {
        void Promise.resolve(video.play()).catch(() => undefined)
      } catch {
        // Browser tanpa dukungan play() terprogram: autoPlay yang menyalakan.
      }
    }
  }, [])

  useEffect(() => {
    if (state.status === 'live') attachVideo(videoRef.current)
  }, [state.status, attachVideo])

  useEffect(
    () => () => {
      generation.current += 1
      release()
    },
    [release],
  )

  return { state, start, stop, videoRef: attachVideo, video: videoRef }
}
