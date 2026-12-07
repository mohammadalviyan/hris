import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import type { Me } from '@/features/access/menu'
import { storageKey, writeStoredSelection } from '@/features/work-context/work-context'
import { seriousAxeFindings } from '@/test/axe'
import { fakeApi, type Handler, json, problem, renderApp } from '@/test/fake-api'
import { branches, departments, entities, ENTITY_A, items } from '@/test/org-fixtures'
import { hrAdmin, hrAdminWithoutScope, manager, payrollAdmin, superAdmin } from '@/test/roles'

import { dewi, page, rizky, salaryPage } from './employee-list-fixtures'
import type { EmployeeList } from './employee-list-query'

const EMPLOYEES = 'GET /api/v1/employees'

type Respond = (params: URLSearchParams) => EmployeeList | Response | Promise<Response>

/** `GET /employees` tiruan yang mencatat query string setiap request. */
function listApi(me: Me, respond: Respond, overrides: Record<string, Handler | Handler[]> = {}) {
  const seen: URLSearchParams[] = []
  const handler: Handler = async (request) => {
    const params = new URL(request.url).searchParams
    seen.push(params)
    const result = await respond(params)
    return result instanceof Response ? result : Response.json(result)
  }
  const api = fakeApi({
    'GET /api/v1/auth/me': json(me),
    'GET /api/v1/entities': items(entities),
    'GET /api/v1/branches': items(branches),
    'GET /api/v1/departments': items(departments),
    [EMPLOYEES]: handler,
    'GET /api/v1/employee-drafts': json({ items: [] }),
    ...overrides,
  })
  return {
    ...api,
    seen,
    /** Query string request terakhir ke `GET /employees` sebagai objek. */
    last: () => Object.fromEntries(seen.at(-1) ?? []),
  }
}

/** Tabel setelah data dimuat (bukan kerangka loading). */
async function table() {
  const element = await screen.findByRole('table', { name: 'Daftar karyawan' })
  await waitFor(() => {
    expect(element).not.toHaveAttribute('aria-busy')
  })
  return element
}
const filterLabels = () =>
  screen
    .getAllByRole('combobox')
    .map((box) => document.querySelector(`label[for="${box.id}"]`)?.textContent)

beforeEach(() => {
  localStorage.clear()
})

