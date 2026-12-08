import { CameraError, classifyCameraError, openFrontCamera, stopStream } from './camera'
import { assessLight, fitWithin, meanLuma } from './frame'
import { domError, fakeStream, installCamera, uninstallCamera } from './face-test-media'

afterEach(() => {
  uninstallCamera()
  vi.unstubAllGlobals()
})

describe('classifyCameraError', () => {
  it.each([
    ['NotAllowedError', 'denied'],
    ['SecurityError', 'insecure'],
    ['NotFoundError', 'not-found'],
    ['OverconstrainedError', 'not-found'],
    ['NotReadableError', 'in-use'],
    ['AbortError', 'in-use'],
    ['WeirdError', 'unknown'],
  ])('%s → %s', (name, kind) => {
    expect(classifyCameraError(domError(name))).toBe(kind)
  })
})

describe('openFrontCamera', () => {
  it('menolak di alamat yang tidak aman tanpa meminta izin', async () => {
    const getUserMedia = installCamera([fakeStream().stream], { secure: false })
    await expect(openFrontCamera()).rejects.toMatchObject({ kind: 'insecure' })
    expect(getUserMedia).not.toHaveBeenCalled()
  })

  it('menolak bila browser tidak punya getUserMedia', async () => {
    vi.stubGlobal('isSecureContext', true)
    uninstallCamera()
    await expect(openFrontCamera()).rejects.toMatchObject({ kind: 'unsupported' })
  })

  it('meminta kamera depan tanpa audio', async () => {
    const { stream } = fakeStream()
    const getUserMedia = installCamera([stream])
    await expect(openFrontCamera()).resolves.toBe(stream)
    expect(getUserMedia.mock.calls[0]).toMatchObject([
      { audio: false, video: { facingMode: 'user' } },
    ])
  })

  it('mencoba kamera apa pun bila kamera depan tidak ada', async () => {
    const { stream } = fakeStream()
    const getUserMedia = installCamera([domError('OverconstrainedError'), stream])
    await expect(openFrontCamera()).resolves.toBe(stream)
    expect(getUserMedia).toHaveBeenLastCalledWith({ audio: false, video: true })
  })

  it('membungkus penolakan izin sebagai CameraError denied', async () => {
    installCamera([domError('NotAllowedError')])
    const error = await openFrontCamera().catch((caught: unknown) => caught)
    expect(error).toBeInstanceOf(CameraError)
    expect(error).toMatchObject({ kind: 'denied' })
  })
})

it('stopStream mematikan semua track dan aman untuk null', () => {
  const { stream, track } = fakeStream()
  stopStream(stream)
  stopStream(null)
  expect(track.stopped()).toBe(true)
})

describe('cek cahaya', () => {
  it('menghitung rata-rata luma RGBA', () => {
    const pixels = new Uint8ClampedArray([255, 255, 255, 255, 0, 0, 0, 255])
    expect(meanLuma(pixels)).toBeCloseTo(127.5, 0)
    expect(meanLuma(new Uint8ClampedArray())).toBe(0)
  })

  it('menggolongkan gelap, terang, dan cukup', () => {
    expect(assessLight(30)).toBe('dark')
    expect(assessLight(240)).toBe('bright')
    expect(assessLight(130)).toBe('ok')
  })

  it('memperkecil foto ke sisi terpanjang tanpa memperbesar', () => {
    expect(fitWithin(1920, 1080, 1280)).toEqual({ width: 1280, height: 720 })
    expect(fitWithin(640, 480, 1280)).toEqual({ width: 640, height: 480 })
  })
})
