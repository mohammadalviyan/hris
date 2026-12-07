import { createBrowserHistory } from '@tanstack/react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { App } from '@/app/app'
import { createQueryClient } from '@/app/query-client'
import { createAppRouter } from '@/app/router'

import { seriousAxeFindings } from '@/test/axe'
import { json, problem, renderApp } from '@/test/fake-api'
import { hrAdmin, payrollAdmin, superAdmin } from '@/test/roles'

import { ACCESS, bankAccount, detail, EMPLOYEE_ID } from '../detail/detail-fixtures'
import { clearAllFollowUps } from './follow-up-store'
import {
  BASE,
  DRAFT_ID,
  field,
  fillJob,
  fillPersonal,
  formApi,
  next,
  setDate,
  stepHeading,
} from './form-fixtures'

const CREATE = '/karyawan/baru'
const EDIT = `/karyawan/${EMPLOYEE_ID}/ubah`

const stepNames = async () =>
  within(await screen.findByRole('list', { name: 'Langkah form karyawan' }))
    .getAllByRole('listitem')
    .map((item) =>
      item.textContent
        .replace(/\(.*\)/, '')
        .replace(/^\d/, '')
        .trim(),
    )

const save = (user: ReturnType<typeof userEvent.setup>, name = 'Simpan karyawan') =>
  user.click(screen.getByRole('button', { name }))

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  clearAllFollowUps()
})

afterEach(() => {
  // Draf dan isian sensitif tidak pernah ke Web Storage.
  expect(sessionStorage.length).toBe(0)
  for (let index = 0; index < localStorage.length; index += 1) {
    expect(localStorage.key(index)).not.toMatch(/draf|draft|employee/i)
  }
})

describe('K03 langkah per peran', () => {
  it('Super Admin mendapat 4 langkah termasuk Gaji', async () => {
    formApi(superAdmin)
    renderApp(CREATE)
    expect(await stepNames()).toEqual([
      'Data pribadi',
      'Pekerjaan & kontrak',
      'Pajak, BPJS & rekening',
      'Gaji',
    ])
  })

  it('HR Admin mendapat 3 langkah; langkah Gaji tidak dirender', async () => {
    formApi(hrAdmin)
    renderApp(CREATE)
    expect(await stepNames()).toEqual([
      'Data pribadi',
      'Pekerjaan & kontrak',
      'Pajak, BPJS & rekening',
    ])
    expect(screen.getByText(/Gaji diisi oleh Payroll Admin/)).toBeInTheDocument()
  })

  it('Payroll Admin tidak bisa membuka form tambah', async () => {
    formApi(payrollAdmin)
    renderApp(CREATE)
    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
  })
})

describe('K03 validasi', () => {
  it('error tampil saat keluar dari field dan ringkasan tampil saat lanjut; tombol tidak disabled', async () => {
    formApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(CREATE)

    await user.type(await screen.findByLabelText(/^NIK/), '12345')
    await user.tab()
    expect(field('NIK')).toHaveAccessibleDescription(/NIK harus 16 digit angka\./)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()

    const button = screen.getByRole('button', { name: 'Lanjut' })
    expect(button).toBeEnabled()
    await user.click(button)

    const summary = await screen.findByRole('alert')
    expect(summary).toHaveTextContent('Periksa 3 isian sebelum menyimpan')
    expect(
      within(summary).getByRole('link', { name: /Nama lengkap: Isi nama lengkap sesuai KTP/ }),
    ).toBeInTheDocument()
    expect(within(summary).getByRole('link', { name: /Email kerja/ })).toBeInTheDocument()
    expect(summary).toHaveFocus()
    // Tetap di langkah 1.
    expect(await stepHeading()).toHaveTextContent('Data pribadi')
  })

  it('NPWP harus 16 digit', async () => {
    formApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(CREATE)
    await fillPersonal(user)
    await next(user)
    await fillJob(user)
    await next(user)

    await user.type(await screen.findByLabelText(/^NPWP/), '0912')
    await user.tab()
    expect(field('NPWP')).toHaveAccessibleDescription(/NPWP harus 16 digit angka\./)
  })

  it('422 server (NIK dipakai) kembali ke langkah 1 dengan error di field NIK', async () => {
    const api = formApi(hrAdmin, {
      'POST /api/v1/employees': () =>
        problem(422, 'validation', {
          errors: [
            { field: 'nik', code: 'duplicate', message: 'NIK sudah dipakai karyawan lain.' },
          ],
        }),
    })
    const user = userEvent.setup()
    renderApp(CREATE)
    await fillPersonal(user)
    await next(user)
    await fillJob(user)
    await next(user)
    await save(user)

    expect(await stepHeading()).toHaveTextContent('Data pribadi')
    await waitFor(() => {
      expect(field('NIK')).toHaveAccessibleDescription(/NIK sudah dipakai karyawan lain\./)
    })
    expect(screen.getByRole('alert')).toHaveTextContent('NIK: NIK sudah dipakai karyawan lain.')
    expect(api.calls(`PUT ${BASE}/bpjs`)).toBe(0)
  })
})

