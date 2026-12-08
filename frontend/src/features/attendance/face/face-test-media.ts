/**
 * Kamera tiruan untuk test T04: `getUserMedia` yang bisa diatur hasilnya, dan stream yang
 * mencatat apakah track-nya sudah dimatikan.
 */

export interface FakeTrack {
  readonly stop: ReturnType<typeof vi.fn>
  readonly stopped: () => boolean
  /** Picu event `ended` seperti saat perangkat mengambil alih kamera. */
  readonly end: () => void
}

export function fakeStream(): { stream: MediaStream; track: FakeTrack } {
  let stopped = false
  const listeners: (() => void)[] = []
  const stop = vi.fn(() => {
    stopped = true
  })
  const rawTrack = {
    kind: 'video',
    stop,
    addEventListener: (type: string, listener: () => void) => {
      if (type === 'ended') listeners.push(listener)
    },
  }
  const stream = {
    getTracks: () => [rawTrack],
    getVideoTracks: () => [rawTrack],
  } as unknown as MediaStream
  return {
    stream,
    track: {
      stop,
      stopped: () => stopped,
      end: () => {
        for (const listener of listeners) listener()
      },
    },
  }
}

export function domError(name: string) {
  return new DOMException('kamera', name)
}

/**
 * Pasang `navigator.mediaDevices.getUserMedia` dan `isSecureContext`. Tiap panggilan memakai
 * jawaban berikutnya dari `answers` (yang terakhir dipakai ulang); jawaban `Error` ditolak.
 */
export function installCamera(answers: (MediaStream | Error)[], { secure = true } = {}) {
  const getUserMedia = vi.fn<(constraints?: MediaStreamConstraints) => Promise<MediaStream>>(() => {
    const answer = answers.length > 1 ? answers.shift() : answers[0]
    if (answer === undefined) return Promise.reject(new Error('Tidak ada jawaban kamera'))
    return 'getTracks' in answer ? Promise.resolve(answer) : Promise.reject(answer)
  })
  vi.stubGlobal('isSecureContext', secure)
  Object.defineProperty(globalThis.navigator, 'mediaDevices', {
    configurable: true,
    value: { getUserMedia },
  })
  return getUserMedia
}

export function uninstallCamera() {
  Object.defineProperty(globalThis.navigator, 'mediaDevices', {
    configurable: true,
    value: undefined,
  })
}

/** jsdom tidak punya object URL; foto ditampilkan lewat URL tiruan yang dicatat. */
export function installObjectUrls() {
  const live = new Set<string>()
  let counter = 0
  vi.stubGlobal(
    'URL',
    class extends URL {
      static override createObjectURL() {
        counter += 1
        const url = `blob:test/${String(counter)}`
        live.add(url)
        return url
      }
      static override revokeObjectURL(url: string) {
        live.delete(url)
      }
    },
  )
  return { live }
}

export function jpeg(name: string) {
  return new Blob([name], { type: 'image/jpeg' })
}
