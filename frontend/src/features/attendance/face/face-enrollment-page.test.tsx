import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { fakeApi, json, problem, renderApp } from '@/test/fake-api'
import { employee } from '@/test/roles'

import {
  consent,
  consented,
  consentText,
  enrolled,
  enrollResult,
  notStarted,
  pose,
} from './face-fixtures'
import {
  fakeStream,
  installCamera,
  installObjectUrls,
  jpeg,
  uninstallCamera,
} from './face-test-media'
import type * as FrameModule from './frame'
import { captureJpeg } from './frame'

vi.mock('./frame', async (importOriginal) => ({
  ...(await importOriginal<typeof FrameModule>()),
  captureJpeg: vi.fn(),
  sampleFaceAreaLuma: vi.fn(() => 130),
}))

const STATUS = 'GET /api/v1/me/face-enrollments/status'
const TEXT = 'GET /api/v1/consent-texts/biometric'
const GRANT = 'POST /api/v1/me/consents'
const REVOKE = 'POST /api/v1/me/consents/biometric/revoke'
const UPLOAD = 'POST /api/v1/me/face-enrollments'
const PAGE = '/clock-in/daftar-wajah'

function faceApi(extra: Parameters<typeof fakeApi>[0] = {}) {
  return fakeApi({
    'GET /api/v1/auth/me': json(employee),
    [TEXT]: json(consentText),
    ...extra,
  })
}

beforeEach(() => {
  installObjectUrls()
  let count = 0
  vi.mocked(captureJpeg).mockImplementation(() => {
    count += 1
    return Promise.resolve(jpeg(`foto-${String(count)}`))
  })
})

afterEach(() => {
  uninstallCamera()
  vi.unstubAllGlobals()
})

async function captureAllPoses(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Nyalakan kamera' }))
  for (const name of ['Ambil foto depan', 'Ambil foto sedikit kiri', 'Ambil foto sedikit kanan']) {
    await user.click(await screen.findByRole('button', { name }))
  }
  await screen.findByRole('button', { name: 'Kirim 3 foto' })
}

