import { useMutation, useQuery } from '@tanstack/react-query'
import { type AnyRoute, createRoute } from '@tanstack/react-router'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { ApiError, isProblem } from '@/api/client'
import { appRoute, menuRoutes } from '@/app/router'
import { fakeApi, json, problem, renderApp } from '@/test/fake-api'
import {
  EMPLOYEE_WORK,
  HR_ADMIN_WORK,
  MANAGER_WORK,
  PAYROLL_ADMIN_WORK,
  SUPER_ADMIN_WORK,
  employee,
  hrAdmin,
  hrAdminWithoutScope,
  manager,
  payrollAdmin,
  superAdmin,
} from '@/test/roles'

import { requireMenu } from './forbidden'
import { type Me, MENU_ROUTES, type MenuCode } from './menu'

const ME_LABELS = [
  'Beranda',
  'Clock-in',
  'Kehadiran saya',
  'Cuti & lembur saya',
  'Slip gaji',
  'Profil saya',
]
const ME_PATH = 'GET /api/v1/auth/me'
const RUNS_PATH = '/api/v1/payroll/runs'

async function apiCall(method: 'GET' | 'POST', path: string): Promise<unknown> {
  const response = await fetch(`${globalThis.location.origin}${path}`, { method })
  const body: unknown = await response.json()
  if (!response.ok) throw new ApiError(response.status, isProblem(body) ? body : undefined)
  return body
}

// Route khusus test di bawah guard login: halaman yang meminta data modul payroll dan yang
// mengirim aksi, dijaga `requireMenu` seperti route menu. Satu route anak /payroll memuat data
// lewat loader untuk membuktikan guard induk berlaku bagi route anak.
function PayrollDataPage() {
  const runs = useQuery({ queryKey: ['test', 'runs'], queryFn: () => apiCall('GET', RUNS_PATH) })
  if (runs.isError) return <p>Error umum di halaman</p>
  return <h1>{runs.isSuccess ? 'Data payroll dimuat' : 'Memuat'}</h1>
}

function PayrollActionPage() {
  const lock = useMutation({ mutationFn: () => apiCall('POST', `${RUNS_PATH}/lock`) })
  return (
    <button
      type="button"
      onClick={() => {
        lock.mutate()
      }}
    >
      Kunci payroll
    </button>
  )
}

const payrollDataRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/uji/payroll-data',
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'payroll')
  },
  component: PayrollDataPage,
})
const payrollActionRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/uji/payroll-aksi',
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'payroll')
  },
  component: PayrollActionPage,
})
appRoute.addChildren([...(appRoute.children as AnyRoute[]), payrollDataRoute, payrollActionRoute])
menuRoutes.payroll.addChildren([
  createRoute({
    getParentRoute: () => menuRoutes.payroll,
    path: 'uji-anak',
    loader: () => apiCall('GET', RUNS_PATH),
  }),
])

const labels = (codes: readonly MenuCode[]) => codes.map((code) => MENU_ROUTES[code].label)

function menuGroup(name: string) {
  const nav = screen.getByRole('navigation', { name: 'Menu utama' })
  return within(nav).queryByRole('region', { name })
}

function linksIn(region: HTMLElement | null): string[] {
  if (!region) return []
  return within(region)
    .getAllByRole('link')
    .map((link) => link.textContent)
}

async function renderHomeAs(me: Me) {
  fakeApi({ [ME_PATH]: json(me) })
  const view = renderApp('/')
  await screen.findByRole('heading', { name: /Selamat datang/ })
  return view
}

