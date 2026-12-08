import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { HOLIDAY_COMPANY_A, holidays2026 } from '@/test/attendance-fixtures'
import { fakeApi, json, problem, renderApp } from '@/test/fake-api'
import { ENTITY_A, entities, items } from '@/test/org-fixtures'
import { hrAdmin, superAdmin } from '@/test/roles'

import type { Me } from '@/features/access/menu'

function holidayApi(me: Me, extra: Parameters<typeof fakeApi>[0] = {}) {
  return fakeApi({
    'GET /api/v1/auth/me': json(me),
    'GET /api/v1/entities': items(entities),
    'GET /api/v1/holidays': (request) => {
      const year = Number(new URL(request.url).searchParams.get('year'))
      return Response.json({ year, items: year === 2026 ? holidays2026 : [] })
    },
    ...extra,
  })
}

const open = (year = 2026) => renderApp(`/pengaturan?tab=hari-libur&tahun=${year}`)

/** Baris libur (`li`) yang memuat nama itu. */
async function holidayRow(name: string) {
  return within((await screen.findByText(name)).closest('li') as HTMLElement)
}

describe('S03 Hari libur: kalender gabungan', () => {
  it('menggabungkan libur nasional, cuti bersama, dan libur perusahaan per bulan', async () => {
    holidayApi(hrAdmin)
    open()

    expect(
      await screen.findByText('2 libur nasional · 1 cuti bersama · 2 libur perusahaan'),
    ).toBeInTheDocument()
    const months = screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)
    expect(months).toEqual(['Agustus 2026', 'Desember 2026'])

    // Urut tanggal dalam bulan: 24 (cuti bersama), 25 (nasional), 28 (perusahaan).
    const december = within(screen.getByRole('region', { name: 'Desember 2026' }))
    expect(december.getAllByRole('time').map((time) => time.textContent)).toEqual([
      'Kam, 24 Des 2026',
      'Jum, 25 Des 2026',
      'Sen, 28 Des 2026',
    ])

    const christmas = await holidayRow('Hari Raya Natal')
    expect(christmas.getByText('Libur nasional')).toBeInTheDocument()
    expect(christmas.getByText('Dasar: SKB 3 Menteri No. 1497/2025')).toBeInTheDocument()
    expect(christmas.getByRole('time')).toHaveAttribute('dateTime', '2026-12-25')
    expect(christmas.getByRole('time')).toHaveAccessibleName('Jumat, 25 Desember 2026')
    // Libur platform hanya baca.
    expect(christmas.queryByRole('button')).not.toBeInTheDocument()

    const collective = await holidayRow('Cuti bersama Hari Raya Natal')
    expect(collective.getByText('Cuti bersama')).toBeInTheDocument()

    const company = await holidayRow('Libur akhir tahun Teknologi')
    expect(company.getByText('Libur perusahaan')).toBeInTheDocument()
    expect(company.getByText('PT Nusantara Teknologi')).toBeInTheDocument()
    expect(
      company.getByRole('button', { name: /^Hapus Libur akhir tahun Teknologi/ }),
    ).toBeInTheDocument()
  })

  it('libur untuk semua entitas hanya bisa dihapus Super Admin', async () => {
    holidayApi(hrAdmin)
    open()
    const all = await holidayRow('Ulang tahun perusahaan')
    expect(all.getByText('Semua entitas')).toBeInTheDocument()
    expect(all.queryByRole('button')).not.toBeInTheDocument()
  })

  it('Super Admin bisa menghapus libur untuk semua entitas', async () => {
    holidayApi(superAdmin)
    open()
    const all = await holidayRow('Ulang tahun perusahaan')
    expect(all.getByRole('button', { name: /^Hapus Ulang tahun perusahaan/ })).toBeInTheDocument()
  })

  it('pindah tahun memuat tahun itu dan menyimpannya di URL; tahun kosong punya ajakan', async () => {
    const api = holidayApi(hrAdmin)
    const user = userEvent.setup()
    const { router } = open()

    await screen.findByText('Hari Raya Natal')
    await user.click(screen.getByRole('button', { name: 'Tahun berikutnya, 2027' }))
    expect(
      await screen.findByRole('heading', { name: 'Belum ada hari libur 2027' }),
    ).toBeInTheDocument()
    expect(router.state.location.search).toEqual({ tab: 'hari-libur', tahun: 2027 })
    expect(api.requests.some((request) => request.path === '/api/v1/holidays')).toBe(true)
  })

  it('tahun tanpa data platform: peringatan, libur perusahaan tetap tampil', async () => {
    holidayApi(hrAdmin, {
      'GET /api/v1/holidays': json({
        year: 2026,
        items: holidays2026.filter((holiday) => holiday.kind === 'company'),
      }),
    })
    open()
    expect(
      await screen.findByText(/Libur nasional dan cuti bersama 2026 belum tersedia/),
    ).toBeInTheDocument()
    expect(screen.getByText('Ulang tahun perusahaan')).toBeInTheDocument()
  })

  it('error memuat: pesan dan Coba lagi', async () => {
    holidayApi(hrAdmin, {
      'GET /api/v1/holidays': [
        () => problem(500, 'internal'),
        json({ year: 2026, items: holidays2026 }),
      ],
    })
    const user = userEvent.setup()
    open()
    await user.click(await screen.findByRole('button', { name: 'Coba lagi' }))
    expect(await screen.findByText('Hari Raya Natal')).toBeInTheDocument()
  })
})