describe('K03 simpan', () => {
  it('HR Admin: POST tanpa gaji, pesan "Gaji diisi oleh Payroll Admin", lalu ke detail', async () => {
    const api = formApi(hrAdmin)
    const user = userEvent.setup()
    const { router } = renderApp(CREATE)
    await fillPersonal(user)
    await next(user)
    await fillJob(user)
    await next(user)
    await user.selectOptions(await screen.findByLabelText(/^Status PTKP/), 'K/1')
    await user.type(field('No. KPJ BPJS Ketenagakerjaan'), '12345678')
    await user.selectOptions(field('Bank'), '014')
    await user.type(field('Nomor rekening'), '1234567890')
    await user.type(field('Nama pemilik rekening'), 'Andi Saputra')
    await save(user)

    expect(
      await screen.findByText(
        'Andi Saputra disimpan dengan status Gaji belum diatur. Gaji diisi oleh Payroll Admin',
      ),
    ).toBeInTheDocument()
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/karyawan/${EMPLOYEE_ID}`)
    })
    expect(
      await screen.findByText(/Gaji diisi oleh Payroll Admin\. Sampai gaji/),
    ).toBeInTheDocument()

    const body = api.lastBody('POST /api/v1/employees') as Record<string, unknown>
    expect(body).not.toHaveProperty('salary')
    expect(body).toMatchObject({
      full_name: 'Andi Saputra',
      nik: '3174010101900012',
      join_date: '2026-12-01',
      job: { entity_id: '0193a5d2-0000-7000-8000-00000000e001', branch_id: 'b-jkt' },
      contract: { type: 'pkwtt', start_date: '2026-12-01' },
    })
    expect(api.lastBody(`PUT ${BASE}/tax-profile`)).toEqual({
      effective_from: '2026-12-01',
      ptkp_status: 'K/1',
    })
    expect(api.lastBody(`POST ${BASE}/bank-accounts`)).toEqual({
      bank_code: '014',
      account_number: '1234567890',
      account_name: 'Andi Saputra',
    })
    expect(api.calls(`POST ${BASE}/salary`)).toBe(0)
  })

  it('Super Admin: gaji di bawah upah minimum memberi peringatan kuning dan wajib alasan', async () => {
    const api = formApi(superAdmin)
    const user = userEvent.setup()
    renderApp(CREATE)
    await fillPersonal(user)
    await next(user)
    await fillJob(user)
    await next(user)
    await next(user)

    const salaryInput = await screen.findByLabelText(/^Gaji pokok per bulan/)
    expect(field('Berlaku mulai')).toHaveValue('2026-12-01')
    await user.type(salaryInput, '4000000')
    expect(salaryInput).toHaveValue('4.000.000')
    expect(salaryInput).toHaveAccessibleDescription(
      /Di bawah upah minimum DKI Jakarta Rp5\.396\.761/,
    )

    await save(user)
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Isi alasan gaji di bawah upah minimum.',
    )
    expect(api.calls('POST /api/v1/employees')).toBe(0)

    await user.type(field('Alasan di bawah upah minimum'), 'Paruh waktu sesuai perjanjian kerja')
    await save(user)
    await waitFor(() => {
      expect(api.calls(`POST ${BASE}/salary`)).toBe(1)
    })
    expect(api.lastBody(`POST ${BASE}/salary`)).toEqual({
      effective_from: '2026-12-01',
      base_salary: 4_000_000,
      below_min_wage_reason: 'Paruh waktu sesuai perjanjian kerja',
    })
    expect(await screen.findByText('Andi Saputra disimpan')).toBeInTheDocument()
  })

  it('Super Admin: cabang tanpa nominal upah minimum menampilkan catatan info', async () => {
    formApi(superAdmin)
    const user = userEvent.setup()
    renderApp(CREATE)
    await fillPersonal(user)
    await next(user)
    await fillJob(user, 'b-sby')
    await next(user)
    await next(user)

    const note = await screen.findByText('Upah minimum belum dapat diperiksa')
    expect(note.closest('[data-slot="banner"]')).toHaveAttribute('data-tone', 'info')
    await user.type(field('Gaji pokok per bulan'), '3000000')
    expect(screen.queryByLabelText(/^Alasan di bawah upah minimum/)).not.toBeInTheDocument()
  })

  it('gagal setelah karyawan dibuat: tetap ke detail dengan banner bagian yang belum tersimpan', async () => {
    const api = formApi(superAdmin, {
      [`PUT ${BASE}/bpjs`]: () => problem(500, 'internal'),
    })
    const user = userEvent.setup()
    const { router } = renderApp(CREATE)
    await fillPersonal(user)
    await next(user)
    await fillJob(user)
    await next(user)
    await user.type(await screen.findByLabelText(/^No\. KPJ/), '12345678')
    await next(user)
    await user.type(await screen.findByLabelText(/^Gaji pokok per bulan/), '12.500.000')
    await save(user)

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/karyawan/${EMPLOYEE_ID}`)
    })
    const banner = await screen.findByText('Karyawan tersimpan, tetapi data BPJS belum tersimpan')
    const box = banner.closest<HTMLElement>('[data-slot="banner"]')
    if (box === null) throw new Error('banner tidak ditemukan')
    expect(box).toHaveTextContent('Terjadi gangguan di server')
    expect(within(box).getByRole('link', { name: 'Lengkapi data' })).toHaveAttribute(
      'href',
      `/karyawan/${EMPLOYEE_ID}/ubah?langkah=3`,
    )
    // Bagian lain tetap disimpan; karyawan tidak dibuat dua kali.
    expect(api.calls(`POST ${BASE}/salary`)).toBe(1)
    expect(api.calls('POST /api/v1/employees')).toBe(1)
  })
})