describe('menu per peran di beranda', () => {
  it.each([
    ['hr_admin', hrAdmin, HR_ADMIN_WORK],
    ['payroll_admin', payrollAdmin, PAYROLL_ADMIN_WORK],
    ['employee', employee, EMPLOYEE_WORK],
    ['atasan (is_manager)', manager, MANAGER_WORK],
  ] as const)('%s: grup Saya dan Area kerja sesuai menu dari server', async (_, me, work) => {
    await renderHomeAs(me)

    expect(linksIn(menuGroup('Saya'))).toEqual(ME_LABELS)
    expect(linksIn(menuGroup('Area kerja'))).toEqual(labels(work))
  })

  it('super_admin tanpa data karyawan: hanya Area kerja, termasuk Log audit', async () => {
    await renderHomeAs(superAdmin)

    expect(menuGroup('Saya')).toBeNull()
    expect(linksIn(menuGroup('Area kerja'))).toEqual(labels(SUPER_ADMIN_WORK))
  })

  it('menyembunyikan menu tanpa akses', async () => {
    await renderHomeAs(hrAdmin)

    expect(screen.queryByRole('link', { name: 'Payroll' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Log audit' })).not.toBeInTheDocument()
  })

  it('menu mengarah ke route-nya', async () => {
    const user = userEvent.setup()
    const { router } = await renderHomeAs(payrollAdmin)

    await user.click(screen.getByRole('link', { name: 'Payroll' }))

    expect(await screen.findByRole('heading', { name: 'Payroll' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/payroll')
  })
})

describe('route langsung tanpa akses', () => {
  it.each([
    ['employee', employee, '/payroll'],
    ['employee', employee, '/karyawan'],
    ['hr_admin', hrAdmin, '/payroll'],
    ['payroll_admin', payrollAdmin, '/persetujuan'],
    ['atasan (is_manager)', manager, '/pengaturan'],
    ['super_admin tanpa karyawan', superAdmin, '/saya/slip-gaji'],
  ] as const)('%s membuka %s → "Tidak punya akses"', async (_, me, path) => {
    fakeApi({ [ME_PATH]: json(me) })
    const { router } = renderApp(path)

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe(path)
  })

  it.each([
    ['super_admin', superAdmin, '/log-audit', 'Log audit'],
    ['payroll_admin', payrollAdmin, '/payroll', 'Payroll'],
    ['hr_admin', hrAdmin, '/persetujuan', 'Persetujuan'],
    ['atasan (is_manager)', manager, '/karyawan', 'Karyawan'],
    ['employee', employee, '/saya/slip-gaji', 'Slip gaji'],
  ] as const)('%s membuka %s → halaman tampil', async (_, me, path, heading) => {
    fakeApi({ [ME_PATH]: json(me) })
    renderApp(path)

    expect(await screen.findByRole('heading', { name: heading })).toBeInTheDocument()
    expect(screen.queryByText('Tidak punya akses')).not.toBeInTheDocument()
  })

  it('beranda tetap terbuka untuk super_admin yang tidak punya menu home', async () => {
    await renderHomeAs(superAdmin)

    expect(screen.queryByText('Tidak punya akses')).not.toBeInTheDocument()
  })

  it('tidak meminta data modul yang ditolak', async () => {
    const api = fakeApi({ [ME_PATH]: json(employee), [`GET ${RUNS_PATH}`]: json([]) })
    renderApp('/uji/payroll-data')

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
    expect(api.calls(`GET ${RUNS_PATH}`)).toBe(0)
  })

  it('guard menu induk berlaku untuk route anaknya: loader anak tidak berjalan', async () => {
    const api = fakeApi({ [ME_PATH]: json(employee), [`GET ${RUNS_PATH}`]: json([]) })
    renderApp('/payroll/uji-anak')

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
    expect(api.calls(`GET ${RUNS_PATH}`)).toBe(0)
  })

  it('route anak untuk pengguna yang berhak: loader anak berjalan', async () => {
    const api = fakeApi({ [ME_PATH]: json(payrollAdmin), [`GET ${RUNS_PATH}`]: json([]) })
    renderApp('/payroll/uji-anak')

    expect(await screen.findByRole('heading', { name: 'Payroll' })).toBeInTheDocument()
    await waitFor(() => {
      expect(api.calls(`GET ${RUNS_PATH}`)).toBe(1)
    })
  })

  it('pengguna yang berhak: data modul diminta', async () => {
    const api = fakeApi({ [ME_PATH]: json(payrollAdmin), [`GET ${RUNS_PATH}`]: json([]) })
    renderApp('/uji/payroll-data')

    expect(await screen.findByRole('heading', { name: 'Data payroll dimuat' })).toBeInTheDocument()
    expect(api.calls(`GET ${RUNS_PATH}`)).toBe(1)
  })

  it('Kembali ke beranda membuka beranda', async () => {
    fakeApi({ [ME_PATH]: json(employee) })
    const user = userEvent.setup()
    const { router } = renderApp('/payroll')

    await user.click(await screen.findByRole('link', { name: 'Kembali ke beranda' }))

    expect(await screen.findByRole('heading', { name: /Selamat datang/ })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
  })
})

describe('403 dari API', () => {
  it('query 403 forbidden → "Tidak punya akses", bukan error umum', async () => {
    fakeApi({
      [ME_PATH]: json(payrollAdmin),
      [`GET ${RUNS_PATH}`]: () => problem(403, 'forbidden'),
    })
    renderApp('/uji/payroll-data')

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
    expect(screen.queryByText('Error umum di halaman')).not.toBeInTheDocument()
  })

  it('mutation 403 forbidden → "Tidak punya akses"', async () => {
    fakeApi({
      [ME_PATH]: json(payrollAdmin),
      [`POST ${RUNS_PATH}/lock`]: () => problem(403, 'forbidden'),
    })
    const user = userEvent.setup()
    renderApp('/uji/payroll-aksi')

    await user.click(await screen.findByRole('button', { name: 'Kunci payroll' }))

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
  })

  it('error lain tetap ditangani halaman sebagai error biasa', async () => {
    fakeApi({
      [ME_PATH]: json(payrollAdmin),
      [`GET ${RUNS_PATH}`]: () => problem(500, 'internal'),
    })
    renderApp('/uji/payroll-data')

    expect(await screen.findByText('Error umum di halaman')).toBeInTheDocument()
    expect(screen.queryByText('Tidak punya akses')).not.toBeInTheDocument()
  })
})

describe('Lingkup data belum diatur', () => {
  it('hr_admin tanpa lingkup melihat pesan di Area kerja dan di halaman area kerja', async () => {
    const user = userEvent.setup()
    await renderHomeAs(hrAdminWithoutScope)

    const work = screen.getByRole('region', { name: 'Area kerja' })
    expect(
      within(work).getByRole('status', { name: 'Lingkup data belum diatur' }),
    ).toBeInTheDocument()

    await user.click(screen.getByRole('link', { name: 'Karyawan' }))
    expect(await screen.findByRole('heading', { name: 'Karyawan' })).toBeInTheDocument()
    expect(screen.getByRole('status', { name: 'Lingkup data belum diatur' })).toBeInTheDocument()
  })

  it('halaman Saya tidak memakai lingkup', async () => {
    fakeApi({ [ME_PATH]: json(hrAdminWithoutScope) })
    renderApp('/saya/slip-gaji')

    expect(await screen.findByRole('heading', { name: 'Slip gaji' })).toBeInTheDocument()
    expect(screen.queryByText('Lingkup data belum diatur')).not.toBeInTheDocument()
  })

  it.each([
    ['super_admin', superAdmin],
    ['hr_admin dengan lingkup', hrAdmin],
    ['payroll_admin dengan lingkup', payrollAdmin],
    ['employee', employee],
    ['atasan tanpa lingkup', manager],
  ] as const)('%s: tidak ada pesan', async (_, me) => {
    await renderHomeAs(me)

    expect(screen.queryByText('Lingkup data belum diatur')).not.toBeInTheDocument()
  })
})
