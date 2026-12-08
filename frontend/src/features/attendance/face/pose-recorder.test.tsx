import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'

import { seriousAxeFindings } from '@/test/axe'

import {
  domError,
  fakeStream,
  installCamera,
  installObjectUrls,
  jpeg,
  uninstallCamera,
} from './face-test-media'
import type * as FrameModule from './frame'
import { captureJpeg, sampleFaceAreaLuma } from './frame'
import { type PosePhotos, PoseRecorder, type PoseResults } from './pose-recorder'
import type { PoseId } from './poses'

vi.mock('./frame', async (importOriginal) => ({
  ...(await importOriginal<typeof FrameModule>()),
  captureJpeg: vi.fn(),
  sampleFaceAreaLuma: vi.fn(),
}))

const captureMock = vi.mocked(captureJpeg)
const lumaMock = vi.mocked(sampleFaceAreaLuma)

function Harness({
  initialPhotos = {},
  initialResults = {},
  onSubmit = () => undefined,
}: {
  readonly initialPhotos?: PosePhotos
  readonly initialResults?: PoseResults
  readonly onSubmit?: () => void
}) {
  const [photos, setPhotos] = useState<PosePhotos>(initialPhotos)
  const [results, setResults] = useState<PoseResults>(initialResults)
  const without = <T extends object>(value: T, pose: PoseId) =>
    Object.fromEntries(Object.entries(value).filter(([key]) => key !== pose)) as T
  return (
    <PoseRecorder
      photos={photos}
      results={results}
      onCapture={(pose, photo) => {
        setPhotos((previous) => ({ ...previous, [pose]: photo }))
      }}
      onRetake={(pose) => {
        setPhotos((previous) => without(previous, pose))
        setResults((previous) => without(previous, pose))
      }}
      onSubmit={onSubmit}
      submitting={false}
    />
  )
}

const allPhotos: PosePhotos = { front: jpeg('a'), left: jpeg('b'), right: jpeg('c') }

beforeEach(() => {
  installObjectUrls()
  let count = 0
  captureMock.mockImplementation(() => {
    count += 1
    return Promise.resolve(jpeg(`foto-${String(count)}`))
  })
  lumaMock.mockReturnValue(130)
})

afterEach(() => {
  uninstallCamera()
  vi.unstubAllGlobals()
  captureMock.mockReset()
  lumaMock.mockReset()
})

async function turnOnCamera(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Nyalakan kamera' }))
  return screen.findByLabelText('Pratinjau kamera depan')
}