function editApi(overrides = {}) {
  return formApi(hrAdmin, {
    [`GET ${BASE}`]: json(detail(ACCESS.hrAdmin)),
    [`GET ${BASE}/tax-profile`]: json({
      current: {
        effective_from: '2024-03-01',
        npwp_masked: '0912********3456',
        ptkp_status: 'K/1',
        ter_category: 'A',
        is_current: true,
      },
      history: [],
    }),
    [`GET ${BASE}/bpjs`]: json({
      bpjs_tk_number: '12345678',
      bpjs_kes_number: null,
      jp_enrolled: true,
      extra_family_count: 0,
      updated_at: '2024-03-01T09:00:00+07:00',
    }),
    [`GET ${BASE}/bank-accounts`]: json({ items: [bankAccount] }),
    [`PATCH ${BASE}`]: json(detail(ACCESS.hrAdmin)),
    [`POST ${BASE}/jobs`]: json({}, 201),
    ...overrides,
  })
}

describe('K03 mode ubah', () => {
  it('nilai sensitif tetap ter-mask; NIK baru dikirim hanya bila diketik', async () => {
    const api = editApi()
    const user = userEvent.setup()
    renderApp(EDIT)

    const nik = await screen.findByLabelText(/^NIK baru/)
    expect(nik).toHaveValue('')
    expect(nik).toHaveAccessibleDescription(/3174\*\*\*\*\*\*\*\*0012/)
    expect(field('Nama lengkap')).toHaveValue('Rizky Pratama')
    expect(screen.queryByText('3174010101900012')).not.toBeInTheDocument()
    expect(await stepNames()).toHaveLength(3)

    await user.click(screen.getByRole('button', { name: 'Lanjut' }))
    await user.click(screen.getByRole('button', { name: 'Lanjut' }))
    expect(await screen.findByText(/NPWP 0912\*\*\*\*\*\*\*\*3456/)).toBeInTheDocument()
    expect(screen.getByText(/BCA \*\*\*\*\*\*7890/)).toBeInTheDocument()
    expect(field('Nomor rekening')).toHaveValue('')
    expect(api.calls(`POST ${BASE}/reveal`)).toBe(0)

    await user.click(screen.getByRole('button', { name: 'Kembali' }))
    await user.click(screen.getByRole('button', { name: 'Kembali' }))
    await user.type(await screen.findByLabelText(/^NIK baru/), '3174010101900099')
    await user.click(screen.getByRole('button', { name: 'Simpan perubahan' }))
    await waitFor(() => {
      expect(api.lastBody(`PATCH ${BASE}`)).toEqual({ nik: '3174010101900099' })
    })
  })

  it('perubahan jabatan wajib tanggal berlaku dan disimpan sebagai jabatan baru', async () => {
    const api = editApi()
    const user = userEvent.setup()
    renderApp(`${EDIT}?langkah=2`)

    await user.selectOptions(await screen.findByLabelText(/^Grade/), '')
    await user.click(screen.getByRole('button', { name: 'Simpan perubahan' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Isi tanggal berlaku jabatan baru.')
    expect(api.calls(`POST ${BASE}/jobs`)).toBe(0)

    setDate('Jabatan baru berlaku mulai', '2027-01-01')
    await user.click(screen.getByRole('button', { name: 'Simpan perubahan' }))
    await waitFor(() => {
      expect(api.calls(`POST ${BASE}/jobs`)).toBe(1)
    })
    expect(api.lastBody(`POST ${BASE}/jobs`)).toMatchObject({
      effective_from: '2027-01-01',
      entity_id: '0193a5d2-0000-7000-8000-00000000e001',
      manager_employee_id: '0193a5d2-0000-7000-8000-0000000000a9',
      work_pattern: '5_day',
    })
    expect(api.lastBody(`POST ${BASE}/jobs`)).not.toHaveProperty('grade_id')
    expect(api.calls(`PATCH ${BASE}`)).toBe(0)
  })
})

describe('K03 draf', () => {
  it('simpan draf, lanjutkan dari URL di langkahnya', async () => {
    const api = formApi(hrAdmin)
    const user = userEvent.setup()
    const first = renderApp(CREATE)
    await fillPersonal(user)
    await next(user)
    await screen.findByLabelText(/^Entitas/)
    await user.click(screen.getByRole('button', { name: 'Simpan draf' }))

    expect(await screen.findByText('Draf disimpan')).toBeInTheDocument()
    // HR Admin: tanpa langkah Gaji di payload (server menolak `payload.salary`).
    const body = api.lastBody('POST /api/v1/employee-drafts') as {
      step: number
      title: string
      payload: Record<string, unknown>
    }
    expect(body.step).toBe(2)
    expect(body.title).toBe('Andi Saputra')
    expect(body.payload).toMatchObject({ full_name: 'Andi Saputra', nik: '3174010101900012' })
    expect(body.payload).not.toHaveProperty('salary')
    await waitFor(() => {
      expect(first.router.state.location.search).toHaveProperty('draf')
    })
    const draftId = (first.router.state.location.search as { draf: string }).draf
    await user.click(screen.getByRole('button', { name: 'Draf tersimpan (1)' }))
    expect(await screen.findByText('Andi Saputra')).toBeInTheDocument()
    first.unmount()

    renderApp(`${CREATE}?draf=${draftId}`)
    expect(await stepHeading()).toHaveTextContent('Pekerjaan & kontrak')
    await user.click(screen.getByRole('button', { name: 'Kembali' }))
    expect(field('Nama lengkap')).toHaveValue('Andi Saputra')
    expect(field('NIK')).toHaveValue('3174010101900012')
  })

  it('keluar dengan isian belum disimpan menawarkan simpan draf', async () => {
    formApi(hrAdmin)
    const user = userEvent.setup()
    const { router } = renderApp(CREATE)
    await user.type(await screen.findByLabelText(/^Nama lengkap/), 'Siti Nurhaliza')

    await user.click(screen.getByRole('link', { name: 'Kembali ke daftar karyawan' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Simpan draf sebelum keluar?' })
    await user.click(within(dialog).getByRole('button', { name: 'Lanjut mengisi' }))
    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    })
    expect(router.state.location.pathname).toBe(CREATE)

    await user.click(screen.getByRole('link', { name: 'Kembali ke daftar karyawan' }))
    await user.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Simpan draf' }),
    )
    await waitFor(() => {
      expect(router.state.location.pathname).toBe('/karyawan')
    })

    await router.navigate({ to: '/karyawan/baru' })
    await user.click(await screen.findByRole('button', { name: 'Draf tersimpan (1)' }))
    expect(await screen.findByText('Siti Nurhaliza')).toBeInTheDocument()
  })

  it('Super Admin: draf memuat langkah Gaji; simpan kedua memakai PUT', async () => {
    const api = formApi(superAdmin)
    const user = userEvent.setup()
    renderApp(CREATE)
    await fillPersonal(user)
    await user.click(screen.getByRole('button', { name: 'Simpan draf' }))
    expect(await screen.findByText('Draf disimpan')).toBeInTheDocument()
    expect(api.lastBody('POST /api/v1/employee-drafts')).toMatchObject({
      step: 1,
      payload: { salary: { base_salary: '' } },
    })

    await next(user)
    await screen.findByLabelText(/^Entitas/)
    await user.click(screen.getByRole('button', { name: 'Simpan draf' }))
    await waitFor(() => {
      expect(api.calls(`PUT /api/v1/employee-drafts/${DRAFT_ID}`)).toBe(1)
    })
    expect(api.calls('POST /api/v1/employee-drafts')).toBe(1)
    expect(api.lastBody(`PUT /api/v1/employee-drafts/${DRAFT_ID}`)).toMatchObject({ step: 2 })
  })

  it('draf dihapus setelah karyawan berhasil disimpan', async () => {
    const api = formApi(hrAdmin)
    const user = userEvent.setup()
    const { router } = renderApp(CREATE)
    await fillPersonal(user)
    await user.click(screen.getByRole('button', { name: 'Simpan draf' }))
    expect(await screen.findByText('Draf disimpan')).toBeInTheDocument()
    await next(user)
    await fillJob(user)
    await next(user)
    await screen.findByLabelText(/^Status PTKP/)
    await save(user)

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/karyawan/${EMPLOYEE_ID}`)
    })
    expect(api.calls(`DELETE /api/v1/employee-drafts/${DRAFT_ID}`)).toBe(1)
  })

  it('draf ditolak server (batas draf): alasan dari server tampil', async () => {
    formApi(hrAdmin, {
      'POST /api/v1/employee-drafts': () =>
        problem(409, 'conflict', { detail: 'Anda sudah punya 20 draf aktif.' }),
    })
    const user = userEvent.setup()
    renderApp(CREATE)
    await user.type(await screen.findByLabelText(/^Nama lengkap/), 'Siti')
    await user.click(screen.getByRole('button', { name: 'Simpan draf' }))
    expect(
      await screen.findByText('Draf belum tersimpan. Anda sudah punya 20 draf aktif.'),
    ).toBeInTheDocument()
  })

  it('K01 menampilkan "Draf tersimpan" hanya bila ada draf', async () => {
    const draft = {
      id: DRAFT_ID,
      employee_id: null,
      step: 2,
      title: '',
      created_at: '2026-12-07T09:00:00+07:00',
      updated_at: '2026-12-07T10:00:00+07:00',
      expires_at: '2027-01-06T10:00:00+07:00',
    }
    formApi(hrAdmin, {
      'GET /api/v1/employee-drafts': json({
        // Draf ubah karyawan (employee_id terisi) tidak ikut daftar draf tambah.
        items: [draft, { ...draft, id: 'lain', employee_id: EMPLOYEE_ID }],
      }),
    })
    const user = userEvent.setup()
    renderApp('/karyawan')
    await user.click(await screen.findByRole('button', { name: 'Draf tersimpan (1)' }))
    const panel = await screen.findByRole('dialog', { name: 'Draf tersimpan' })
    expect(within(panel).getByText('Tanpa nama')).toBeInTheDocument()
    expect(within(panel).getByRole('link', { name: 'Lanjutkan' })).toHaveAttribute(
      'href',
      `/karyawan/baru?draf=${DRAFT_ID}`,
    )
  })

  it('K01 tanpa draf tidak menampilkan tombol draf', async () => {
    const api = formApi(hrAdmin)
    renderApp('/karyawan')
    await screen.findByRole('link', { name: /Tambah karyawan/ })
    await waitFor(() => {
      expect(api.calls('GET /api/v1/employee-drafts')).toBe(1)
    })
    expect(screen.queryByRole('button', { name: /Draf tersimpan/ })).not.toBeInTheDocument()
  })

  it('menutup tab dengan isian belum disimpan memicu peringatan browser', async () => {
    // Listener beforeunload dipasang browser history (memory history di renderApp tidak).
    formApi(hrAdmin)
    window.history.replaceState(null, '', CREATE)
    const history = createBrowserHistory()
    const queryClient = createQueryClient({ defaultOptions: { queries: { retry: false } } })
    const { unmount } = render(
      <App queryClient={queryClient} router={createAppRouter(queryClient, history)} />,
    )
    const user = userEvent.setup()
    const name = await screen.findByLabelText(/^Nama lengkap/)

    const clean = new Event('beforeunload', { cancelable: true })
    fireEvent(window, clean)
    expect(clean.defaultPrevented).toBe(false)

    await user.type(name, 'Siti')
    const dirty = new Event('beforeunload', { cancelable: true })
    fireEvent(window, dirty)
    expect(dirty.defaultPrevented).toBe(true)
    unmount()
    history.destroy()
    window.history.replaceState(null, '', '/')
  })
})

describe('K03 aksesibilitas', () => {
  it('tanpa temuan axe serius di langkah 1 dan langkah Gaji', async () => {
    formApi(superAdmin)
    const user = userEvent.setup()
    renderApp(CREATE)
    await screen.findByLabelText(/^Nama lengkap/)
    expect(await seriousAxeFindings()).toEqual([])

    await fillPersonal(user)
    await next(user)
    await fillJob(user)
    await next(user)
    await next(user)
    await user.type(await screen.findByLabelText(/^Gaji pokok per bulan/), '1000000')
    expect(await seriousAxeFindings()).toEqual([])
  })
})
