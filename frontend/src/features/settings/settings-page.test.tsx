import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { holidays2026, policies, schedules } from '@/test/attendance-fixtures'
import { fakeApi, json, renderApp } from '@/test/fake-api'
import { items } from '@/test/org-fixtures'
import { hrAdmin, payrollAdmin, superAdmin } from '@/test/roles'

const tenantProfile = {
  id: '0193a5d2-0000-7000-8000-0000000000f1',
  slug: 'nusantara',
  name: 'Grup Nusantara',
  timezone_default: 'Asia/Jakarta',
}

const base = {
  'GET /api/v1/entities': items([]),
  'GET /api/v1/branches': items([]),
  'GET /api/v1/work-schedules': json({ items: schedules }),
  'GET /api/v1/attendance-policies': json({ items: policies }),
  'GET /api/v1/holidays': json({ year: 2026, items: holidays2026 }),
}

const tabNames = () => screen.getAllByRole('tab').map((tab) => tab.textContent)

describe('Pengaturan: bagian per peran', () => {
  it('Super Admin melihat empat bagian, Profil perusahaan terbuka lebih dulu', async () => {
    fakeApi({
      ...base,
      'GET /api/v1/auth/me': json(superAdmin),
      'GET /api/v1/tenant': json(tenantProfile),
    })
    renderApp('/pengaturan')

    await screen.findByRole('tab', { name: 'Profil perusahaan', selected: true })
    expect(tabNames()).toEqual([
      'Profil perusahaan',
      'Jadwal kerja',
      'Kehadiran cabang',
      'Hari libur',
    ])
  })

  it('HR Admin melihat jadwal, kehadiran cabang, dan hari libur tanpa profil perusahaan', async () => {
    const api = fakeApi({ ...base, 'GET /api/v1/auth/me': json(hrAdmin) })
    renderApp('/pengaturan')

    await screen.findByRole('tab', { name: 'Jadwal kerja', selected: true })
    expect(tabNames()).toEqual(['Jadwal kerja', 'Kehadiran cabang', 'Hari libur'])
    expect(api.calls('GET /api/v1/tenant')).toBe(0)
  })

  it('tab di URL yang tidak boleh dibuka diabaikan', async () => {
    const api = fakeApi({ ...base, 'GET /api/v1/auth/me': json(hrAdmin) })
    renderApp('/pengaturan?tab=profil')

    await screen.findByRole('tab', { name: 'Jadwal kerja', selected: true })
    expect(api.calls('GET /api/v1/tenant')).toBe(0)
  })

  it('Payroll Admin melihat "sedang disiapkan" dan tidak memanggil API kehadiran', async () => {
    const api = fakeApi({ ...base, 'GET /api/v1/auth/me': json(payrollAdmin) })
    renderApp('/pengaturan')

    expect(
      await screen.findByRole('heading', {
        name: 'Pengaturan untuk peran Anda sedang disiapkan',
      }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('tab')).not.toBeInTheDocument()
    expect(api.calls('GET /api/v1/work-schedules')).toBe(0)
    expect(api.calls('GET /api/v1/attendance-policies')).toBe(0)
  })

  it('berpindah tab mengganti URL', async () => {
    fakeApi({ ...base, 'GET /api/v1/auth/me': json(hrAdmin) })
    const user = userEvent.setup()
    const { router } = renderApp('/pengaturan')

    await user.click(await screen.findByRole('tab', { name: 'Hari libur' }))
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ tab: 'hari-libur' })
    })
  })
})

describe('Pengaturan, S01 Profil perusahaan', () => {
  it('Super Admin melihat dan mengubah nama dan zona waktu bawaan', async () => {
    const api = fakeApi({
      ...base,
      'GET /api/v1/auth/me': json(superAdmin),
      'GET /api/v1/tenant': json(tenantProfile),
      'PATCH /api/v1/tenant': json({ ...tenantProfile, name: 'PT Nusantara Group' }),
    })
    const user = userEvent.setup()
    renderApp('/pengaturan?tab=profil')

    const section = await screen.findByRole('tabpanel', { name: 'Profil perusahaan' })
    expect(await within(section).findByText('Grup Nusantara')).toBeInTheDocument()
    expect(within(section).getByText('WIB')).toBeInTheDocument()
    expect(within(section).getByRole('link', { name: 'Organisasi, tab Entitas' })).toHaveAttribute(
      'href',
      '/organisasi?tab=entitas',
    )

    await user.click(within(section).getByRole('button', { name: 'Ubah profil' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah profil perusahaan' })
    await user.clear(within(panel).getByLabelText(/Nama tampilan/))
    await user.type(within(panel).getByLabelText(/Nama tampilan/), 'PT Nusantara Group')
    await user.selectOptions(within(panel).getByLabelText(/Zona waktu bawaan/), 'Asia/Makassar')
    await user.click(within(panel).getByRole('button', { name: 'Simpan profil' }))

    await waitFor(() => {
      expect(api.lastBody('PATCH /api/v1/tenant')).toEqual({
        name: 'PT Nusantara Group',
        timezone_default: 'Asia/Makassar',
      })
    })
    expect(await screen.findByText('Profil perusahaan disimpan')).toBeInTheDocument()
    // Nama tampilan di halaman Masuk dan app shell dibaca ulang dari GET /auth/tenant.
    await waitFor(() => {
      expect(api.calls('GET /api/v1/auth/tenant')).toBeGreaterThanOrEqual(1)
    })
    expect(api.calls('GET /api/v1/tenant')).toBeGreaterThanOrEqual(2)
  })

  it('tanpa pelanggaran axe serius', async () => {
    fakeApi({
      ...base,
      'GET /api/v1/auth/me': json(superAdmin),
      'GET /api/v1/tenant': json(tenantProfile),
    })
    renderApp('/pengaturan')
    await screen.findByText('Grup Nusantara')
    expect(await seriousAxeFindings()).toEqual([])
  })
})
