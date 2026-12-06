import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import type { Me } from '@/features/access/menu'
import { storageKey, writeStoredSelection } from '@/features/work-context/work-context'
import { seriousAxeFindings } from '@/test/axe'
import { fakeApi, type Handler, json, problem, renderApp } from '@/test/fake-api'
import {
  branches,
  chartFor,
  departments,
  entities,
  ENTITY_A,
  grades,
  hiddenGrades,
  items,
  positions,
  regions,
} from '@/test/org-fixtures'
import { employee, hrAdmin, manager, payrollAdmin, superAdmin } from '@/test/roles'

const ME = 'GET /api/v1/auth/me'

function orgApi(me: Me, overrides: Record<string, Handler | Handler[]> = {}) {
  return fakeApi({
    [ME]: json(me),
    'GET /api/v1/entities': items(entities),
    'GET /api/v1/branches': items(branches),
    'GET /api/v1/departments': items(departments),
    'GET /api/v1/positions': items(positions),
    'GET /api/v1/grades': items(grades),
    'GET /api/v1/min-wage-regions': items(regions),
    'GET /api/v1/org-chart': items([]),
    ...overrides,
  })
}

const tabList = () => screen.findByRole('tablist', { name: 'Bagian organisasi' })

beforeEach(() => {
  localStorage.clear()
})

describe('Organisasi: tampilan per peran', () => {
  it('Karyawan hanya melihat bagan timnya, tanpa tab struktur dan tanpa memanggil API struktur', async () => {
    const api = orgApi(employee, {
      'GET /api/v1/org-chart': items(chartFor(employee.user.employee_id ?? '')),
    })
    renderApp('/organisasi')

    expect(await screen.findByRole('heading', { level: 1, name: 'Organisasi' })).toBeInTheDocument()
    expect(await screen.findByText('Rizky Pratama')).toBeInTheDocument()
    expect(screen.queryByRole('tablist')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Tambah/ })).not.toBeInTheDocument()
    expect(api.calls('GET /api/v1/entities')).toBe(0)
    expect(api.calls('GET /api/v1/branches')).toBe(0)
  })

  it('Atasan juga hanya melihat bagan', async () => {
    orgApi(manager)
    renderApp('/organisasi')

    expect(
      await screen.findByRole('heading', { name: 'Bagan organisasi belum tersedia' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('tablist')).not.toBeInTheDocument()
  })

  it('Payroll Admin melihat semua tab tanpa aksi kelola dan tanpa tombol buka NPWP', async () => {
    orgApi(payrollAdmin)
    renderApp('/organisasi')

    const tabs = within(await tabList()).getAllByRole('tab')
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      'Entitas',
      'Cabang',
      'Departemen',
      'Jabatan',
      'Grade',
      'Bagan organisasi',
    ])
    expect(
      await screen.findByText('PT Nusantara Teknologi', { selector: 'span' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Tambah entitas/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Ubah/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Tampilkan NPWP/ })).not.toBeInTheDocument()
  })

  it('HR Admin mengubah entitas tetapi tidak menambah entitas (hanya Super Admin)', async () => {
    orgApi(hrAdmin)
    renderApp('/organisasi')

    expect(
      await screen.findByRole('button', { name: 'Ubah PT Nusantara Teknologi' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Tambah entitas' })).not.toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Tampilkan NPWP PT Nusantara Teknologi' }),
    ).toBeInTheDocument()
  })

  it('Super Admin bisa menambah entitas', async () => {
    orgApi(superAdmin)
    renderApp('/organisasi')

    expect(await screen.findByRole('button', { name: 'Tambah entitas' })).toBeInTheDocument()
  })

  it('tab aktif disimpan di URL', async () => {
    orgApi(hrAdmin)
    const user = userEvent.setup()
    const { router } = renderApp('/organisasi?tab=departemen')

    expect(await screen.findByRole('tab', { name: 'Departemen' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    await user.click(screen.getByRole('tab', { name: 'Grade' }))
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ tab: 'grade' })
    })
    expect(await screen.findByRole('table', { name: 'Daftar grade' })).toBeInTheDocument()
  })

  it('tidak ada pelanggaran axe serius di halaman Organisasi', async () => {
    orgApi(hrAdmin)
    renderApp('/organisasi')
    await screen.findByRole('button', { name: 'Ubah PT Nusantara Teknologi' })

    expect(await seriousAxeFindings()).toEqual([])
  })
})