describe('PoseRecorder', () => {
  it('meminta izin kamera hanya setelah pengguna mengetuk Nyalakan kamera', async () => {
    const user = userEvent.setup()
    const getUserMedia = installCamera([fakeStream().stream])
    render(<Harness />)
    expect(screen.getByRole('heading', { name: 'Lihat lurus ke kamera' })).toBeInTheDocument()
    expect(getUserMedia).not.toHaveBeenCalled()
    await turnOnCamera(user)
    expect(getUserMedia).toHaveBeenCalledTimes(1)
  })

  it.each([
    [domError('NotAllowedError'), 'Izin kamera ditolak', true],
    [domError('NotReadableError'), 'Kamera sedang dipakai aplikasi lain', true],
    [domError('NotFoundError'), 'Kamera tidak ditemukan', true],
  ])('menampilkan pemulihan untuk %s', async (error, title, retry) => {
    const user = userEvent.setup()
    installCamera([error])
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: 'Nyalakan kamera' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent(title)
    expect(within(alert).queryByRole('button', { name: 'Coba lagi' }) !== null).toBe(retry)
  })

  it('di alamat tidak aman menjelaskan https tanpa tombol Coba lagi', async () => {
    const user = userEvent.setup()
    const getUserMedia = installCamera([fakeStream().stream], { secure: false })
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: 'Nyalakan kamera' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Kamera hanya bisa dipakai di alamat aman')
    expect(alert).toHaveTextContent('https://')
    expect(within(alert).queryByRole('button')).not.toBeInTheDocument()
    expect(getUserMedia).not.toHaveBeenCalled()
  })

  it('Coba lagi setelah izin ditolak menyalakan kamera bila izin sudah diberikan', async () => {
    const user = userEvent.setup()
    installCamera([domError('NotAllowedError'), fakeStream().stream])
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: 'Nyalakan kamera' }))
    await user.click(await screen.findByRole('button', { name: 'Coba lagi' }))
    expect(await screen.findByLabelText('Pratinjau kamera depan')).toBeInTheDocument()
  })

  it('merekam 3 pose berurutan, mengumumkan tiap pose, lalu mematikan kamera saat tinjau', async () => {
    const user = userEvent.setup()
    const { stream, track } = fakeStream()
    installCamera([stream])
    const onSubmit = vi.fn()
    render(<Harness onSubmit={onSubmit} />)
    await turnOnCamera(user)

    expect(screen.getByText('Pose 1 dari 3: lihat lurus ke kamera')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ambil foto depan' }))
    expect(
      await screen.findByText('Pose 2 dari 3: tolehkan wajah sedikit ke kiri Anda'),
    ).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ambil foto sedikit kiri' }))
    await user.click(await screen.findByRole('button', { name: 'Ambil foto sedikit kanan' }))

    const heading = await screen.findByRole('heading', { name: 'Periksa foto Anda' })
    expect(heading).toHaveFocus()
    expect(screen.getByText('Ketiga foto sudah diambil. Periksa, lalu kirim.')).toBeInTheDocument()
    expect(captureMock).toHaveBeenCalledTimes(3)
    expect(screen.getAllByRole('img')).toHaveLength(3)
    expect(track.stopped()).toBe(true)

    await user.click(screen.getByRole('button', { name: 'Kirim 3 foto' }))
    expect(onSubmit).toHaveBeenCalledTimes(1)
  })

  it('menampilkan petunjuk cahaya dari piksel video', async () => {
    const user = userEvent.setup()
    lumaMock.mockReturnValue(20)
    installCamera([fakeStream().stream])
    render(<Harness />)
    await turnOnCamera(user)
    expect(await screen.findByText('Terlalu gelap', {}, { timeout: 2000 })).toBeInTheDocument()
    expect(screen.getByText(/Pindah ke tempat lebih terang/)).toBeInTheDocument()
  })

  it('menampilkan alasan penolakan server dan hanya mengulang pose yang gagal', async () => {
    const user = userEvent.setup()
    const getUserMedia = installCamera([fakeStream().stream])
    render(
      <Harness
        initialPhotos={allPhotos}
        initialResults={{
          front: { accepted: true },
          left: { accepted: false, message: 'Wajah terlalu gelap. Cari tempat lebih terang.' },
          right: { accepted: true },
        }}
      />,
    )
    expect(screen.getByRole('heading', { name: 'Ada foto yang perlu diulang' })).toBeInTheDocument()
    expect(screen.getByText('Wajah terlalu gelap. Cari tempat lebih terang.')).toBeInTheDocument()
    expect(screen.getAllByText('Foto bagus')).toHaveLength(2)
    expect(screen.queryByRole('button', { name: 'Kirim 3 foto' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Ulangi foto sedikit kiri' }))
    expect(
      await screen.findByRole('heading', { name: 'Tolehkan wajah sedikit ke kiri Anda' }),
    ).toHaveFocus()
    // Izin belum pernah diberikan di halaman ini: kamera menunggu ketukan.
    expect(getUserMedia).not.toHaveBeenCalled()
    await turnOnCamera(user)
    await user.click(screen.getByRole('button', { name: 'Ambil foto sedikit kiri' }))

    expect(await screen.findByRole('heading', { name: 'Periksa foto Anda' })).toBeInTheDocument()
    expect(captureMock).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('button', { name: 'Kirim 3 foto' })).toBeInTheDocument()
  })

  it('menyalakan kamera lagi otomatis saat mengulang pose setelah izin diberikan', async () => {
    const user = userEvent.setup()
    const first = fakeStream()
    const second = fakeStream()
    const getUserMedia = installCamera([first.stream, second.stream])
    render(<Harness />)
    await turnOnCamera(user)
    for (const name of [
      'Ambil foto depan',
      'Ambil foto sedikit kiri',
      'Ambil foto sedikit kanan',
    ]) {
      await user.click(await screen.findByRole('button', { name }))
    }
    await user.click(await screen.findByRole('button', { name: 'Ulangi foto depan' }))
    expect(await screen.findByLabelText('Pratinjau kamera depan')).toBeInTheDocument()
    expect(getUserMedia).toHaveBeenCalledTimes(2)
  })

  it('mematikan kamera dan mencabut object URL saat dilepas', async () => {
    const user = userEvent.setup()
    const { stream, track } = fakeStream()
    installCamera([stream])
    const view = render(<Harness />)
    await turnOnCamera(user)
    view.unmount()
    expect(track.stopped()).toBe(true)

    const urls = installObjectUrls()
    const review = render(<Harness initialPhotos={allPhotos} />)
    await waitFor(() => {
      expect(urls.live.size).toBe(3)
    })
    review.unmount()
    expect(urls.live.size).toBe(0)
  })

  it('memberi tahu bila kamera berhenti sendiri', async () => {
    const user = userEvent.setup()
    const { stream, track } = fakeStream()
    installCamera([stream])
    render(<Harness />)
    await turnOnCamera(user)
    track.end()
    expect(await screen.findByRole('alert')).toHaveTextContent('Kamera berhenti')
  })

  it('tanpa temuan axe serius saat merekam dan meninjau', async () => {
    const user = userEvent.setup()
    installCamera([fakeStream().stream])
    const view = render(<Harness />)
    await turnOnCamera(user)
    expect(await seriousAxeFindings(view.container)).toEqual([])
    view.unmount()
    const review = render(
      <Harness
        initialPhotos={allPhotos}
        initialResults={{ left: { accepted: false, message: 'Wajah tidak terlihat utuh.' } }}
      />,
    )
    expect(await seriousAxeFindings(review.container)).toEqual([])
  })
})