describe('Daftar karyawan: per peran', () => {
  it('Super Admin melihat semua filter, kolom Gaji, dan tombol Tambah/Impor', async () => {
    const api = listApi(superAdmin, () => salaryPage([rizky, dewi]))
    renderApp('/karyawan')

    const rows = await table()
    expect(within(rows).getByRole('link', { name: 'Rizky Pratama' })).toHaveAttribute(
      'href',
      '/karyawan/e-0001',
    )
    expect(within(rows).getByRole('columnheader', { name: 'Gaji' })).toBeInTheDocument()
    expect(within(rows).getByText('Gaji belum diatur')).toBeInTheDocument()
    expect(within(rows).getByText('Sudah diatur')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Tambah karyawan' })).toHaveAttribute(
      'href',
      '/karyawan/baru',
    )
    expect(screen.getByRole('link', { name: 'Impor CSV' })).toHaveAttribute(
      'href',
      '/karyawan/impor',
    )
    expect(filterLabels()).toEqual([
      'Entitas',
      'Cabang',
      'Departemen',
      'Status kerja',
      'Status',
      'Status gaji',
    ])
    expect(screen.getByText('2 karyawan')).toBeInTheDocument()
    expect(api.last()).toEqual({ limit: '25' })
  })

  it('HR Admin bisa menambah, tetapi tidak melihat filter dan kolom gaji', async () => {
    const api = listApi(hrAdmin, () => page([rizky]))
    // Tautan D01 untuk peran payroll dibuka HR Admin: param gaji diabaikan (server menjawab 403).
    renderApp('/karyawan?salary_status=missing')

    const rows = await table()
    expect(within(rows).queryByRole('columnheader', { name: 'Gaji' })).not.toBeInTheDocument()
    expect(filterLabels()).toEqual(['Entitas', 'Cabang', 'Departemen', 'Status kerja', 'Status'])
    expect(screen.getByRole('link', { name: 'Tambah karyawan' })).toBeInTheDocument()
    expect(api.last()).not.toHaveProperty('salary_status')
    expect(screen.queryByText('Gaji belum diatur')).not.toBeInTheDocument()
  })

  it('Payroll Admin memfilter "Gaji belum diatur" tanpa tombol tambah', async () => {
    const api = listApi(payrollAdmin, () => salaryPage([rizky]))
    const user = userEvent.setup()
    const { router } = renderApp('/karyawan')

    const rows = await table()
    expect(within(rows).getByRole('columnheader', { name: 'Gaji' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Tambah karyawan' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Impor CSV' })).not.toBeInTheDocument()

    await user.selectOptions(screen.getByRole('combobox', { name: 'Status gaji' }), 'missing')
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ salary_status: 'missing' })
    })
    await waitFor(() => {
      expect(api.last()).toEqual({ limit: '25', salary_status: 'missing' })
    })
    expect(screen.getByRole('button', { name: 'Hapus filter Gaji belum diatur' })).toBeVisible()
  })

  it('Atasan hanya melihat tim langsung, tanpa filter entitas, cabang, dan departemen', async () => {
    const api = listApi(manager, () => page([dewi]))
    renderApp('/karyawan?entity_id=x&department_id=d-fin')

    await table()
    expect(screen.getByText('Anggota tim yang atasan langsungnya Anda.')).toBeInTheDocument()
    expect(filterLabels()).toEqual(['Status kerja', 'Status'])
    expect(screen.queryByRole('link', { name: 'Tambah karyawan' })).not.toBeInTheDocument()
    expect(api.calls('GET /api/v1/departments')).toBe(0)
    expect(api.calls('GET /api/v1/entities')).toBe(0)
    // Param dari tautan yang tidak berlaku bagi Atasan tidak dikirim.
    expect(api.last()).toEqual({ limit: '25' })
  })

  it('Atasan tanpa anggota tim melihat state kosong tim', async () => {
    listApi(manager, () => page([]))
    renderApp('/karyawan')

    expect(await screen.findByRole('heading', { name: 'Belum ada anggota tim' })).toBeVisible()
    expect(screen.queryByRole('link', { name: 'Tambah karyawan' })).not.toBeInTheDocument()
  })

  it('HR Admin tanpa lingkup melihat "Lingkup data belum diatur" tanpa memuat daftar', async () => {
    const api = listApi(hrAdminWithoutScope, () => page([rizky]))
    renderApp('/karyawan')

    expect(
      await screen.findByRole('status', { name: 'Lingkup data belum diatur' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Tambah karyawan' })).not.toBeInTheDocument()
    expect(api.calls(EMPLOYEES)).toBe(0)
  })

  it('HR Admin tanpa lingkup yang juga atasan tetap melihat tim langsungnya', async () => {
    listApi({ ...hrAdminWithoutScope, is_manager: true }, () => page([dewi]))
    renderApp('/karyawan')

    expect(
      await screen.findByRole('status', { name: 'Lingkup data belum diatur' }),
    ).toBeInTheDocument()
    expect(within(await table()).getByText('Dewi Lestari')).toBeInTheDocument()
  })
})

describe('Daftar karyawan: state', () => {
  it('menampilkan kerangka baris selama memuat', async () => {
    listApi(hrAdmin, () => new Promise<Response>(() => undefined))
    renderApp('/karyawan')

    expect(await screen.findByText('Memuat daftar karyawan')).toBeInTheDocument()
    expect(screen.getByRole('table', { name: 'Daftar karyawan' })).toHaveAttribute(
      'aria-busy',
      'true',
    )
  })

  it('kosong total: ajakan tambah dan impor untuk HR Admin', async () => {
    listApi(hrAdmin, () => page([]))
    renderApp('/karyawan')

    const heading = await screen.findByRole('heading', { name: 'Belum ada karyawan' })
    const empty = heading.closest<HTMLElement>('[data-slot="empty-state"]')
    if (!empty) throw new Error('state kosong tidak ditemukan')
    expect(within(empty).getByRole('link', { name: 'Tambah karyawan' })).toBeVisible()
    expect(within(empty).getByRole('link', { name: 'Impor CSV' })).toBeVisible()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
  })

  it('kosong total untuk Payroll Admin tanpa ajakan tambah', async () => {
    listApi(payrollAdmin, () => page([]))
    renderApp('/karyawan')

    expect(await screen.findByText('Belum ada karyawan dalam lingkup data Anda.')).toBeVisible()
    expect(screen.queryByRole('link', { name: 'Tambah karyawan' })).not.toBeInTheDocument()
  })

  it('tidak ada hasil: "Hapus filter" mengosongkan filter di URL dan memuat ulang', async () => {
    const api = listApi(hrAdmin, (params) => page(params.has('q') ? [] : [rizky]))
    const user = userEvent.setup()
    const { router } = renderApp('/karyawan?q=zzz&status=inactive&sort=-join_date')

    expect(
      await screen.findByRole('heading', { name: 'Tidak ada karyawan yang cocok' }),
    ).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Hapus filter' }))

    await waitFor(() => {
      expect(router.state.location.search).toEqual({ sort: '-join_date' })
    })
    expect(within(await table()).getByText('Rizky Pratama')).toBeInTheDocument()
    expect(api.last()).toEqual({ limit: '25', sort: '-join_date' })
    expect(screen.getByRole('searchbox', { name: 'Cari karyawan' })).toHaveValue('')
  })

  it('error: pesan dan Coba lagi memuat ulang', async () => {
    listApi(hrAdmin, () => page([rizky]), {
      [EMPLOYEES]: [() => problem(500, 'internal'), () => Response.json(page([rizky]))],
    })
    const user = userEvent.setup()
    renderApp('/karyawan')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Data belum dapat dimuat')
    await user.click(within(alert).getByRole('button', { name: 'Coba lagi' }))
    expect(within(await table()).getByText('Rizky Pratama')).toBeInTheDocument()
  })
})

describe('Daftar karyawan: filter, pencarian, dan sort di URL', () => {
  it('membaca filter dari URL dan mengirimnya ke API', async () => {
    const api = listApi(hrAdmin, () => page([dewi]))
    renderApp(
      '/karyawan?q=dewi&department_id=d-ops&contract_type=pkwt&status=active&sort=-join_date',
    )

    await table()
    expect(api.last()).toEqual({
      q: 'dewi',
      department_id: 'd-ops',
      contract_type: 'pkwt',
      status: 'active',
      sort: '-join_date',
      limit: '25',
    })
    expect(screen.getByRole('searchbox', { name: 'Cari karyawan' })).toHaveValue('dewi')
    expect(screen.getByRole('combobox', { name: 'Status kerja' })).toHaveValue('pkwt')
    expect(screen.getByRole('columnheader', { name: 'Tanggal masuk' })).toHaveAttribute(
      'aria-sort',
      'descending',
    )
    expect(await screen.findByText('Departemen: Operasional')).toBeVisible()
    expect(screen.getByText('Cari: “dewi”')).toBeVisible()
    expect(screen.getByText('Status kerja: PKWT')).toBeVisible()
  })

  it('param yang tidak dikenal atau tidak valid diabaikan', async () => {
    const api = listApi(hrAdmin, () => page([rizky]))
    renderApp('/karyawan?status=hilang&sort=gaji&foo=1&q=%20%20')

    await table()
    expect(api.last()).toEqual({ limit: '25' })
    expect(screen.getByRole('combobox', { name: 'Status' })).toHaveValue('')
    expect(screen.getByRole('columnheader', { name: 'Nama' })).toHaveAttribute(
      'aria-sort',
      'ascending',
    )
    expect(screen.queryByText('Filter aktif:')).not.toBeInTheDocument()
  })

  it('pencarian menunggu jeda mengetik sebelum dikirim', async () => {
    const api = listApi(hrAdmin, () => page([rizky]))
    const user = userEvent.setup()
    const { router } = renderApp('/karyawan')
    await table()

    await user.type(screen.getByRole('searchbox', { name: 'Cari karyawan' }), 'dewi')
    expect(router.state.location.search).toEqual({})

    await waitFor(() => {
      expect(router.state.location.search).toEqual({ q: 'dewi' })
    })
    await waitFor(() => {
      expect(api.last()).toEqual({ q: 'dewi', limit: '25' })
    })
    // Tidak ada request untuk "d", "de", "dew".
    expect(api.seen.map((params) => params.get('q'))).toEqual([null, 'dewi'])
  })

  it('Enter langsung mengirim pencarian', async () => {
    listApi(hrAdmin, () => page([rizky]))
    const user = userEvent.setup()
    const { router } = renderApp('/karyawan')
    await table()

    await user.type(screen.getByRole('searchbox', { name: 'Cari karyawan' }), '00002{Enter}')
    expect(router.state.location.search).toEqual({ q: '00002' })
  })

  it('filter dan sort menulis URL', async () => {
    const api = listApi(hrAdmin, () => page([rizky, dewi]))
    const user = userEvent.setup()
    const { router } = renderApp('/karyawan')
    await table()

    await user.selectOptions(screen.getByRole('combobox', { name: 'Status' }), 'inactive')
    await user.selectOptions(await screen.findByRole('combobox', { name: 'Departemen' }), 'd-pay')
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ status: 'inactive', department_id: 'd-pay' })
    })

    await user.click(screen.getByRole('button', { name: 'Nama' }))
    await waitFor(() => {
      expect(router.state.location.search).toMatchObject({ sort: '-full_name' })
    })
    await user.click(screen.getByRole('button', { name: 'Tanggal masuk' }))
    await waitFor(() => {
      expect(api.last()).toEqual({
        status: 'inactive',
        department_id: 'd-pay',
        sort: 'join_date',
        limit: '25',
      })
    })

    await user.click(screen.getByRole('button', { name: 'Hapus filter Status: Nonaktif' }))
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ department_id: 'd-pay', sort: 'join_date' })
    })
  })
})

