import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { CSRF_HEADER } from '@/api/client'
import { fakeApi, json, me, problem, renderApp, unauthorized } from '@/test/fake-api'

const EMAIL = 'siti.nurhaliza@nusantara.co.id'
const PASSWORD = 'kopi-tubruk-pagi'

async function fillLogin(user: ReturnType<typeof userEvent.setup>, remember = false) {
  await user.type(await screen.findByLabelText('Email kerja'), EMAIL)
  await user.type(screen.getByLabelText('Password'), PASSWORD)
  if (remember) await user.click(screen.getByRole('checkbox', { name: 'Ingat saya' }))
  await user.click(screen.getByRole('button', { name: 'Masuk' }))
}

describe('route guard', () => {
  it('mengarahkan pengguna yang belum login ke /masuk dengan next', async () => {
    fakeApi({ 'GET /api/v1/auth/me': unauthorized })
    const { router } = renderApp('/?tab=cuti')

    expect(await screen.findByRole('heading', { name: 'Masuk ke akun Anda' })).toBeInTheDocument()
    expect(screen.getByText('PT Nusantara Teknologi')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/masuk')
    expect(router.state.location.search).toEqual({ next: '/?tab=cuti' })
  })

  it('menampilkan halaman setelah login bila sesi masih ada', async () => {
    fakeApi({ 'GET /api/v1/auth/me': json(me) })
    renderApp('/')

    expect(
      await screen.findByRole('heading', { name: 'Selamat datang, Siti Nurhaliza' }),
    ).toBeInTheDocument()
  })

  it('meneruskan pengguna yang sudah login dari /masuk ke next', async () => {
    fakeApi({ 'GET /api/v1/auth/me': json(me) })
    const { router } = renderApp('/masuk?next=%2F')

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
  })

  it('menampilkan "Perusahaan tidak ditemukan" untuk subdomain yang tidak dikenal', async () => {
    fakeApi({
      'GET /api/v1/auth/tenant': () => problem(404, 'not-found'),
      'GET /api/v1/auth/me': () => problem(404, 'not-found'),
    })
    renderApp('/masuk')

    expect(
      await screen.findByRole('heading', { name: 'Perusahaan tidak ditemukan' }),
    ).toBeInTheDocument()
  })

  it('menampilkan error dengan Coba lagi bila sesi tidak dapat diperiksa', async () => {
    const api = fakeApi({
      'GET /api/v1/auth/me': [() => Promise.reject(new TypeError('offline')), json(me)],
    })
    const user = userEvent.setup()
    renderApp('/')

    expect(await screen.findByRole('alert')).toHaveTextContent('Tidak dapat terhubung ke server')
    await user.click(screen.getByRole('button', { name: 'Coba lagi' }))

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(api.calls('GET /api/v1/auth/me')).toBe(2)
  })
})

describe('A01 login', () => {
  it('login selesai: mengirim CSRF + body, lalu kembali ke next', async () => {
    const api = fakeApi({
      'GET /api/v1/auth/me': [unauthorized, json(me)],
      'POST /api/v1/auth/login': json({ next: 'done' }),
    })
    const user = userEvent.setup()
    const { router } = renderApp('/masuk?next=%2F%3Ftab%3Dcuti')

    await fillLogin(user, true)

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(router.state.location.href).toBe('/?tab=cuti')
    expect(api.lastBody('POST /api/v1/auth/login')).toEqual({
      email: EMAIL,
      password: PASSWORD,
      remember: true,
    })
    const login = api.requests.find((request) => request.path === '/api/v1/auth/login')
    expect(login?.headers.get(CSRF_HEADER)).toMatch(/^[A-Za-z0-9_-]{43}$/)
  })

  it('validasi di browser: pesan di bawah field dan fokus ke error pertama', async () => {
    const api = fakeApi({ 'GET /api/v1/auth/me': unauthorized })
    const user = userEvent.setup()
    renderApp('/masuk')

    await user.click(await screen.findByRole('button', { name: 'Masuk' }))

    const email = screen.getByLabelText('Email kerja')
    expect(email).toHaveAccessibleDescription('Isi email kerja Anda.')
    expect(screen.getByLabelText('Password')).toHaveAccessibleDescription('Isi password Anda.')
    expect(email).toHaveFocus()
    expect(email).toHaveAttribute('autocomplete', 'username')
    expect(screen.getByLabelText('Password')).toHaveAttribute('autocomplete', 'current-password')
    expect(api.calls('POST /api/v1/auth/login')).toBe(0)
  })

  it('email atau password salah: pesan di atas form, email tetap, password dikosongkan', async () => {
    fakeApi({
      'GET /api/v1/auth/me': unauthorized,
      'POST /api/v1/auth/login': () => problem(401, 'invalid-credentials'),
    })
    const user = userEvent.setup()
    renderApp('/masuk')

    await fillLogin(user)

    expect(await screen.findByRole('alert')).toHaveTextContent('Email atau password salah')
    expect(screen.getByLabelText('Email kerja')).toHaveValue(EMAIL)
    expect(screen.getByLabelText('Password')).toHaveValue('')
    expect(screen.getByLabelText('Password')).toHaveFocus()
  })

  it('akun terkunci: menjelaskan jam buka otomatis dan jalan lewat reset password', async () => {
    const until = new Date(2026, 11, 6, 10, 42)
    fakeApi({
      'GET /api/v1/auth/me': unauthorized,
      'POST /api/v1/auth/login': () =>
        problem(423, 'account-locked', { locked_until: until.toISOString() }),
    })
    const user = userEvent.setup()
    renderApp('/masuk')

    await fillLogin(user)

    const heading = await screen.findByRole('heading', { name: 'Akun dikunci sementara' })
    expect(heading).toHaveFocus()
    expect(screen.getByText(/Tunggu sampai pukul 10:42/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Atur ulang password' })).toHaveAttribute(
      'href',
      '/lupa-password',
    )
  })

  it('error jaringan: banner Coba lagi, isian tidak hilang, kirim ulang berhasil', async () => {
    const api = fakeApi({
      'GET /api/v1/auth/me': [unauthorized, json(me)],
      'POST /api/v1/auth/login': [
        () => Promise.reject(new TypeError('Failed to fetch')),
        json({ next: 'done' }),
      ],
    })
    const user = userEvent.setup()
    renderApp('/masuk')

    await fillLogin(user)

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Tidak dapat terhubung ke server')
    expect(screen.getByLabelText('Email kerja')).toHaveValue(EMAIL)
    expect(screen.getByLabelText('Password')).toHaveValue(PASSWORD)

    await user.click(screen.getByRole('button', { name: 'Coba lagi' }))

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(api.calls('POST /api/v1/auth/login')).toBe(2)
  })

  it('tombol tidak dinonaktifkan dan menampilkan status saat memeriksa akun', async () => {
    let release: (response: Response) => void = () => undefined
    fakeApi({
      'GET /api/v1/auth/me': [unauthorized, json(me)],
      'POST /api/v1/auth/login': () =>
        new Promise<Response>((resolve) => {
          release = resolve
        }),
    })
    const user = userEvent.setup()
    renderApp('/masuk')

    await fillLogin(user)

    const button = await screen.findByRole('button', { name: 'Memeriksa akun…' })
    expect(button).toBeEnabled()
    expect(button).toHaveAttribute('aria-busy', 'true')
    release(Response.json({ next: 'done' }))
    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
  })

  it('mfa_verify mengarah ke langkah 2FA dengan next', async () => {
    fakeApi({
      'GET /api/v1/auth/me': unauthorized,
      'POST /api/v1/auth/login': json({ next: 'mfa_verify' }),
    })
    const user = userEvent.setup()
    const { router } = renderApp('/masuk?next=%2Fpayroll')

    await fillLogin(user)

    expect(
      await screen.findByRole('heading', { name: 'Verifikasi dua langkah' }),
    ).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/masuk/verifikasi')
    expect(router.state.location.search).toEqual({ next: '/payroll' })
  })

  it('mfa_setup mengarah ke setup 2FA wajib', async () => {
    fakeApi({
      'GET /api/v1/auth/me': unauthorized,
      'POST /api/v1/auth/login': json({ next: 'mfa_setup' }),
      'POST /api/v1/auth/2fa/setup': json({
        secret: 'JBSWY3DPEHPK3PXP',
        otpauth_uri: 'otpauth://totp/HRIS:siti?secret=JBSWY3DPEHPK3PXP',
        qr_code: 'data:image/png;base64,AAAA',
      }),
    })
    const user = userEvent.setup()
    const { router } = renderApp('/masuk')

    await fillLogin(user)

    expect(
      await screen.findByRole('heading', { name: 'Aktifkan verifikasi dua langkah' }),
    ).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/masuk/aktifkan-2fa')
  })

  it('mengabaikan next yang menunjuk ke situs lain', async () => {
    fakeApi({
      'GET /api/v1/auth/me': [unauthorized, json(me)],
      'POST /api/v1/auth/login': json({ next: 'done' }),
    })
    const user = userEvent.setup()
    const { router } = renderApp('/masuk?next=%2F%2Fevil.example')

    await fillLogin(user)

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(router.state.location.href).toBe('/')
  })

  it('keluar mengakhiri sesi lalu kembali ke login dengan pesan', async () => {
    const api = fakeApi({
      'GET /api/v1/auth/me': [json(me), unauthorized],
      'POST /api/v1/auth/logout': () => new Response(null, { status: 204 }),
    })
    const user = userEvent.setup()
    renderApp('/')

    await user.click(await screen.findByRole('button', { name: /Menu akun/ }))
    await user.click(await screen.findByRole('menuitem', { name: 'Keluar' }))

    expect(await screen.findByRole('status')).toHaveTextContent('Anda sudah keluar.')
    await waitFor(() => {
      expect(api.calls('POST /api/v1/auth/logout')).toBe(1)
    })
  })
})
