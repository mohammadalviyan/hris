import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { fakeApi, problem, renderApp, unauthorized } from '@/test/fake-api'

const GENERIC = 'Bila email terdaftar, tautan dikirim. Tautan berlaku 30 menit.'
const noContent = () => new Response(null, { status: 204 })
const accepted = () => new Response(null, { status: 202 })
const TOKEN = 'tok-0123456789abcdef'

describe('A02 lupa password', () => {
  it('selalu menampilkan pesan yang sama setelah tautan diminta', async () => {
    const api = fakeApi({ 'POST /api/v1/auth/password/forgot': accepted })
    const user = userEvent.setup()
    renderApp('/lupa-password')

    await user.type(await screen.findByLabelText('Email kerja'), 'tidak.ada@nusantara.co.id')
    await user.click(screen.getByRole('button', { name: 'Kirim tautan' }))

    expect(await screen.findByRole('status')).toHaveTextContent(GENERIC)
    expect(api.lastBody('POST /api/v1/auth/password/forgot')).toEqual({
      email: 'tidak.ada@nusantara.co.id',
    })
  })

  it('format email salah ditolak di browser', async () => {
    const api = fakeApi({})
    const user = userEvent.setup()
    renderApp('/lupa-password')

    const email = await screen.findByLabelText('Email kerja')
    await user.type(email, 'siti@')
    await user.click(screen.getByRole('button', { name: 'Kirim tautan' }))

    expect(email).toHaveAccessibleDescription(/Format email belum benar/)
    expect(email).toHaveFocus()
    expect(api.calls('POST /api/v1/auth/password/forgot')).toBe(0)
  })

  it('error jaringan: banner dengan Coba lagi', async () => {
    fakeApi({
      'POST /api/v1/auth/password/forgot': [
        () => Promise.reject(new TypeError('offline')),
        accepted,
      ],
    })
    const user = userEvent.setup()
    renderApp('/lupa-password')

    await user.type(await screen.findByLabelText('Email kerja'), 'siti@nusantara.co.id')
    await user.click(screen.getByRole('button', { name: 'Kirim tautan' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Tidak dapat terhubung')

    await user.click(screen.getByRole('button', { name: 'Coba lagi' }))
    expect(await screen.findByRole('status')).toHaveTextContent(GENERIC)
  })
})

describe('A02 buat password baru', () => {
  const PASSWORD = 'teh-manis-hangat-sore'

  it('berhasil: kembali ke login dengan pesan Password diperbarui', async () => {
    const api = fakeApi({
      'POST /api/v1/auth/password/reset': noContent,
      'GET /api/v1/auth/me': unauthorized,
    })
    const user = userEvent.setup()
    const { router } = renderApp(`/atur-ulang-password#token=${TOKEN}`)

    const password = await screen.findByLabelText('Password baru')
    expect(password).toHaveAttribute('autocomplete', 'new-password')
    await user.type(password, PASSWORD)
    await user.type(screen.getByLabelText('Ulangi password'), PASSWORD)
    await user.click(screen.getByRole('button', { name: 'Simpan password' }))

    expect(await screen.findByRole('status')).toHaveTextContent(
      'Password diperbarui. Silakan masuk.',
    )
    expect(router.state.location.pathname).toBe('/masuk')
    expect(api.lastBody('POST /api/v1/auth/password/reset')).toEqual({
      token: TOKEN,
      password: PASSWORD,
    })
  })

  it('aturan password: error di bawah field, ringkasan di atas, fokus ke error pertama', async () => {
    const api = fakeApi({})
    const user = userEvent.setup()
    renderApp(`/atur-ulang-password#token=${TOKEN}`)

    const password = await screen.findByLabelText('Password baru')
    expect(password).toHaveAccessibleDescription(/Minimal 12 karakter, maksimal 128 karakter/)
    await user.type(password, 'pendek')
    await user.type(screen.getByLabelText('Ulangi password'), 'lain')
    await user.click(screen.getByRole('button', { name: 'Simpan password' }))

    expect(password).toHaveAccessibleDescription(/Password minimal 12 karakter\./)
    expect(screen.getByLabelText('Ulangi password')).toHaveAccessibleDescription(
      'Password tidak sama. Ketik ulang password yang sama.',
    )
    expect(password).toHaveFocus()
    const summary = screen.getByRole('alert')
    expect(summary).toHaveTextContent('Password belum bisa disimpan')
    expect(summary).toHaveTextContent('Password baru: Password minimal 12 karakter.')
    expect(api.calls('POST /api/v1/auth/password/reset')).toBe(0)
  })

  it('password lebih dari 128 karakter ditolak', async () => {
    fakeApi({})
    const user = userEvent.setup()
    renderApp(`/atur-ulang-password#token=${TOKEN}`)

    const long = 'a'.repeat(129)
    const password = await screen.findByLabelText('Password baru')
    await user.click(password)
    await user.paste(long)
    await user.click(screen.getByLabelText('Ulangi password'))
    await user.paste(long)
    await user.click(screen.getByRole('button', { name: 'Simpan password' }))

    expect(password).toHaveAccessibleDescription(/Password maksimal 128 karakter\./)
  })

  it('aturan dari server (sama dengan email) tampil di bawah field', async () => {
    fakeApi({
      'POST /api/v1/auth/password/reset': () =>
        problem(422, 'validation', {
          errors: [
            {
              field: 'password',
              code: 'same_as_email',
              message: 'Password tidak boleh sama dengan email.',
            },
          ],
        }),
    })
    const user = userEvent.setup()
    renderApp(`/atur-ulang-password#token=${TOKEN}`)

    await user.type(await screen.findByLabelText('Password baru'), PASSWORD)
    await user.type(screen.getByLabelText('Ulangi password'), PASSWORD)
    await user.click(screen.getByRole('button', { name: 'Simpan password' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Password baru: Password tidak boleh sama dengan email.',
    )
    expect(screen.getByLabelText('Password baru')).toHaveFocus()
  })

  it('tautan kedaluwarsa atau sudah dipakai: tombol Minta tautan baru', async () => {
    fakeApi({
      'POST /api/v1/auth/password/reset': () =>
        problem(422, 'validation', {
          errors: [{ field: 'token', code: 'invalid_token', message: 'Tautan tidak berlaku.' }],
        }),
    })
    const user = userEvent.setup()
    renderApp(`/atur-ulang-password#token=${TOKEN}`)

    await user.type(await screen.findByLabelText('Password baru'), PASSWORD)
    await user.type(screen.getByLabelText('Ulangi password'), PASSWORD)
    await user.click(screen.getByRole('button', { name: 'Simpan password' }))

    expect(await screen.findByRole('heading', { name: 'Tautan tidak berlaku lagi' })).toHaveFocus()
    expect(screen.getByRole('link', { name: 'Minta tautan baru' })).toHaveAttribute(
      'href',
      '/lupa-password',
    )
  })

  it('tanpa token langsung menampilkan tautan tidak berlaku', async () => {
    fakeApi({})
    renderApp('/atur-ulang-password')

    expect(
      await screen.findByRole('heading', { name: 'Tautan tidak berlaku lagi' }),
    ).toBeInTheDocument()
  })

  it('tautan undangan: membuat password lalu kembali ke login dengan pesan', async () => {
    const api = fakeApi({
      'POST /api/v1/auth/password/reset': noContent,
      'GET /api/v1/auth/me': unauthorized,
    })
    const user = userEvent.setup()
    renderApp(`/undangan#token=${TOKEN}`)

    expect(
      await screen.findByRole('heading', { name: 'Buat password akun Anda' }),
    ).toBeInTheDocument()
    await user.type(screen.getByLabelText('Password baru'), PASSWORD)
    await user.type(screen.getByLabelText('Ulangi password'), PASSWORD)
    await user.click(screen.getByRole('button', { name: 'Simpan password' }))

    expect(await screen.findByRole('status')).toHaveTextContent('Password dibuat. Silakan masuk.')
    expect(api.lastBody('POST /api/v1/auth/password/reset')).toEqual({
      token: TOKEN,
      password: PASSWORD,
    })
  })
})