describe('T04 Daftarkan wajah', () => {
  it('persetujuan wajib sebelum rekam: tanpa centang tidak ada request, lalu ke Rekam wajah', async () => {
    const api = faceApi({
      [STATUS]: [json(notStarted), json(consented)],
      [GRANT]: json(consent, 201),
    })
    const user = userEvent.setup()
    renderApp(PAGE)

    expect(await screen.findByRole('heading', { name: 'Daftarkan wajah' })).toBeInTheDocument()
    const stepper = await screen.findByRole('list', { name: 'Tahap pendaftaran wajah' })
    expect(within(stepper).getByText('Persetujuan').closest('li')).toHaveAttribute(
      'aria-current',
      'step',
    )
    expect(await screen.findByRole('heading', { name: consentText.title })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Nyalakan kamera' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Setuju dan lanjutkan' }))
    expect(screen.getByText('Centang persetujuan untuk melanjutkan.')).toBeInTheDocument()
    expect(api.calls(GRANT)).toBe(0)

    await user.click(screen.getByRole('checkbox', { name: consentText.agreement }))
    await user.click(screen.getByRole('button', { name: 'Setuju dan lanjutkan' }))

    expect(await screen.findByRole('button', { name: 'Nyalakan kamera' })).toBeInTheDocument()
    expect(api.lastBody(GRANT)).toEqual({
      kind: 'biometric',
      text_version: 'biometric-v1',
      accepted: true,
    })
    expect(within(stepper).getByText('Rekam wajah').closest('li')).toHaveAttribute(
      'aria-current',
      'step',
    )
  })

  it('versi teks basi (422): teks terbaru dimuat dan diminta setuju lagi', async () => {
    const v2 = { ...consentText, version: 'biometric-v2' }
    const api = faceApi({
      [STATUS]: json(notStarted),
      [TEXT]: [json(consentText), json(v2)],
      [GRANT]: () =>
        problem(422, 'invalid', { errors: [{ field: 'text_version', code: 'invalid' }] }),
    })
    const user = userEvent.setup()
    renderApp(PAGE)

    await user.click(await screen.findByRole('checkbox', { name: consentText.agreement }))
    await user.click(screen.getByRole('button', { name: 'Setuju dan lanjutkan' }))

    expect(await screen.findByText(/Teks persetujuan baru saja diperbarui/)).toBeInTheDocument()
    expect(await screen.findByText(/Versi biometric-v2/)).toBeInTheDocument()
    // Centang di-reset untuk versi baru.
    expect(screen.getByRole('checkbox', { name: consentText.agreement })).not.toBeChecked()
    expect(api.calls(GRANT)).toBe(1)
  })

  it('merekam 3 pose, mengirim satu multipart sekali saja, lalu "Wajah terdaftar"', async () => {
    installCamera([fakeStream().stream])
    let release: () => void = () => undefined
    const api = faceApi({
      [STATUS]: json(consented),
      [UPLOAD]: () =>
        new Promise<Response>((resolve) => {
          release = () => {
            resolve(Response.json(enrollResult, { status: 201 }))
          }
        }),
    })
    const user = userEvent.setup()
    renderApp(PAGE)

    await captureAllPoses(user)
    const send = screen.getByRole('button', { name: 'Kirim 3 foto' })
    await user.click(send)
    const pending = await screen.findByRole('button', { name: 'Mengirim dan memeriksa foto…' })
    expect(pending).toHaveAttribute('aria-busy', 'true')
    await user.click(pending)
    await waitFor(() => {
      expect(api.calls(UPLOAD)).toBe(1)
    })
    release()

    expect(await screen.findByRole('heading', { name: 'Wajah terdaftar' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Clock-in sekarang' })).toHaveAttribute(
      'href',
      '/clock-in',
    )
    expect(api.calls(UPLOAD)).toBe(1)
    const body = String(api.lastBody(UPLOAD))
    for (const part of ['front', 'left', 'right']) {
      expect(body).toContain(`name="${part}"`)
    }
    expect(body).toContain('Content-Type: image/jpeg')
  })

  it('422 per pose: alasan tampil, hanya pose gagal diulang, lalu kirim ulang ketiganya', async () => {
    installCamera([fakeStream().stream])
    const api = faceApi({
      [STATUS]: json(consented),
      [UPLOAD]: [
        () =>
          problem(422, 'validation', {
            errors: [{ field: 'left', code: 'too_dark' }],
            poses: [pose('front'), pose('left', ['too_dark', 'face_not_centered']), pose('right')],
          }),
        json(enrollResult, 201),
      ],
    })
    const user = userEvent.setup()
    renderApp(PAGE)

    await captureAllPoses(user)
    await user.click(screen.getByRole('button', { name: 'Kirim 3 foto' }))

    expect(
      await screen.findByRole('heading', { name: 'Ada foto yang perlu diulang' }),
    ).toBeInTheDocument()
    expect(screen.getByText(/Terlalu gelap\. Pindah ke tempat lebih terang/)).toBeInTheDocument()
    expect(screen.getByText(/Wajah tidak di tengah/)).toBeInTheDocument()
    expect(screen.getAllByText('Foto bagus')).toHaveLength(2)

    vi.mocked(captureJpeg).mockClear()
    await user.click(screen.getByRole('button', { name: 'Ulangi foto yang ditandai' }))
    expect(
      await screen.findByRole('heading', { name: 'Tolehkan wajah sedikit ke kiri Anda' }),
    ).toBeInTheDocument()
    await user.click(await screen.findByRole('button', { name: 'Ambil foto sedikit kiri' }))
    expect(captureJpeg).toHaveBeenCalledTimes(1)

    await user.click(await screen.findByRole('button', { name: 'Kirim 3 foto' }))
    expect(await screen.findByRole('heading', { name: 'Wajah terdaftar' })).toBeInTheDocument()
    expect(api.calls(UPLOAD)).toBe(2)
  })

  it('429: pesan batas percobaan, foto tetap ada, status dimuat ulang', async () => {
    installCamera([fakeStream().stream])
    const api = faceApi({
      [STATUS]: [
        json(consented),
        json({ ...consented, attempts_remaining: 0, attempts_reset_at: '2026-12-08T03:40:00Z' }),
      ],
      [UPLOAD]: () => problem(429, 'too_many_requests'),
    })
    const user = userEvent.setup()
    renderApp(PAGE)

    await captureAllPoses(user)
    await user.click(screen.getByRole('button', { name: 'Kirim 3 foto' }))

    expect(await screen.findByText(/Terlalu banyak percobaan pendaftaran/)).toBeInTheDocument()
    expect(await screen.findByText('Batas percobaan tercapai')).toBeInTheDocument()
    expect(screen.getByText(/Coba lagi mulai 10:40 WIB/)).toBeInTheDocument()
    expect(screen.getAllByRole('img')).toHaveLength(3)
    expect(screen.getByRole('button', { name: 'Kirim ulang' })).toBeInTheDocument()
    expect(api.calls(STATUS)).toBe(2)
  })

  it('status terdaftar: tanggal, kualitas, versi persetujuan, Clock-in sekarang, Daftar ulang', async () => {
    faceApi({ [STATUS]: json(enrolled) })
    const user = userEvent.setup()
    const view = renderApp(PAGE)

    const card = await screen.findByRole('region', { name: 'Status wajah' })
    expect(within(card).getByText('Wajah terdaftar')).toBeInTheDocument()
    expect(within(card).getByText('84/100')).toBeInTheDocument()
    expect(within(card).getByText(/Versi biometric-v1, disetujui 8 Des 2026/)).toBeInTheDocument()
    expect(within(card).getByRole('link', { name: 'Clock-in sekarang' })).toBeInTheDocument()
    expect(await seriousAxeFindings(view.container)).toEqual([])

    await user.click(within(card).getByRole('button', { name: 'Daftar ulang' }))
    expect(await screen.findByRole('button', { name: 'Nyalakan kamera' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Batal daftar ulang' }))
    expect(await screen.findByRole('region', { name: 'Status wajah' })).toBeInTheDocument()
  })

  it('teks persetujuan berganti versi: daftar ulang meminta persetujuan versi terbaru', async () => {
    faceApi({
      [STATUS]: json({ ...enrolled, current_text_version: 'biometric-v2' }),
      [TEXT]: json({ ...consentText, version: 'biometric-v2' }),
    })
    const user = userEvent.setup()
    renderApp(PAGE)

    const card = await screen.findByRole('region', { name: 'Status wajah' })
    expect(within(card).getByText(/Teks persetujuan sudah diperbarui/)).toBeInTheDocument()
    await user.click(within(card).getByRole('button', { name: 'Daftar ulang' }))
    expect(
      await screen.findByText(/Teks persetujuan diperbarui sejak Anda menyetujuinya/),
    ).toBeInTheDocument()
    expect(screen.getByText(/Versi biometric-v2/)).toBeInTheDocument()
  })

  it('cabut persetujuan: dialog menyebut wajah dihapus dan clock-in wajah nonaktif', async () => {
    const api = faceApi({
      [STATUS]: [json(enrolled), json(notStarted)],
      [REVOKE]: json({ ...consent, revoked_at: '2026-12-08T04:00:00Z' }),
    })
    const user = userEvent.setup()
    renderApp(PAGE)

    await user.click(await screen.findByRole('button', { name: 'Cabut persetujuan' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Cabut persetujuan data wajah?' })
    expect(dialog).toHaveTextContent(
      'Data wajah Anda dihapus permanen dan clock-in dengan wajah dinonaktifkan.',
    )
    expect(dialog).toHaveTextContent(/absen manual yang disetujui atasan/)
    expect(within(dialog).getByRole('button', { name: 'Batal' })).toHaveFocus()

    await user.click(within(dialog).getByRole('button', { name: 'Batal' }))
    expect(api.calls(REVOKE)).toBe(0)

    await user.click(screen.getByRole('button', { name: 'Cabut persetujuan' }))
    await user.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', {
        name: 'Cabut dan hapus wajah',
      }),
    )

    expect(
      await screen.findByText('Persetujuan dicabut. Data wajah Anda sudah dihapus.'),
    ).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: consentText.title })).toBeInTheDocument()
    expect(api.calls(REVOKE)).toBe(1)
  })

  it('cabut gagal: dialog tetap terbuka dengan pesan', async () => {
    faceApi({ [STATUS]: json(enrolled), [REVOKE]: () => problem(500, 'internal') })
    const user = userEvent.setup()
    renderApp(PAGE)

    await user.click(await screen.findByRole('button', { name: 'Cabut persetujuan' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Cabut dan hapus wajah' }))
    expect(await within(dialog).findByRole('alert')).toBeInTheDocument()
    expect(screen.getByRole('alertdialog')).toBeInTheDocument()
  })

  it('akun tanpa karyawan tertaut (403): pesan jelas, bukan error umum', async () => {
    faceApi({ [STATUS]: () => problem(403, 'forbidden') })
    renderApp(PAGE)
    expect(
      await screen.findByRole('heading', { name: 'Akun belum tertaut ke data karyawan' }),
    ).toBeInTheDocument()
  })

  it('gagal memuat status: Coba lagi memuat ulang', async () => {
    const api = faceApi({ [STATUS]: [() => problem(500, 'internal'), json(enrolled)] })
    const user = userEvent.setup()
    renderApp(PAGE)
    await user.click(await screen.findByRole('button', { name: 'Coba lagi' }))
    expect(await screen.findByRole('region', { name: 'Status wajah' })).toBeInTheDocument()
    expect(api.calls(STATUS)).toBe(2)
  })

  it('menu Clock-in membuka Daftarkan wajah selama wajah belum terdaftar', async () => {
    faceApi({ [STATUS]: json(notStarted) })
    const view = renderApp('/clock-in')
    expect(await screen.findByRole('heading', { name: 'Daftarkan wajah' })).toBeInTheDocument()
    expect(view.router.state.location.pathname).toBe(PAGE)
  })

  it('menu Clock-in tetap di /clock-in bila wajah sudah terdaftar', async () => {
    faceApi({ [STATUS]: json(enrolled) })
    const view = renderApp('/clock-in')
    expect(await screen.findByRole('heading', { name: 'Clock-in' })).toBeInTheDocument()
    expect(view.router.state.location.pathname).toBe('/clock-in')
  })

  it('tanpa temuan axe serius di langkah persetujuan', async () => {
    faceApi({ [STATUS]: json(notStarted) })
    const view = renderApp(PAGE)
    await screen.findByRole('heading', { name: consentText.title })
    expect(await seriousAxeFindings(view.container)).toEqual([])
  })
})