describe('Daftar karyawan: entitas dan cabang mengikuti pemilih di header', () => {
  it('memakai pilihan header lalu menuliskannya ke URL', async () => {
    writeStoredSelection(localStorage, hrAdmin.user.id, { entityId: ENTITY_A, branchId: null })
    const api = listApi(hrAdmin, () => page([rizky]))
    const { router } = renderApp('/karyawan')

    await table()
    expect(api.seen.every((params) => params.get('entity_id') === ENTITY_A)).toBe(true)
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ entity_id: ENTITY_A })
    })
    expect(screen.getByText('Entitas: PT Nusantara Teknologi')).toBeVisible()
  })

  it('tautan dengan cabang memindahkan pemilih header ke cabang itu', async () => {
    const api = listApi(hrAdmin, () => page([rizky]))
    renderApp(`/karyawan?branch_id=b-jkt`)

    await table()
    expect(api.last()).toEqual({ entity_id: ENTITY_A, branch_id: 'b-jkt', limit: '25' })
    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Tampilkan data untuk/ })).toHaveTextContent(
        'PT Nusantara Teknologi · Jakarta (Kantor Pusat)',
      )
    })
    expect(localStorage.getItem(storageKey(hrAdmin.user.id))).toContain('b-jkt')
  })

  it('memilih cabang di toolbar juga mengubah pemilih header; chip menghapusnya', async () => {
    const api = listApi(hrAdmin, () => page([rizky]))
    const user = userEvent.setup()
    const { router } = renderApp('/karyawan')
    await table()

    await user.selectOptions(screen.getByRole('combobox', { name: 'Cabang' }), 'b-jkt')
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ entity_id: ENTITY_A, branch_id: 'b-jkt' })
    })
    expect(screen.getByRole('button', { name: /Tampilkan data untuk/ })).toHaveTextContent(
      'Jakarta (Kantor Pusat)',
    )
    await waitFor(() => {
      expect(api.last()).toEqual({ entity_id: ENTITY_A, branch_id: 'b-jkt', limit: '25' })
    })

    await user.click(
      screen.getByRole('button', { name: 'Hapus filter Entitas: PT Nusantara Teknologi' }),
    )
    await waitFor(() => {
      expect(router.state.location.search).toEqual({})
    })
    expect(screen.getByRole('button', { name: /Tampilkan data untuk/ })).toHaveTextContent(
      'Semua entitas',
    )
    expect(screen.queryByText(/^Entitas:/)).not.toBeInTheDocument()
  })

  it('cabang di luar lingkup dari tautan diabaikan', async () => {
    const api = listApi(hrAdmin, () => page([rizky]))
    renderApp('/karyawan?branch_id=b-sby')

    await table()
    expect(api.seen.some((params) => params.has('branch_id'))).toBe(false)
  })
})

