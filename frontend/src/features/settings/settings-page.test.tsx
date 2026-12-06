import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { fakeApi, json, renderApp } from '@/test/fake-api'
import { items } from '@/test/org-fixtures'
import { hrAdmin, superAdmin } from '@/test/roles'

const tenantProfile = {
  id: '0193a5d2-0000-7000-8000-0000000000f1',
  slug: 'nusantara',
  name: 'Grup Nusantara',
  timezone_default: 'Asia/Jakarta',
}

const base = {
  'GET /api/v1/entities': items([]),
  'GET /api/v1/branches': items([]),
}

describe('Pengaturan, S01 Profil perusahaan', () => {
  it('Super Admin melihat dan mengubah nama dan zona waktu bawaan', async () => {
    const api = fakeApi({
      ...base,
      'GET /api/v1/auth/me': json(superAdmin),
      'GET /api/v1/tenant': json(tenantProfile),
      'PATCH /api/v1/tenant': json({ ...tenantProfile, name: 'PT Nusantara Group' }),
    })
    const user = userEvent.setup()
    renderApp('/pengaturan')

    const section = await screen.findByRole('region', { name: 'Profil perusahaan' })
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

  it('HR Admin tidak melihat profil perusahaan dan tidak memanggil GET /tenant', async () => {
    const api = fakeApi({ ...base, 'GET /api/v1/auth/me': json(hrAdmin) })
    renderApp('/pengaturan')

    expect(
      await screen.findByRole('heading', { name: 'Pengaturan lain sedang disiapkan' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Profil perusahaan' })).not.toBeInTheDocument()
    expect(api.calls('GET /api/v1/tenant')).toBe(0)
  })
})
