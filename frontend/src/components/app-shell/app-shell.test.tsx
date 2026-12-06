import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { fakeApi, json, renderApp } from '@/test/fake-api'
import { employee, hrAdmin, payrollAdmin, superAdmin } from '@/test/roles'

const ME_PATH = 'GET /api/v1/auth/me'

function sidebar(): HTMLElement {
  const [nav] = screen.getAllByRole('navigation', { name: 'Menu utama' })
  if (!nav) throw new Error('Sidebar tidak ditemukan')
  return nav
}

beforeEach(() => {
  localStorage.clear()
})

describe('AppShell', () => {
  it('halaman setelah login tampil di dalam shell: sidebar, header, satu main', async () => {
    fakeApi({ [ME_PATH]: json(hrAdmin) })
    renderApp('/')

    expect(
      await screen.findByRole('heading', { level: 1, name: /Selamat datang/ }),
    ).toBeInTheDocument()
    expect(screen.getAllByRole('main')).toHaveLength(1)
    expect(screen.getByRole('banner')).toBeInTheDocument()
    expect(within(sidebar()).getByRole('link', { name: 'Beranda' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    expect(await screen.findByText('PT Nusantara Teknologi')).toBeInTheDocument()
  })

  it('halaman menu dan "Tidak punya akses" juga di dalam shell', async () => {
    fakeApi({ [ME_PATH]: json(employee) })
    const user = userEvent.setup()
    renderApp('/payroll')

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
    expect(
      within(screen.getByRole('main')).getByRole('heading', { name: 'Tidak punya akses' }),
    ).toBeInTheDocument()

    await user.click(within(sidebar()).getByRole('link', { name: 'Slip gaji' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Slip gaji' })).toBeInTheDocument()
    expect(within(sidebar()).getByRole('link', { name: 'Slip gaji' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    expect(within(sidebar()).getByRole('link', { name: 'Beranda' })).not.toHaveAttribute(
      'aria-current',
    )
  })

  it('auth tetap di luar shell', async () => {
    fakeApi({ [ME_PATH]: () => new Response(null, { status: 401 }) })
    renderApp('/masuk')

    expect(await screen.findByRole('heading', { name: 'Masuk ke akun Anda' })).toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'Menu utama' })).not.toBeInTheDocument()
  })

  it('sidebar bisa diciutkan dan pilihan diingat', async () => {
    fakeApi({ [ME_PATH]: json(hrAdmin) })
    const user = userEvent.setup()
    renderApp('/')

    const collapse = await screen.findByRole('button', { name: 'Ciutkan menu' })
    await user.click(collapse)

    expect(screen.getByRole('button', { name: 'Lebarkan menu' })).toHaveAttribute(
      'aria-expanded',
      'false',
    )
    // Label tetap terbaca pembaca layar walau hanya ikon yang tampil.
    expect(within(sidebar()).getByRole('link', { name: 'Karyawan' })).toBeInTheDocument()
    expect(localStorage.getItem('hris.sidebar.collapsed')).toBe('1')
  })

  it('drawer menu (375 px): terbuka dari header, tertutup setelah memilih menu', async () => {
    fakeApi({ [ME_PATH]: json(payrollAdmin) })
    const user = userEvent.setup()
    const { router } = renderApp('/')

    await user.click(await screen.findByRole('button', { name: 'Buka menu' }))
    const drawer = await screen.findByRole('dialog', { name: 'Menu' })
    await user.click(within(drawer).getByRole('link', { name: 'Payroll' }))

    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Menu' })).not.toBeInTheDocument()
    })
    expect(router.state.location.pathname).toBe('/payroll')
    expect(screen.getByRole('button', { name: 'Buka menu' })).toHaveFocus()
  })

  it('menu akun menampilkan nama dan email', async () => {
    fakeApi({ [ME_PATH]: json(hrAdmin) })
    const user = userEvent.setup()
    renderApp('/')

    await user.click(await screen.findByRole('button', { name: /Menu akun/ }))
    const menu = await screen.findByRole('menu')
    expect(within(menu).getByText('rizky.pratama@nusantara.co.id')).toBeInTheDocument()
    expect(within(menu).getByRole('menuitem', { name: 'Keluar' })).toBeInTheDocument()
    expect(within(menu).getByRole('menuitem', { name: 'Lihat status sistem' })).toBeInTheDocument()
  })

  it('pemilih entitas/cabang hanya untuk peran admin', async () => {
    fakeApi({ [ME_PATH]: json(hrAdmin) })
    const first = renderApp('/')
    expect(await screen.findByRole('button', { name: /Tampilkan data untuk/ })).toHaveTextContent(
      'Semua entitas',
    )
    first.unmount()

    fakeApi({ [ME_PATH]: json(employee) })
    renderApp('/')
    await screen.findByRole('heading', { level: 1, name: /Selamat datang/ })
    expect(screen.queryByRole('button', { name: /Tampilkan data untuk/ })).not.toBeInTheDocument()
  })

  it.each([
    ['super_admin', superAdmin],
    ['hr_admin', hrAdmin],
    ['employee', employee],
  ] as const)('axe: AppShell (%s) tanpa temuan serious/critical', async (_, me) => {
    fakeApi({ [ME_PATH]: json(me) })
    renderApp('/')
    await screen.findByRole('heading', { level: 1, name: /Selamat datang/ })

    expect(await seriousAxeFindings()).toEqual([])
  })

  it('axe: drawer menu terbuka tanpa temuan serious/critical', async () => {
    fakeApi({ [ME_PATH]: json(hrAdmin) })
    const user = userEvent.setup()
    renderApp('/')
    await user.click(await screen.findByRole('button', { name: 'Buka menu' }))
    await screen.findByRole('dialog', { name: 'Menu' })

    expect(await seriousAxeFindings()).toEqual([])
  })
})