describe('Organisasi: entitas', () => {
  it('membuka NPWP lewat reveal (tercatat audit di server)', async () => {
    const api = orgApi(hrAdmin, {
      [`POST /api/v1/entities/${ENTITY_A}/reveal`]: json({ npwp: '0012345678901000' }),
    })
    const user = userEvent.setup()
    renderApp('/organisasi')

    await user.click(
      await screen.findByRole('button', { name: 'Tampilkan NPWP PT Nusantara Teknologi' }),
    )
    expect(await screen.findByText('0012345678901000')).toBeInTheDocument()
    expect(api.calls(`POST /api/v1/entities/${ENTITY_A}/reveal`)).toBe(1)
  })

  it('validasi Indonesia: NPWP 16 digit dan tarif JKK', async () => {
    const api = orgApi(superAdmin)
    const user = userEvent.setup()
    renderApp('/organisasi')

    await user.click(await screen.findByRole('button', { name: 'Tambah entitas' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah entitas' })
    await user.type(within(panel).getByLabelText(/Nama legal/), 'PT Nusantara Digital')
    await user.type(within(panel).getByLabelText(/^NPWP/), '12345')
    await user.type(within(panel).getByLabelText(/Tarif JKK/), '12')
    await user.click(within(panel).getByRole('button', { name: 'Tambah entitas' }))

    expect(
      await within(panel).findAllByText('NPWP harus 16 digit (sekarang 5 digit).'),
    ).not.toHaveLength(0)
    expect(
      within(panel).getAllByText(/Tulis tarif dalam persen di bawah 10%/).length,
    ).toBeGreaterThan(0)
    expect(api.calls('POST /api/v1/entities')).toBe(0)
  })

  it('menambah entitas mengirim tarif JKK sebagai pecahan string dan tanpa field kosong', async () => {
    const api = orgApi(superAdmin, {
      'POST /api/v1/entities': json({ ...entities[0], id: 'baru' }, 201),
    })
    const user = userEvent.setup()
    renderApp('/organisasi')

    await user.click(await screen.findByRole('button', { name: 'Tambah entitas' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah entitas' })
    await user.type(within(panel).getByLabelText(/Nama legal/), 'PT Nusantara Digital')
    await user.type(within(panel).getByLabelText(/^NPWP/), '0012 3456 7890 1000')
    await user.type(within(panel).getByLabelText(/Tarif JKK/), '0,54')
    await user.click(within(panel).getByRole('button', { name: 'Tambah entitas' }))

    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/entities')).toEqual({
        legal_name: 'PT Nusantara Digital',
        npwp: '0012345678901000',
        jkk_risk_rate: '0.0054',
      })
    })
    expect(await screen.findByText('Entitas PT Nusantara Digital disimpan')).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })
    // Daftar dan pemilih entitas/cabang dimuat ulang.
    await waitFor(() => {
      expect(api.calls('GET /api/v1/entities')).toBeGreaterThanOrEqual(3)
    })
  })

  it('mengubah entitas tanpa mengisi NPWP tidak mengirim NPWP; isian kosong dikosongkan', async () => {
    const api = orgApi(hrAdmin, {
      [`PATCH /api/v1/entities/${ENTITY_A}`]: json(entities[0]),
    })
    const user = userEvent.setup()
    renderApp('/organisasi')

    await user.click(await screen.findByRole('button', { name: 'Ubah PT Nusantara Teknologi' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah entitas PT Nusantara Teknologi' })
    expect(within(panel).getByLabelText(/Tarif JKK/)).toHaveValue('0,24')
    await user.clear(within(panel).getByLabelText(/Nomor BPJS Kesehatan/))
    await user.click(within(panel).getByRole('button', { name: 'Simpan entitas' }))

    await waitFor(() => {
      expect(api.lastBody(`PATCH /api/v1/entities/${ENTITY_A}`)).toEqual({
        legal_name: 'PT Nusantara Teknologi',
        bpjs_tk_number: '12345678',
        bpjs_kes_number: null,
        address: 'Jl. Sudirman No. 1, Jakarta',
        jkk_risk_rate: '0.0024',
      })
    })
  })

  it('entitas lama tanpa tarif JKK tampil "Belum diisi" dan form meminta tarifnya', async () => {
    const api = orgApi(hrAdmin, {
      'GET /api/v1/entities': items([{ ...entities[0], jkk_risk_rate: null }]),
    })
    const user = userEvent.setup()
    renderApp('/organisasi')

    expect(await screen.findByText('Belum diisi')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ubah PT Nusantara Teknologi' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah entitas PT Nusantara Teknologi' })
    expect(within(panel).getByLabelText(/Tarif JKK/)).toHaveValue('')
    await user.click(within(panel).getByRole('button', { name: 'Simpan entitas' }))
    expect((await within(panel).findAllByText('Isi tarif JKK.')).length).toBeGreaterThan(0)
    expect(api.calls(`PATCH /api/v1/entities/${ENTITY_A}`)).toBe(0)
  })

  it('HR Admin tanpa lingkup data melihat pesan lingkup belum diatur', async () => {
    const { hrAdminWithoutScope } = await import('@/test/roles')
    orgApi(hrAdminWithoutScope)
    renderApp('/organisasi')

    expect(
      await screen.findByRole('heading', { name: 'Lingkup data belum diatur' }),
    ).toBeInTheDocument()
  })
})

describe('Organisasi: cabang', () => {
  it('menambah cabang: koordinat koma desimal, wilayah dari daftar UMK', async () => {
    const api = orgApi(hrAdmin, {
      'POST /api/v1/branches': json(branches[0], 201),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=cabang')

    await user.click(await screen.findByRole('button', { name: 'Tambah cabang' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah cabang' })
    await user.selectOptions(
      within(panel).getByLabelText(/^Entitas/),
      await within(panel).findByRole('option', { name: 'PT Nusantara Teknologi' }),
    )
    await user.type(within(panel).getByLabelText(/Nama cabang/), 'Bandung')
    await user.selectOptions(within(panel).getByLabelText(/Zona waktu/), 'Asia/Jakarta')
    await user.type(within(panel).getByLabelText('Latitude'), '-6,9175')
    await user.type(within(panel).getByLabelText('Longitude'), '107,6191')
    await user.selectOptions(
      within(panel).getByLabelText(/Wilayah upah minimum/),
      await within(panel).findByRole('option', { name: 'Kota Bandung, Jawa Barat' }),
    )
    await user.click(within(panel).getByRole('button', { name: 'Tambah cabang' }))

    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/branches')).toEqual({
        entity_id: ENTITY_A,
        name: 'Bandung',
        time_zone: 'Asia/Jakarta',
        latitude: -6.9175,
        longitude: 107.6191,
        geofence_radius_m: 100,
        min_wage_region_code: '32.73',
      })
    })
  })

  it('wilayah UMK: provinsi tidak diulang di tabel dan di pilihan form', async () => {
    orgApi(hrAdmin)
    const user = userEvent.setup()
    renderApp('/organisasi?tab=cabang')

    expect(await screen.findByText('DKI Jakarta')).toBeInTheDocument()
    expect(screen.queryByText(/DKI Jakarta \(DKI Jakarta\)/)).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Tambah cabang' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah cabang' })
    const region = within(panel).getByLabelText(/Wilayah upah minimum/)
    expect(await within(region).findByRole('option', { name: 'DKI Jakarta' })).toBeInTheDocument()
    expect(
      within(region).getByRole('option', { name: 'Kota Bandung, Jawa Barat' }),
    ).toBeInTheDocument()
    expect(within(region).queryByRole('option', { name: /DKI Jakarta, DKI Jakarta/ })).toBeNull()
  })

  it('toast simpan tidak mengulang kata "Cabang" yang sudah ada di nama', async () => {
    orgApi(hrAdmin, {
      'PATCH /api/v1/branches/b-sby': json({ ...branches[1], name: 'Cabang Makassar' }),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=cabang')

    await user.click(await screen.findByRole('button', { name: 'Ubah Surabaya' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah cabang Surabaya' })
    const name = within(panel).getByLabelText(/Nama cabang/)
    await user.clear(name)
    await user.type(name, 'Cabang Makassar')
    await user.click(within(panel).getByRole('button', { name: 'Simpan cabang' }))

    expect(await screen.findByText('Cabang Makassar disimpan')).toBeInTheDocument()
    expect(screen.queryByText('Cabang Cabang Makassar disimpan')).not.toBeInTheDocument()
  })

  it('judul ubah dan hapus tidak mengulang kata "Cabang" yang sudah ada di nama', async () => {
    orgApi(hrAdmin, {
      'GET /api/v1/branches': items([{ ...branches[1], name: 'Cabang Makassar' }]),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=cabang')

    await user.click(await screen.findByRole('button', { name: 'Ubah Cabang Makassar' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah Cabang Makassar' })
    await user.click(within(panel).getByRole('button', { name: 'Batal' }))
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })

    await user.click(screen.getByRole('button', { name: 'Hapus Cabang Makassar' }))
    expect(
      await screen.findByRole('alertdialog', { name: 'Hapus Cabang Makassar?' }),
    ).toBeInTheDocument()
  })

  it('koordinat harus diisi berdua', async () => {
    const api = orgApi(hrAdmin)
    const user = userEvent.setup()
    renderApp('/organisasi?tab=cabang')

    await user.click(await screen.findByRole('button', { name: 'Ubah Surabaya' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah cabang Surabaya' })
    await user.type(within(panel).getByLabelText('Latitude'), '-7,25')
    await user.click(within(panel).getByRole('button', { name: 'Simpan cabang' }))

    expect(
      (await within(panel).findAllByText('Isi longitude juga, atau kosongkan keduanya.')).length,
    ).toBeGreaterThan(0)
    expect(api.calls('PATCH /api/v1/branches/b-sby')).toBe(0)
  })

  it('menghapus cabang yang masih punya karyawan aktif: pesan 409 dari server, dialog tetap terbuka', async () => {
    const detail =
      'Cabang Surabaya masih punya 12 karyawan aktif. Pindahkan karyawannya lebih dulu.'
    orgApi(hrAdmin, {
      'DELETE /api/v1/branches/b-sby': () => problem(409, 'conflict', { detail }),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=cabang')

    expect((await screen.findAllByText('Belum diatur')).length).toBeGreaterThan(0)
    await user.click(screen.getByRole('button', { name: 'Hapus Surabaya' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Hapus cabang Surabaya?' })
    await user.click(within(dialog).getByRole('button', { name: 'Hapus cabang' }))

    expect(await within(dialog).findByRole('alert')).toHaveTextContent(detail)
    expect(screen.getByRole('alertdialog')).toBeInTheDocument()
  })

  it('menghapus cabang tanpa karyawan aktif', async () => {
    const api = orgApi(hrAdmin, {
      'DELETE /api/v1/branches/b-sby': () => new Response(null, { status: 204 }),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=cabang')

    await user.click(await screen.findByRole('button', { name: 'Hapus Surabaya' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Hapus cabang' }))

    expect(await screen.findByText('Cabang Surabaya dihapus')).toBeInTheDocument()
    expect(api.calls('DELETE /api/v1/branches/b-sby')).toBe(1)
  })
})

describe('Organisasi: departemen bertingkat', () => {
  it('menampilkan pohon induk → subdepartemen', async () => {
    orgApi(hrAdmin)
    renderApp('/organisasi?tab=departemen')

    const tree = await screen.findByRole('list', { name: 'Struktur departemen' })
    const finance = within(tree)
      .getAllByRole('listitem')
      .find((item) => item.firstElementChild?.textContent.startsWith('Keuangan'))
    if (!finance) throw new Error('Keuangan tidak ditemukan')
    expect(within(finance).getByText('Pajak')).toBeInTheDocument()
    expect(within(finance).getByText('PPh 21')).toBeInTheDocument()
    expect(within(finance).getByText(/2 subdepartemen/)).toBeInTheDocument()
  })

  it('pilihan induk tidak memuat dirinya dan turunannya', async () => {
    orgApi(hrAdmin)
    const user = userEvent.setup()
    renderApp('/organisasi?tab=departemen')

    await user.click(await screen.findByRole('button', { name: 'Ubah Keuangan' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah departemen Keuangan' })
    const options = within(within(panel).getByLabelText('Induk'))
      .getAllByRole('option')
      .map((option) => option.textContent)
    expect(options).toEqual(['Tanpa induk (tingkat teratas)', 'Operasional'])
  })

  it('menambah subdepartemen dari baris induk', async () => {
    const api = orgApi(hrAdmin, {
      'POST /api/v1/departments': json(
        { id: 'baru', name: 'Akuntansi', parent_id: 'd-fin', cost_center: null },
        201,
      ),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=departemen')

    await user.click(
      await screen.findByRole('button', { name: 'Tambah subdepartemen di Keuangan' }),
    )
    const panel = await screen.findByRole('dialog', { name: 'Tambah subdepartemen di Keuangan' })
    await user.type(within(panel).getByLabelText(/Nama departemen/), 'Akuntansi')
    await user.click(within(panel).getByRole('button', { name: 'Tambah departemen' }))

    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/departments')).toEqual({
        name: 'Akuntansi',
        parent_id: 'd-fin',
      })
    })
  })

  it('409 saat menghapus departemen yang masih dipakai', async () => {
    const detail = 'Departemen Keuangan masih punya subdepartemen.'
    orgApi(hrAdmin, {
      'DELETE /api/v1/departments/d-fin': () => problem(409, 'conflict', { detail }),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=departemen')

    await user.click(await screen.findByRole('button', { name: 'Hapus Keuangan' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Hapus departemen Keuangan?' })
    await user.click(within(dialog).getByRole('button', { name: 'Hapus departemen' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(detail)
  })

  it('state kosong dengan aksi berikutnya', async () => {
    orgApi(hrAdmin, { 'GET /api/v1/departments': items([]) })
    renderApp('/organisasi?tab=departemen')
    expect(await screen.findByRole('heading', { name: 'Belum ada departemen' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Tambah departemen' })).toHaveLength(2)
  })

  it('state error dengan Coba lagi', async () => {
    orgApi(hrAdmin, { 'GET /api/v1/departments': () => problem(500, 'internal') })
    renderApp('/organisasi?tab=departemen')
    expect(await screen.findByText('Data belum dapat dimuat')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Coba lagi' })).toBeInTheDocument()
  })
})

describe('Organisasi: jabatan dan grade', () => {
  it('jabatan lintas departemen dan nama departemen', async () => {
    orgApi(hrAdmin)
    renderApp('/organisasi?tab=jabatan')

    const table = await screen.findByRole('table', { name: 'Daftar jabatan' })
    expect(await within(table).findByText('Keuangan')).toBeInTheDocument()
    expect(within(table).getByText('Lintas departemen')).toBeInTheDocument()
  })

  it('HR Admin: rentang gaji disembunyikan dan tidak bisa diisi', async () => {
    const api = orgApi(hrAdmin, {
      'GET /api/v1/grades': items(hiddenGrades),
      'PATCH /api/v1/grades/g-3': json(hiddenGrades[0]),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=grade')

    expect(await screen.findByText('Disembunyikan')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ubah G3' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah grade G3' })
    expect(within(panel).queryByLabelText(/Gaji pokok minimum/)).not.toBeInTheDocument()
    await user.clear(within(panel).getByLabelText(/Nama grade/))
    await user.type(within(panel).getByLabelText(/Nama grade/), 'G3A')
    await user.click(within(panel).getByRole('button', { name: 'Simpan grade' }))

    await waitFor(() => {
      expect(api.lastBody('PATCH /api/v1/grades/g-3')).toEqual({ name: 'G3A' })
    })
  })

  it('Payroll Admin: hanya mengubah rentang gaji, tanpa tambah, hapus, atau ganti nama', async () => {
    const api = orgApi(payrollAdmin, {
      'PATCH /api/v1/grades/g-3': json(grades[0]),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=grade')

    expect(await screen.findByText('Rp8.000.000 – Rp12.000.000')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Tambah grade' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Hapus G3' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ubah G3' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah grade G3' })
    expect(within(panel).queryByLabelText(/Nama grade/)).not.toBeInTheDocument()
    expect(within(panel).getByText('Nama grade diubah oleh HR Admin.')).toBeInTheDocument()
    await user.clear(within(panel).getByLabelText(/Gaji pokok maksimum/))
    await user.type(within(panel).getByLabelText(/Gaji pokok maksimum/), '13.500.000')
    await user.click(within(panel).getByRole('button', { name: 'Simpan grade' }))

    await waitFor(() => {
      expect(api.lastBody('PATCH /api/v1/grades/g-3')).toEqual({
        salary_min: 8_000_000,
        salary_max: 13_500_000,
      })
    })
  })

  it('Payroll Admin tidak melihat tombol ubah di jabatan dan departemen', async () => {
    orgApi(payrollAdmin)
    renderApp('/organisasi?tab=jabatan')

    expect(await screen.findByText('Staf Keuangan')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Ubah/ })).not.toBeInTheDocument()
  })

  it('HR Admin menambah grade tanpa mengirim rentang gaji', async () => {
    const api = orgApi(hrAdmin, {
      'GET /api/v1/grades': items(hiddenGrades),
      'POST /api/v1/grades': json(hiddenGrades[0], 201),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=grade')

    await user.click(await screen.findByRole('button', { name: 'Tambah grade' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah grade' })
    expect(within(panel).queryByLabelText(/Gaji pokok/)).not.toBeInTheDocument()
    await user.type(within(panel).getByLabelText(/Nama grade/), 'G4')
    await user.click(within(panel).getByRole('button', { name: 'Tambah grade' }))

    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/grades')).toEqual({ name: 'G4' })
    })
  })

  it('Super Admin: mengubah nama dan rentang sekaligus; menambah tanpa rentang tidak mengirim field rentang', async () => {
    const api = orgApi(superAdmin, {
      'PATCH /api/v1/grades/g-3': json(grades[0]),
      'POST /api/v1/grades': json({ ...grades[0], id: 'g-4', name: 'G4' }, 201),
    })
    const user = userEvent.setup()
    renderApp('/organisasi?tab=grade')

    await user.click(await screen.findByRole('button', { name: 'Ubah G3' }))
    let panel = await screen.findByRole('dialog', { name: 'Ubah grade G3' })
    await user.clear(within(panel).getByLabelText(/Gaji pokok minimum/))
    await user.click(within(panel).getByRole('button', { name: 'Simpan grade' }))
    await waitFor(() => {
      expect(api.lastBody('PATCH /api/v1/grades/g-3')).toEqual({
        name: 'G3',
        salary_min: null,
        salary_max: 12_000_000,
      })
    })
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })

    await user.click(screen.getByRole('button', { name: 'Tambah grade' }))
    panel = await screen.findByRole('dialog', { name: 'Tambah grade' })
    await user.type(within(panel).getByLabelText(/Nama grade/), 'G4')
    await user.click(within(panel).getByRole('button', { name: 'Tambah grade' }))
    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/grades')).toEqual({ name: 'G4' })
    })
  })

  it('Super Admin: rentang gaji tampil dan dicek maksimum ≥ minimum', async () => {
    const api = orgApi(superAdmin)
    const user = userEvent.setup()
    renderApp('/organisasi?tab=grade')

    expect(await screen.findByText('Rp8.000.000 – Rp12.000.000')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ubah G3' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah grade G3' })
    expect(within(panel).getByLabelText(/Gaji pokok minimum/)).toHaveValue('8.000.000')
    await user.clear(within(panel).getByLabelText(/Gaji pokok maksimum/))
    await user.type(within(panel).getByLabelText(/Gaji pokok maksimum/), '7.000.000')
    await user.click(within(panel).getByRole('button', { name: 'Simpan grade' }))

    expect(
      (
        await within(panel).findAllByText(
          'Gaji maksimum tidak boleh lebih kecil dari gaji minimum.',
        )
      ).length,
    ).toBeGreaterThan(0)
    expect(api.calls('PATCH /api/v1/grades/g-3')).toBe(0)
  })
})

describe('Organisasi: bagan', () => {
  const selfId = employee.user.employee_id ?? ''

  it('loading lalu pohon atasan → diri sendiri dan rekan → bawahan, diri sendiri ditandai', async () => {
    let release: () => void = () => undefined
    orgApi(employee, {
      'GET /api/v1/org-chart': () =>
        new Promise<Response>((resolve) => {
          release = () => {
            resolve(Response.json({ items: chartFor(selfId) }))
          }
        }),
    })
    renderApp('/organisasi')

    expect(await screen.findByText('Memuat bagan organisasi')).toBeInTheDocument()
    release()

    const chart = await screen.findByRole('list', { name: 'Bagan organisasi' })
    const top = within(chart).getAllByRole('listitem')[0]
    if (!top) throw new Error('Bagan kosong')
    expect(top).toHaveTextContent(/^Bambang Sutrisno/)
    expect(within(top).getByText('Dewi Lestari')).toBeInTheDocument()
    expect(within(top).getByText('Jabatan belum diisi')).toBeInTheDocument()
    expect(within(top).getByText('Agus Salim')).toBeInTheDocument()
    expect(screen.getByText('(Anda)')).toBeInTheDocument()
    expect(screen.getByText('4 orang dalam jangkauan Anda')).toBeInTheDocument()
  })

  it('error dengan Coba lagi', async () => {
    const api = orgApi(employee, {
      'GET /api/v1/org-chart': [() => problem(500, 'internal'), items(chartFor(selfId))],
    })
    const user = userEvent.setup()
    renderApp('/organisasi')

    expect(await screen.findByText('Bagan organisasi belum dapat dimuat')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Coba lagi' }))
    expect(await screen.findByText('Bambang Sutrisno')).toBeInTheDocument()
    expect(api.calls('GET /api/v1/org-chart')).toBe(2)
  })

  it('admin: bagan dipersempit pilihan cabang di header', async () => {
    writeStoredSelection(localStorage, hrAdmin.user.id, { entityId: null, branchId: 'b-jkt' })
    const urls: string[] = []
    const api = orgApi(hrAdmin, {
      'GET /api/v1/org-chart': (request) => {
        urls.push(new URL(request.url).search)
        return Response.json({ items: [] })
      },
    })
    renderApp('/organisasi?tab=bagan')

    expect(
      await screen.findByRole('heading', { name: 'Bagan organisasi belum tersedia' }),
    ).toBeInTheDocument()
    // Menunggu daftar pemilih dulu, jadi tidak memuat dua kali.
    expect(api.calls('GET /api/v1/org-chart')).toBe(1)
    expect(urls).toEqual([`?entity_id=${ENTITY_A}&branch_id=b-jkt`])
  })
})

describe('Pemilih entitas/cabang dari GET /entities dan /branches', () => {
  it('cabang di entitas luar scope tampil di bawah nama entitasnya, entitas tidak bisa dipilih utuh', async () => {
    orgApi(hrAdmin)
    const user = userEvent.setup()
    renderApp('/organisasi')

    await user.click(await screen.findByRole('button', { name: /Tampilkan data untuk/ }))
    const menu = await screen.findByRole('menu')
    const radios = within(menu)
      .getAllByRole('menuitemradio')
      .map((item) => item.textContent)
    expect(radios).toContain('Surabaya')
    expect(within(menu).getByText('PT Nusantara Digital')).toBeInTheDocument()
    expect(radios.filter((text) => text.includes('PT Nusantara Digital'))).toEqual([])
  })

  it('pilihan tersimpan yang tidak ada di daftar kembali ke Semua entitas dan dihapus', async () => {
    writeStoredSelection(localStorage, hrAdmin.user.id, { entityId: null, branchId: 'b-hilang' })
    orgApi(hrAdmin)
    renderApp('/organisasi')

    await waitFor(() => {
      expect(localStorage.getItem(storageKey(hrAdmin.user.id))).toBeNull()
    })
    expect(screen.getByRole('button', { name: /Tampilkan data untuk/ })).toHaveTextContent(
      'Semua entitas',
    )
  })
})