describe('Daftar karyawan: paginasi cursor', () => {
  const twoPages: Respond = (params) =>
    params.get('cursor') === 'c2'
      ? page([dewi], { total: 26 })
      : page([rizky], { nextCursor: 'c2', total: 26 })

  it('halaman berikutnya memakai next_cursor; filter baru kembali ke halaman 1 tanpa cursor', async () => {
    const api = listApi(hrAdmin, twoPages)
    const user = userEvent.setup()
    renderApp('/karyawan')
    await table()
    expect(screen.getByText('26 karyawan')).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Halaman berikutnya' }))
    expect(await within(await table()).findByText('Dewi Lestari')).toBeInTheDocument()
    await screen.findByText('Halaman 2')
    expect(api.last()).toEqual({ cursor: 'c2', limit: '25' })

    await user.selectOptions(screen.getByRole('combobox', { name: 'Status kerja' }), 'pkwt')
    await screen.findByText('Halaman 1')
    await waitFor(() => {
      expect(api.last()).toEqual({ contract_type: 'pkwt', limit: '25' })
    })
    // Cursor halaman 2 tidak pernah dikirim bersama filter baru.
    expect(api.seen.some((params) => params.has('cursor') && params.has('contract_type'))).toBe(
      false,
    )

    await user.click(screen.getByRole('button', { name: 'Halaman berikutnya' }))
    await screen.findByText('Halaman 2')
    await user.click(screen.getByRole('button', { name: 'Halaman sebelumnya' }))
    await screen.findByText('Halaman 1')
  })

  it('sort baru juga kembali ke halaman 1', async () => {
    const api = listApi(hrAdmin, twoPages)
    const user = userEvent.setup()
    renderApp('/karyawan')
    await table()

    await user.click(screen.getByRole('button', { name: 'Halaman berikutnya' }))
    await screen.findByText('Halaman 2')
    await user.click(screen.getByRole('button', { name: 'No. karyawan' }))
    await screen.findByText('Halaman 1')
    await waitFor(() => {
      expect(api.last()).toEqual({ sort: 'employee_number', limit: '25' })
    })
  })

  it('cursor ditolak (422 di cursor): kembali ke halaman 1 dengan pemberitahuan', async () => {
    const api = listApi(hrAdmin, (params) =>
      params.has('cursor')
        ? problem(422, 'validation_failed', {
            errors: [
              { field: 'cursor', code: 'invalid', message: 'Cursor tidak cocok dengan filter.' },
            ],
          })
        : page([rizky], { nextCursor: 'c2', total: 26 }),
    )
    const user = userEvent.setup()
    renderApp('/karyawan')
    await table()

    await user.click(screen.getByRole('button', { name: 'Halaman berikutnya' }))

    expect(await screen.findByText(/daftar ditampilkan lagi dari halaman pertama/)).toBeVisible()
    expect(screen.getByText('Halaman 1')).toBeVisible()
    expect(within(await table()).getByText('Rizky Pratama')).toBeInTheDocument()
    expect(screen.queryByText('Data belum dapat dimuat')).not.toBeInTheDocument()
    expect(api.seen.map((params) => params.get('cursor'))).toEqual([null, 'c2'])
  })
})

describe('Daftar karyawan: aksesibilitas dan tata letak', () => {
  it('tidak ada pelanggaran axe serius (Super Admin, dengan filter aktif)', async () => {
    listApi(superAdmin, () => salaryPage([rizky, dewi]))
    renderApp('/karyawan?status=active')
    await table()
    await screen.findByText('Status: Aktif')

    expect(await seriousAxeFindings()).toEqual([])
  })

  it('tidak ada pelanggaran axe serius pada state kosong', async () => {
    listApi(hrAdmin, () => page([]))
    renderApp('/karyawan')
    await screen.findByRole('heading', { name: 'Belum ada karyawan' })

    expect(await seriousAxeFindings()).toEqual([])
  })

  it('tabel dibungkus wadah yang bisa digulir sendiri (375 px)', async () => {
    listApi(hrAdmin, () => page([rizky]))
    renderApp('/karyawan')

    const region = (await table()).closest('[role="region"]')
    expect(region).toHaveClass('overflow-x-auto')
    expect(region).toHaveAttribute('tabindex', '0')
  })
})
