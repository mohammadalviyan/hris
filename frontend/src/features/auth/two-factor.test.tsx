import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { fakeApi, json, me, problem, renderApp, unauthorized } from '@/test/fake-api'

const RECOVERY_CODES = Array.from({ length: 10 }, (_, index) => `kode-${index}-abcd`)
const SETUP = {
  secret: 'JBSWY3DPEHPK3PXPJBSW',
  otpauth_uri: 'otpauth://totp/HRIS:siti?secret=JBSWY3DPEHPK3PXPJBSW',
  qr_code: 'data:image/png;base64,AAAA',
}
const verified = () => new Response(null, { status: 204 })
const wrongCode = (field: string) => () =>
  problem(422, 'validation', { errors: [{ field, code: 'invalid', message: 'Kode salah.' }] })

describe('A01 langkah 2FA', () => {
  it('kode benar: masuk ke next dan memakai input one-time-code', async () => {
    const api = fakeApi({
      'POST /api/v1/auth/2fa/verify': verified,
      'GET /api/v1/auth/me': json(me),
    })
    const user = userEvent.setup()
    const { router } = renderApp('/masuk/verifikasi?next=%2F%3Ftab%3Dpayroll')

    const code = await screen.findByLabelText('Kode verifikasi')
    expect(code).toHaveAttribute('autocomplete', 'one-time-code')
    expect(code).toHaveAttribute('inputmode', 'numeric')
    await user.type(code, '123 456')
    await user.click(screen.getByRole('button', { name: 'Verifikasi kode' }))

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(router.state.location.href).toBe('/?tab=payroll')
    expect(api.lastBody('POST /api/v1/auth/2fa/verify')).toEqual({ code: '123456' })
  })

  it('kode salah: pesan di bawah field, kode dikosongkan, fokus kembali ke field', async () => {
    fakeApi({ 'POST /api/v1/auth/2fa/verify': wrongCode('code') })
    const user = userEvent.setup()
    renderApp('/masuk/verifikasi')

    const code = await screen.findByLabelText('Kode verifikasi')
    await user.type(code, '000000')
    await user.click(screen.getByRole('button', { name: 'Verifikasi kode' }))

    expect(await screen.findByText(/Kode salah atau sudah kedaluwarsa/)).toBeInTheDocument()
    expect(code).toHaveValue('')
    expect(code).toHaveFocus()
    expect(code).toHaveAttribute('aria-invalid', 'true')
  })

  it('kode kurang dari 6 digit ditolak sebelum dikirim', async () => {
    const api = fakeApi({})
    const user = userEvent.setup()
    renderApp('/masuk/verifikasi')

    await user.type(await screen.findByLabelText('Kode verifikasi'), '123')
    await user.click(screen.getByRole('button', { name: 'Verifikasi kode' }))

    expect(screen.getByLabelText('Kode verifikasi')).toHaveAccessibleDescription(
      /Masukkan 6 digit kode/,
    )
    expect(api.calls('POST /api/v1/auth/2fa/verify')).toBe(0)
  })

  it('Pakai kode pemulihan mengganti field dan mengirim recovery_code', async () => {
    const api = fakeApi({
      'POST /api/v1/auth/2fa/verify': verified,
      'GET /api/v1/auth/me': json(me),
    })
    const user = userEvent.setup()
    renderApp('/masuk/verifikasi')

    await user.click(await screen.findByRole('button', { name: 'Pakai kode pemulihan' }))
    const recovery = screen.getByLabelText('Kode pemulihan')
    expect(recovery).toHaveFocus()
    expect(screen.queryByLabelText('Kode verifikasi')).not.toBeInTheDocument()

    await user.type(recovery, 'k7m2q-9xw4d')
    await user.click(screen.getByRole('button', { name: 'Verifikasi kode' }))

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(api.lastBody('POST /api/v1/auth/2fa/verify')).toEqual({ recovery_code: 'k7m2q-9xw4d' })
  })

  it('sesi login sementara habis: arahkan kembali ke halaman masuk', async () => {
    fakeApi({ 'POST /api/v1/auth/2fa/verify': unauthorized })
    const user = userEvent.setup()
    renderApp('/masuk/verifikasi')

    await user.type(await screen.findByLabelText('Kode verifikasi'), '123456')
    await user.click(screen.getByRole('button', { name: 'Verifikasi kode' }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Sesi masuk Anda sudah berakhir')
    expect(within(alert).getByRole('link', { name: 'Kembali ke halaman masuk' })).toHaveAttribute(
      'href',
      '/masuk',
    )
  })
})

describe('A01 setup 2FA wajib', () => {
  async function enable(user: ReturnType<typeof userEvent.setup>) {
    await user.type(await screen.findByLabelText('Kode verifikasi'), '654321')
    await user.click(screen.getByRole('button', { name: 'Aktifkan verifikasi dua langkah' }))
    return screen.findByRole('heading', { name: 'Simpan kode pemulihan' })
  }

  it('menampilkan QR dan kunci teks yang bisa disalin', async () => {
    fakeApi({ 'POST /api/v1/auth/2fa/setup': json(SETUP) })
    const user = userEvent.setup()
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
    renderApp('/masuk/aktifkan-2fa')

    const qr = await screen.findByRole('img', { name: /Kode QR/ })
    expect(qr).toHaveAttribute('src', SETUP.qr_code)
    expect(screen.getByLabelText('Kunci rahasia')).toHaveTextContent('JBSW Y3DP EHPK 3PXP JBSW')

    await user.click(screen.getByRole('button', { name: 'Salin kunci' }))
    expect(writeText).toHaveBeenCalledWith(SETUP.secret)
    expect(await screen.findByText('Kunci disalin.')).toBeInTheDocument()
  })

  it('setup gagal dimuat: error dengan Coba lagi', async () => {
    const api = fakeApi({
      'POST /api/v1/auth/2fa/setup': [() => problem(500, 'internal'), json(SETUP)],
    })
    const user = userEvent.setup()
    renderApp('/masuk/aktifkan-2fa')

    expect(await screen.findByRole('alert')).toHaveTextContent('Terjadi gangguan di server')
    await user.click(screen.getByRole('button', { name: 'Coba lagi' }))

    expect(await screen.findByRole('img', { name: /Kode QR/ })).toBeInTheDocument()
    expect(api.calls('POST /api/v1/auth/2fa/setup')).toBe(2)
  })

  it('kode salah saat aktivasi: pesan di bawah field dan kode dikosongkan', async () => {
    fakeApi({
      'POST /api/v1/auth/2fa/setup': json(SETUP),
      'POST /api/v1/auth/2fa/enable': wrongCode('code'),
    })
    const user = userEvent.setup()
    renderApp('/masuk/aktifkan-2fa')

    await user.type(await screen.findByLabelText('Kode verifikasi'), '111111')
    await user.click(screen.getByRole('button', { name: 'Aktifkan verifikasi dua langkah' }))

    expect(await screen.findByText(/Kode salah\. Pastikan jam ponsel/)).toBeInTheDocument()
    expect(screen.getByLabelText('Kode verifikasi')).toHaveValue('')
  })

  it('10 kode pemulihan tampil sekali, bisa disalin dan diunduh, wajib dicentang', async () => {
    const api = fakeApi({
      'POST /api/v1/auth/2fa/setup': json(SETUP),
      'POST /api/v1/auth/2fa/enable': json({ recovery_codes: RECOVERY_CODES }),
      'GET /api/v1/auth/me': json(me),
    })
    const user = userEvent.setup()
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
    const createObjectURL = vi.fn(() => 'blob:kode')
    const revokeObjectURL = vi.fn()
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL, revokeObjectURL }))
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const { router } = renderApp('/masuk/aktifkan-2fa?next=%2F%3Ftab%3Dpayroll')

    const heading = await enable(user)
    expect(heading).toHaveFocus()
    expect(api.lastBody('POST /api/v1/auth/2fa/enable')).toEqual({ code: '654321' })

    const list = screen.getByRole('list', { name: 'Kode pemulihan' })
    expect(
      within(list)
        .getAllByRole('listitem')
        .map((item) => item.textContent),
    ).toEqual(RECOVERY_CODES)

    await user.click(screen.getByRole('button', { name: 'Salin kode' }))
    expect(writeText).toHaveBeenCalledWith(RECOVERY_CODES.join('\n'))
    expect(await screen.findByText('10 kode pemulihan disalin.')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Unduh kode' }))
    expect(createObjectURL).toHaveBeenCalledTimes(1)
    expect(click).toHaveBeenCalledTimes(1)
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:kode')

    await user.click(screen.getByRole('button', { name: 'Lanjut ke aplikasi' }))
    const checkbox = screen.getByRole('checkbox', { name: 'Saya sudah menyimpan kode pemulihan' })
    expect(checkbox).toHaveFocus()
    expect(checkbox).toHaveAccessibleDescription(/Centang setelah Anda menyimpan/)
    expect(router.state.location.pathname).toBe('/masuk/aktifkan-2fa')

    await user.click(checkbox)
    await user.click(screen.getByRole('button', { name: 'Lanjut ke aplikasi' }))

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(router.state.location.href).toBe('/?tab=payroll')
  })

  it('kode pemulihan tidak tampil lagi setelah halaman dibuka ulang', async () => {
    const api = fakeApi({
      'POST /api/v1/auth/2fa/setup': json(SETUP),
      'POST /api/v1/auth/2fa/enable': json({ recovery_codes: RECOVERY_CODES }),
      'GET /api/v1/auth/me': json(me),
    })
    const user = userEvent.setup()
    const { router } = renderApp('/masuk/aktifkan-2fa')

    await enable(user)
    await router.navigate({ to: '/masuk' })
    await router.navigate({ to: '/masuk/aktifkan-2fa' })

    expect(
      await screen.findByRole('heading', { name: 'Aktifkan verifikasi dua langkah' }),
    ).toBeInTheDocument()
    expect(screen.queryByText(RECOVERY_CODES[0] ?? '')).not.toBeInTheDocument()
    expect(api.calls('POST /api/v1/auth/2fa/enable')).toBe(1)
  })
})