describe('S03 Hari libur: libur perusahaan', () => {
  it('HR Admin menambah libur untuk satu entitas (wajib), dengan konfirmasi nama hari', async () => {
    const api = holidayApi(hrAdmin, {
      'POST /api/v1/company-holidays': json(
        {
          id: 'new',
          date: '2026-12-31',
          name: 'Tutup buku',
          entity_id: ENTITY_A,
          entity_name: 'PT Nusantara Teknologi',
        },
        201,
      ),
    })
    const user = userEvent.setup()
    open()

    await user.click(await screen.findByRole('button', { name: 'Tambah libur perusahaan' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah libur perusahaan' })
    fireEvent.change(within(panel).getByLabelText(/^Tanggal/), {
      target: { value: '2026-12-31' },
    })
    expect(within(panel).getByText('Kamis, 31 Desember 2026')).toBeInTheDocument()
    await user.type(within(panel).getByLabelText(/^Nama libur/), 'Tutup buku')
    await user.click(within(panel).getByRole('button', { name: 'Tambah libur' }))
    expect(await within(panel).findByRole('alert')).toHaveTextContent('Pilih entitas.')
    expect(api.calls('POST /api/v1/company-holidays')).toBe(0)

    await user.selectOptions(within(panel).getByLabelText(/^Berlaku untuk/), ENTITY_A)
    await user.click(within(panel).getByRole('button', { name: 'Tambah libur' }))
    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/company-holidays')).toEqual({
        date: '2026-12-31',
        name: 'Tutup buku',
        entity_id: ENTITY_A,
      })
    })
    expect(await screen.findByText('Libur Tutup buku ditambahkan')).toBeInTheDocument()
  })

  it('Super Admin boleh mengosongkan entitas (semua entitas); tanggal bentrok diberi peringatan', async () => {
    const api = holidayApi(superAdmin, {
      'POST /api/v1/company-holidays': json(
        { id: 'n', date: '2026-12-25', name: 'Natal', entity_id: null, entity_name: null },
        201,
      ),
    })
    const user = userEvent.setup()
    open()

    await user.click(await screen.findByRole('button', { name: 'Tambah libur perusahaan' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah libur perusahaan' })
    fireEvent.change(within(panel).getByLabelText(/^Tanggal/), {
      target: { value: '2026-12-25' },
    })
    expect(
      within(panel).getByText('Tanggal ini sudah libur nasional (Hari Raya Natal).'),
    ).toBeInTheDocument()
    await user.type(within(panel).getByLabelText(/^Nama libur/), 'Natal')
    await user.click(within(panel).getByRole('button', { name: 'Tambah libur' }))
    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/company-holidays')).toEqual({
        date: '2026-12-25',
        name: 'Natal',
      })
    })
  })

  it('tanggal yang sudah punya libur perusahaan untuk entitas itu: 422 duplicate di field tanggal', async () => {
    holidayApi(hrAdmin, {
      'POST /api/v1/company-holidays': () =>
        problem(422, 'validation', {
          errors: [
            {
              field: 'date',
              code: 'duplicate',
              message: 'Sudah ada libur perusahaan di tanggal ini untuk entitas itu.',
            },
          ],
        }),
    })
    const user = userEvent.setup()
    open()
    await user.click(await screen.findByRole('button', { name: 'Tambah libur perusahaan' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah libur perusahaan' })
    fireEvent.change(within(panel).getByLabelText(/^Tanggal/), {
      target: { value: '2026-12-28' },
    })
    await user.type(within(panel).getByLabelText(/^Nama libur/), 'Libur kedua')
    await user.selectOptions(within(panel).getByLabelText(/^Berlaku untuk/), ENTITY_A)
    await user.click(within(panel).getByRole('button', { name: 'Tambah libur' }))
    expect(
      await within(panel).findByText(
        'Sudah ada libur perusahaan di tanggal ini untuk entitas itu.',
        { selector: '[data-slot="form-field"] p' },
      ),
    ).toBeInTheDocument()
    expect(within(panel).getByLabelText(/^Nama libur/)).toHaveValue('Libur kedua')
  })

  it('HR Admin tidak punya pilihan semua entitas', async () => {
    holidayApi(hrAdmin)
    const user = userEvent.setup()
    open()
    await user.click(await screen.findByRole('button', { name: 'Tambah libur perusahaan' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah libur perusahaan' })
    const select = within(panel).getByLabelText(/^Berlaku untuk/)
    await within(select).findByRole('option', { name: 'PT Nusantara Teknologi' })
    expect(within(select).queryByRole('option', { name: 'Semua entitas' })).not.toBeInTheDocument()
  })

  it('tanggal di luar tahun yang dibuka ditolak dengan arahan', async () => {
    holidayApi(superAdmin)
    const user = userEvent.setup()
    open()
    await user.click(await screen.findByRole('button', { name: 'Tambah libur perusahaan' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah libur perusahaan' })
    fireEvent.change(within(panel).getByLabelText(/^Tanggal/), {
      target: { value: '2027-01-02' },
    })
    await user.type(within(panel).getByLabelText(/^Nama libur/), 'Awal tahun')
    await user.click(within(panel).getByRole('button', { name: 'Tambah libur' }))
    expect(await within(panel).findByRole('alert')).toHaveTextContent(
      'Pilih tanggal di tahun 2026.',
    )
  })

  it('menghapus libur perusahaan dengan konfirmasi', async () => {
    const api = holidayApi(hrAdmin, {
      [`DELETE /api/v1/company-holidays/${HOLIDAY_COMPANY_A}`]: () =>
        new Response(null, { status: 204 }),
    })
    const user = userEvent.setup()
    open()

    const row = await holidayRow('Libur akhir tahun Teknologi')
    await user.click(row.getByRole('button', { name: /^Hapus Libur akhir tahun Teknologi/ }))
    const dialog = await screen.findByRole('alertdialog', {
      name: 'Hapus Libur akhir tahun Teknologi?',
    })
    expect(dialog).toHaveTextContent(
      'Senin, 28 Desember 2026 kembali menjadi hari kerja biasa untuk PT Nusantara Teknologi',
    )
    await user.click(within(dialog).getByRole('button', { name: 'Hapus libur' }))
    await waitFor(() => {
      expect(api.calls(`DELETE /api/v1/company-holidays/${HOLIDAY_COMPANY_A}`)).toBe(1)
    })
    expect(await screen.findByText('Libur akhir tahun Teknologi dihapus')).toBeInTheDocument()
  })

  it('tanpa pelanggaran axe serius di daftar dan form', async () => {
    holidayApi(superAdmin)
    const user = userEvent.setup()
    open()
    await screen.findByText('Hari Raya Natal')
    expect(await seriousAxeFindings()).toEqual([])
    await user.click(screen.getByRole('button', { name: 'Tambah libur perusahaan' }))
    await screen.findByRole('dialog', { name: 'Tambah libur perusahaan' })
    expect(await seriousAxeFindings()).toEqual([])
  })
})
