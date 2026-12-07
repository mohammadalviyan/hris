import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import type { Me } from '@/features/access/menu'
import { seriousAxeFindings } from '@/test/axe'
import { fakeApi, type Handler, json, problem, renderApp } from '@/test/fake-api'
import { hrAdmin, manager, payrollAdmin, superAdmin } from '@/test/roles'

import {
  ACCESS,
  BANK_ACCOUNT_ID,
  bankAccount,
  CONTRACT_ID,
  currentContract,
  currentJob,
  detail,
  DOCUMENT_ID,
  EMPLOYEE_ID,
  futureJob,
  knownMinWage,
  ktp,
  salary,
  unavailableMinWage,
} from './detail-fixtures'
import type { EmployeeDetail } from './employee-api'
import type { HistoryPage } from './history-api'

const BASE = `/api/v1/employees/${EMPLOYEE_ID}`
const DETAIL = `GET ${BASE}`
const PAGE = `/karyawan/${EMPLOYEE_ID}`
const STORAGE_PATH = '/hris/tenants/nusantara/employees/b1/ktp.pdf'
const UPLOAD_URL = `http://minio.localhost:9000${STORAGE_PATH}?X-Amz-Signature=abc`

function detailApi(
  me: Me,
  employee: EmployeeDetail,
  overrides: Record<string, Handler | Handler[]> = {},
) {
  return fakeApi({
    'GET /api/v1/auth/me': json(me),
    'GET /api/v1/entities': json({ items: [] }),
    'GET /api/v1/branches': json({ items: [] }),
    [DETAIL]: json(employee),
    ...overrides,
  })
}

const tabNames = async () =>
  within(await screen.findByRole('tablist', { name: 'Data karyawan' }))
    .getAllByRole('tab')
    .map((tab) => tab.textContent)

beforeEach(() => {
  localStorage.clear()
})

describe('K02 Detail karyawan: tab menurut access', () => {
  it('HR Admin melihat Dokumen tanpa Gaji, dan tab Gaji dari URL kembali ke Ringkasan', async () => {
    const api = detailApi(hrAdmin, detail(ACCESS.hrAdmin))
    renderApp(`${PAGE}?tab=gaji`)

    expect(
      await screen.findByRole('heading', { level: 1, name: 'Rizky Pratama' }),
    ).toBeInTheDocument()
    expect(await tabNames()).toEqual([
      'Ringkasan',
      'Data pribadi',
      'Pekerjaan',
      'Kontrak',
      'Keluarga & pajak',
      'BPJS & rekening',
      'Dokumen',
      'Riwayat perubahan',
    ])
    expect(screen.getByRole('tab', { name: 'Ringkasan' })).toHaveAttribute('aria-selected', 'true')
    expect(api.calls(`GET ${BASE}/salary`)).toBe(0)
  })

  it('Payroll Admin melihat Gaji tanpa Dokumen dan tanpa tombol Tampilkan NIK', async () => {
    detailApi(payrollAdmin, detail(ACCESS.payrollAdmin))
    renderApp(`${PAGE}?tab=pribadi`)

    const tabs = await tabNames()
    expect(tabs).toContain('Gaji')
    expect(tabs).not.toContain('Dokumen')
    expect(await screen.findByText('3174********0012')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Tampilkan NIK' })).not.toBeInTheDocument()
  })

  it('Super Admin melihat semua tab', async () => {
    detailApi(superAdmin, detail(ACCESS.superAdmin))
    renderApp(PAGE)

    const tabs = await tabNames()
    expect(tabs).toContain('Gaji')
    expect(tabs).toContain('Dokumen')
  })

  it('Atasan tanpa Gaji, Dokumen, tombol Tampilkan, dan Nonaktifkan', async () => {
    detailApi(manager, detail(ACCESS.manager), {
      [`GET ${BASE}/bank-accounts`]: json({ items: [bankAccount] }),
      [`GET ${BASE}/bpjs`]: json({
        bpjs_tk_number: null,
        bpjs_kes_number: null,
        jp_enrolled: true,
        extra_family_count: 0,
        updated_at: null,
      }),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=bpjs-rekening`)

    const tabs = await tabNames()
    expect(tabs).not.toContain('Gaji')
    expect(tabs).not.toContain('Dokumen')
    expect(await screen.findByText('******7890')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Tampilkan Nomor rekening BCA' }),
    ).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Lainnya' }))
    expect(await screen.findByRole('menuitem', { name: 'Cetak halaman' })).toBeInTheDocument()
    expect(screen.queryByRole('menuitem', { name: /Nonaktifkan/ })).not.toBeInTheDocument()
  })
})

describe('K02: tampilkan data sensitif', () => {
  it('Tampilkan NIK memanggil reveal dan menampilkan nilai asli', async () => {
    const api = detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`POST ${BASE}/reveal`]: json({ field: 'nik', value: '3174010101900012' }),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=pribadi`)

    await user.click(await screen.findByRole('button', { name: 'Tampilkan NIK' }))

    expect(await screen.findByText('3174010101900012')).toBeInTheDocument()
    expect(api.lastBody(`POST ${BASE}/reveal`)).toEqual({ field: 'nik' })
    expect(screen.getByRole('button', { name: 'Sembunyikan NIK' })).toBeInTheDocument()
  })

  it('Tampilkan nomor rekening mengirim id rekening', async () => {
    const api = detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/bank-accounts`]: json({ items: [bankAccount] }),
      [`GET ${BASE}/bpjs`]: json({
        bpjs_tk_number: '12345678901',
        bpjs_kes_number: '0001234567890',
        jp_enrolled: true,
        extra_family_count: 1,
        updated_at: '2026-01-02T09:00:00+07:00',
      }),
      [`POST ${BASE}/reveal`]: json({ field: 'bank_account', value: '1234567890' }),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=bpjs-rekening`)

    await user.click(await screen.findByRole('button', { name: 'Tampilkan Nomor rekening BCA' }))

    expect(await screen.findByText('1234567890')).toBeInTheDocument()
    expect(api.lastBody(`POST ${BASE}/reveal`)).toEqual({
      field: 'bank_account',
      bank_account_id: BANK_ACCOUNT_ID,
    })
  })
})

describe('K02: peringatan di header', () => {
  it('kontrak, total PKWT, dan data wajib belum lengkap', async () => {
    detailApi(
      hrAdmin,
      detail(ACCESS.hrAdmin, {
        warnings: [
          {
            code: 'contract_ending_soon',
            message: 'Kontrak PKWT berakhir 31 Des 2026 (25 hari lagi).',
            contract_id: CONTRACT_ID,
            days_remaining: 25,
          },
          {
            code: 'pkwt_total_exceeded',
            message: 'Total masa PKWT 5 tahun 2 bulan, melebihi batas 5 tahun.',
            contract_id: CONTRACT_ID,
          },
        ],
        missing_fields: ['birth_date', 'tax_profile', 'bank_account'],
      }),
    )
    renderApp(PAGE)

    const warnings = await screen.findByRole('group', { name: 'Peringatan' })
    expect(within(warnings).getByText('Kontrak segera berakhir')).toBeInTheDocument()
    expect(
      within(warnings).getByText('Kontrak PKWT berakhir 31 Des 2026 (25 hari lagi).'),
    ).toBeInTheDocument()
    expect(within(warnings).getByText('Total PKWT lebih dari 5 tahun')).toBeInTheDocument()
    expect(within(warnings).getByText('Data wajib belum lengkap')).toBeInTheDocument()
    expect(
      within(warnings).getByText('Lengkapi tanggal lahir, profil pajak, dan rekening bank.'),
    ).toBeInTheDocument()
    expect(within(warnings).queryByRole('button', { name: 'Atur gaji' })).not.toBeInTheDocument()
  })

  it('kode peringatan baru dari API (mis. wajah belum terdaftar) tetap tampil dengan pesannya', async () => {
    detailApi(
      hrAdmin,
      detail(ACCESS.hrAdmin, {
        warnings: [
          {
            // Kode ini belum ada di kontrak; dipakai untuk memastikan peringatan baru tidak hilang.
            code: 'face_not_enrolled' as EmployeeDetail['warnings'][number]['code'],
            message: 'Wajah belum didaftarkan untuk clock-in.',
          },
        ],
      }),
    )
    renderApp(PAGE)

    const warnings = await screen.findByRole('group', { name: 'Peringatan' })
    expect(
      within(warnings).getByText('Wajah belum didaftarkan untuk clock-in.'),
    ).toBeInTheDocument()
  })

  it('gaji belum diatur untuk Payroll Admin dengan tombol Atur gaji ke tab Gaji', async () => {
    const api = detailApi(
      payrollAdmin,
      detail(ACCESS.payrollAdmin, {
        salary_status: 'missing',
        warnings: [
          { code: 'salary_missing', message: 'Gaji belum diatur untuk karyawan aktif ini.' },
        ],
      }),
      { [`GET ${BASE}/salary`]: json(salary({ current: null, history: [] })) },
    )
    const user = userEvent.setup()
    renderApp(PAGE)

    const warnings = await screen.findByRole('group', { name: 'Peringatan' })
    expect(within(warnings).getByText('Gaji belum diatur')).toBeInTheDocument()
    await user.click(within(warnings).getByRole('button', { name: 'Atur gaji' }))

    expect(await screen.findByRole('tab', { name: 'Gaji' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    expect(
      await screen.findByText('Belum ada gaji yang berlaku hari ini.', { exact: false }),
    ).toBeInTheDocument()
    expect(api.calls(`GET ${BASE}/salary`)).toBe(1)
  })
})

describe('K02: tab Gaji', () => {
  async function openAddSalary(user: ReturnType<typeof userEvent.setup>) {
    await user.click(await screen.findByRole('button', { name: 'Tambah gaji' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah gaji' })
    fireEvent.change(within(panel).getByLabelText(/Berlaku mulai/), {
      target: { value: '2027-01-01' },
    })
    return panel
  }

  it('gaji di bawah upah minimum tanpa alasan ditolak, lalu tersimpan dengan alasan', async () => {
    const api = detailApi(payrollAdmin, detail(ACCESS.payrollAdmin), {
      [`GET ${BASE}/salary`]: json(salary({ min_wage: unavailableMinWage })),
      [`POST ${BASE}/salary`]: [
        () =>
          problem(422, 'validation', {
            errors: [
              {
                field: 'below_min_wage_reason',
                code: 'below_min_wage',
                message: 'Gaji pokok di bawah upah minimum Kota Jakarta Pusat. Isi alasannya.',
              },
            ],
            min_wage: { ...knownMinWage, status: 'below' },
          }),
        json(
          {
            assignment: {
              id: '0193a5d2-0000-7000-8000-000000005a02',
              effective_from: '2027-01-01',
              base_salary: 4_000_000,
              below_min_wage_reason: 'Pekerja paruh waktu',
              is_current: false,
              created_at: '2026-12-06T09:00:00+07:00',
            },
            warnings: [
              {
                code: 'below_min_wage',
                message: 'Gaji pokok Rp4.000.000 di bawah upah minimum Rp5.396.761.',
              },
            ],
            min_wage: { ...knownMinWage, status: 'below' },
          },
          201,
        ),
      ],
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=gaji`)

    expect(await screen.findByText('Upah minimum belum dapat diperiksa')).toBeInTheDocument()
    expect(screen.getByText('Rp12.500.000')).toBeInTheDocument()

    const panel = await openAddSalary(user)
    await user.type(within(panel).getByLabelText(/Gaji pokok/), '4.000.000')
    expect(within(panel).queryByLabelText(/Alasan di bawah upah minimum/)).not.toBeInTheDocument()
    await user.click(within(panel).getByRole('button', { name: 'Simpan gaji' }))

    const reason = await within(panel).findByLabelText(/Alasan di bawah upah minimum/)
    expect(
      await within(panel).findAllByText(
        'Gaji pokok di bawah upah minimum Kota Jakarta Pusat. Isi alasannya.',
      ),
    ).not.toHaveLength(0)
    expect(
      within(panel).getByText(/Di bawah upah minimum Kota Jakarta Pusat Rp5\.396\.761/),
    ).toBeInTheDocument()
    expect(api.lastBody(`POST ${BASE}/salary`)).toEqual({
      effective_from: '2027-01-01',
      base_salary: 4_000_000,
    })

    await user.type(reason, 'Pekerja paruh waktu')
    await user.click(within(panel).getByRole('button', { name: 'Simpan gaji' }))

    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Tambah gaji' })).not.toBeInTheDocument()
    })
    expect(api.lastBody(`POST ${BASE}/salary`)).toEqual({
      effective_from: '2027-01-01',
      base_salary: 4_000_000,
      below_min_wage_reason: 'Pekerja paruh waktu',
    })
    expect(
      await screen.findByText('Gaji baru disimpan, berlaku mulai 1 Jan 2027'),
    ).toBeInTheDocument()
    expect(
      screen.getByText('Gaji pokok Rp4.000.000 di bawah upah minimum Rp5.396.761.'),
    ).toBeInTheDocument()
  })

  it('upah minimum yang sudah diketahui langsung memunculkan peringatan dan field alasan', async () => {
    detailApi(superAdmin, detail(ACCESS.superAdmin), {
      [`GET ${BASE}/salary`]: json(salary()),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=gaji`)

    expect(await screen.findByText('Rp5.396.761')).toBeInTheDocument()
    const panel = await openAddSalary(user)
    await user.type(within(panel).getByLabelText(/Gaji pokok/), '5000000')

    expect(
      within(panel).getByText(/Di bawah upah minimum Kota Jakarta Pusat Rp5\.396\.761/),
    ).toBeInTheDocument()
    expect(within(panel).getByLabelText(/Alasan di bawah upah minimum/)).toBeInTheDocument()
  })

  it('gaji di atas upah minimum tersimpan tanpa alasan; min_wage_unavailable tampil sebagai info', async () => {
    const api = detailApi(payrollAdmin, detail(ACCESS.payrollAdmin), {
      [`GET ${BASE}/salary`]: json(salary({ min_wage: unavailableMinWage })),
      [`POST ${BASE}/salary`]: json(
        {
          assignment: {
            id: '0193a5d2-0000-7000-8000-000000005a03',
            effective_from: '2027-01-01',
            base_salary: 13_750_000,
            below_min_wage_reason: null,
            is_current: false,
            created_at: '2026-12-06T09:00:00+07:00',
          },
          warnings: [
            {
              code: 'min_wage_unavailable',
              message: 'Upah minimum 2027 belum tersedia; pemeriksaan upah minimum dilewati.',
            },
          ],
          min_wage: unavailableMinWage,
        },
        201,
      ),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=gaji`)

    const panel = await openAddSalary(user)
    await user.type(within(panel).getByLabelText(/Gaji pokok/), 'Rp13.750.000')
    await user.click(within(panel).getByRole('button', { name: 'Simpan gaji' }))

    expect(
      await screen.findByText(
        'Upah minimum 2027 belum tersedia; pemeriksaan upah minimum dilewati.',
      ),
    ).toBeInTheDocument()
    expect(api.lastBody(`POST ${BASE}/salary`)).toEqual({
      effective_from: '2027-01-01',
      base_salary: 13_750_000,
    })
  })

  it('gaji pokok bukan rupiah penuh ditolak di form tanpa memanggil API', async () => {
    const api = detailApi(payrollAdmin, detail(ACCESS.payrollAdmin), {
      [`GET ${BASE}/salary`]: json(salary()),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=gaji`)

    const panel = await openAddSalary(user)
    await user.type(within(panel).getByLabelText(/Gaji pokok/), '12500000,50')
    await user.click(within(panel).getByRole('button', { name: 'Simpan gaji' }))

    expect(
      await within(panel).findAllByText('Isi gaji pokok dalam rupiah penuh, contoh: 12.500.000.'),
    ).not.toHaveLength(0)
    expect(api.calls(`POST ${BASE}/salary`)).toBe(0)
  })
})

describe('K02: tab Dokumen', () => {
  it('unggah lewat tiket presigned: minta tiket, PUT file ke storage, lalu catat object_key', async () => {
    const api = detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/documents`]: [json({ items: [] }), json({ items: [ktp] })],
      [`POST ${BASE}/uploads`]: json(
        {
          object_key: 'tenants/nusantara/employees/b1/ktp.pdf',
          upload_url: UPLOAD_URL,
          method: 'PUT',
          headers: { 'Content-Type': 'application/pdf' },
          expires_at: '2026-12-06T09:15:00+07:00',
        },
        201,
      ),
      [`PUT ${STORAGE_PATH}`]: () => new Response(null, { status: 200 }),
      [`POST ${BASE}/documents`]: json(ktp, 201),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=dokumen`)

    expect(await screen.findByText('Belum ada dokumen')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Unggah dokumen' }))
    const panel = await screen.findByRole('dialog', { name: 'Unggah dokumen' })
    await user.selectOptions(within(panel).getByLabelText(/Jenis dokumen/), 'ktp')
    // Isi file berupa JSON karena API tiruan mencatat setiap body sebagai JSON.
    const file = new File(['"pdf"'], 'ktp.pdf', { type: 'application/pdf' })
    await user.upload(within(panel).getByLabelText(/^File/), file)
    await user.click(within(panel).getByRole('button', { name: 'Unggah dokumen' }))

    expect(await screen.findByText('ktp-rizky.pdf')).toBeInTheDocument()
    expect(api.lastBody(`POST ${BASE}/uploads`)).toEqual({
      purpose: 'document',
      file_name: 'ktp.pdf',
      content_type: 'application/pdf',
      size_bytes: file.size,
    })
    const put = api.requests.find((request) => request.method === 'PUT')
    expect(put?.path).toBe(STORAGE_PATH)
    expect(put?.headers.get('Content-Type')).toBe('application/pdf')
    expect(put?.headers.get('X-CSRF-Token')).toBeNull()
    expect(api.lastBody(`POST ${BASE}/documents`)).toEqual({
      type: 'ktp',
      object_key: 'tenants/nusantara/employees/b1/ktp.pdf',
    })
    expect(screen.getByText('KTP diunggah')).toBeInTheDocument()
  })

  it('PUT ke storage gagal: pesan di field File dan dokumen tidak dicatat', async () => {
    const api = detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/documents`]: json({ items: [] }),
      [`POST ${BASE}/uploads`]: json(
        {
          object_key: 'tenants/nusantara/employees/b1/ktp.pdf',
          upload_url: UPLOAD_URL,
          method: 'PUT',
          headers: { 'Content-Type': 'application/pdf' },
          expires_at: '2026-12-06T09:15:00+07:00',
        },
        201,
      ),
      [`PUT ${STORAGE_PATH}`]: () => new Response('<Error/>', { status: 403 }),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=dokumen`)

    await user.click(await screen.findByRole('button', { name: 'Unggah dokumen' }))
    const panel = await screen.findByRole('dialog', { name: 'Unggah dokumen' })
    await user.selectOptions(within(panel).getByLabelText(/Jenis dokumen/), 'ktp')
    await user.upload(
      within(panel).getByLabelText(/^File/),
      new File(['"pdf"'], 'ktp.pdf', { type: 'application/pdf' }),
    )
    await user.click(within(panel).getByRole('button', { name: 'Unggah dokumen' }))

    expect(
      await within(panel).findAllByText(
        'File belum terkirim ke penyimpanan. Periksa koneksi Anda, lalu unggah lagi.',
      ),
    ).not.toHaveLength(0)
    expect(api.calls(`POST ${BASE}/documents`)).toBe(0)
  })

  it('unduh memakai URL presigned dari API', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const url = 'http://minio.localhost:9000/hris/ktp.pdf?X-Amz-Signature=def'
    const api = detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/documents`]: json({ items: [ktp] }),
      [`POST ${BASE}/documents/${DOCUMENT_ID}/download`]: json({
        url,
        expires_at: '2026-12-06T09:05:00+07:00',
      }),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=dokumen`)

    await user.click(await screen.findByRole('button', { name: 'Unduh KTP ktp-rizky.pdf' }))

    await waitFor(() => {
      expect(click).toHaveBeenCalledTimes(1)
    })
    const link = click.mock.contexts[0] as HTMLAnchorElement
    expect(link.href).toBe(url)
    expect(api.calls(`POST ${BASE}/documents/${DOCUMENT_ID}/download`)).toBe(1)
    click.mockRestore()
  })
})

describe('K02: pekerjaan, kontrak, dan riwayat', () => {
  it('riwayat jabatan effective-dated, terbaru dulu', async () => {
    detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/jobs`]: json({ items: [currentJob, futureJob] }),
    })
    renderApp(`${PAGE}?tab=pekerjaan`)

    const list = await screen.findByRole('list', { name: 'Riwayat jabatan' })
    const items = within(list).getAllByRole('listitem')
    expect(items[0]).toHaveTextContent('Senior Staf Keuangan · berlaku 1 Jan 2099')
    expect(items[0]).toHaveTextContent('Akan berlaku')
    expect(items[0]).toHaveTextContent('Cabang Bandung')
    expect(items[1]).toHaveTextContent('Staf Keuangan · berlaku 1 Mar 2024')
    expect(items[1]).toHaveTextContent('Berlaku')
  })

  it('kontrak dengan dokumen bisa diunduh HR Admin', async () => {
    detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/contracts`]: json({ items: [currentContract], warnings: [] }),
    })
    renderApp(`${PAGE}?tab=kontrak`)

    expect(await screen.findByText('25 hari lagi')).toBeInTheDocument()
    expect(
      await screen.findByRole('button', { name: /Unduh dokumen kontrak PKWT/ }),
    ).toBeInTheDocument()
  })

  it('tab Riwayat perubahan memuat halaman berikutnya lewat cursor', async () => {
    const urls: URL[] = []
    const page = (body: HistoryPage) => (request: Request) => {
      urls.push(new URL(request.url))
      return Response.json(body)
    }
    detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/history`]: [
        page({
          items: [
            {
              id: '0193a5d2-0000-7000-8000-000000009001',
              at: '2026-12-04T09:15:00+07:00',
              actor: { user_id: '0193a5d2-7c1e-7b1a-9a4e-2f1c3d4e5f60', name: 'Siti Nurhaliza' },
              action: 'employee.job.create',
              label: 'Jabatan baru dicatat',
              detail: null,
              changes: [
                {
                  field: 'job.branch',
                  label: 'Cabang',
                  kind: 'text',
                  before: 'Kantor Pusat Jakarta',
                  after: 'Cabang Bandung',
                },
                {
                  field: 'job.effective_from',
                  label: 'Berlaku mulai',
                  kind: 'date',
                  before: null,
                  after: '2027-01-01',
                },
              ],
            },
            {
              id: '0193a5d2-0000-7000-8000-000000009002',
              at: '2026-11-20T14:02:00+07:00',
              actor: { user_id: '0193a5d2-7c1e-7b1a-9a4e-2f1c3d4e5f60', name: 'Siti Nurhaliza' },
              action: 'employee.update',
              label: 'Data karyawan diubah',
              detail: null,
              changes: [
                {
                  field: 'nik',
                  label: 'NIK',
                  kind: 'sensitive',
                  before: '3174********0011',
                  after: '3174********0012',
                },
              ],
            },
          ],
          next_cursor: 'halaman-2',
        }),
        page({
          items: [
            {
              id: '0193a5d2-0000-7000-8000-000000009003',
              at: '2024-02-20T09:00:00+07:00',
              actor: { user_id: null, name: 'Sistem' },
              action: 'employee.document.create',
              label: 'Dokumen diunggah',
              detail: 'KTP',
              changes: [],
            },
          ],
          next_cursor: null,
        }),
      ],
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=riwayat`)

    const list = await screen.findByRole('list', { name: 'Riwayat perubahan' })
    const first = within(list).getAllByRole('listitem')[0]
    expect(first).toHaveTextContent('Jabatan baru dicatat')
    expect(first).toHaveTextContent('oleh Siti Nurhaliza')
    expect(first).toHaveTextContent('Kantor Pusat Jakarta')
    expect(first).toHaveTextContent('Cabang Bandung')
    expect(first).toHaveTextContent('1 Jan 2027')
    expect(within(list).getByText('3174********0012')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Tampilkan NIK/ })).not.toBeInTheDocument()
    expect(urls[0]?.searchParams.get('cursor')).toBeNull()
    expect(urls[0]?.searchParams.get('limit')).toBe('25')

    await user.click(screen.getByRole('button', { name: 'Muat riwayat sebelumnya' }))

    expect(await screen.findByText('Dokumen diunggah')).toBeInTheDocument()
    expect(screen.getByText(/· KTP/)).toBeInTheDocument()
    expect(screen.getByText(/oleh Sistem/)).toBeInTheDocument()
    expect(urls[1]?.searchParams.get('cursor')).toBe('halaman-2')
    expect(
      screen.queryByRole('button', { name: 'Muat riwayat sebelumnya' }),
    ).not.toBeInTheDocument()
  })

  it('tab Riwayat perubahan: kosong dan gagal dimuat', async () => {
    detailApi(hrAdmin, detail(ACCESS.hrAdmin), {
      [`GET ${BASE}/history`]: [
        () => problem(501, 'internal'),
        json({ items: [], next_cursor: null }),
      ],
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=riwayat`)

    await user.click(await screen.findByRole('button', { name: 'Coba lagi' }))

    expect(await screen.findByText('Belum ada perubahan tercatat')).toBeInTheDocument()
  })
})

describe('K02: di luar jangkauan dan tanpa akses', () => {
  it('404 tampil sebagai tidak ditemukan atau di luar jangkauan', async () => {
    detailApi(hrAdmin, detail(ACCESS.hrAdmin), { [DETAIL]: () => problem(404, 'not-found') })
    renderApp(PAGE)

    expect(
      await screen.findByRole('heading', {
        name: 'Karyawan tidak ditemukan atau di luar jangkauan Anda',
      }),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Kembali ke daftar karyawan' })).toHaveAttribute(
      'href',
      '/karyawan',
    )
  })

  it('id bukan UUID tidak memanggil API', async () => {
    const api = detailApi(hrAdmin, detail(ACCESS.hrAdmin))
    renderApp('/karyawan/bukan-id')

    expect(
      await screen.findByRole('heading', {
        name: 'Karyawan tidak ditemukan atau di luar jangkauan Anda',
      }),
    ).toBeInTheDocument()
    expect(api.calls(DETAIL)).toBe(0)
  })

  it('403 dari API tampil sebagai Tidak punya akses', async () => {
    detailApi(hrAdmin, detail(ACCESS.hrAdmin), { [DETAIL]: () => problem(403, 'forbidden') })
    renderApp(PAGE)

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
  })

  it('pengguna tanpa menu Karyawan ditolak sebelum data diminta', async () => {
    const api = detailApi(
      { ...manager, menu: manager.menu.filter((item) => item.code !== 'employees') },
      detail(ACCESS.manager),
    )
    renderApp(PAGE)

    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
    expect(api.calls(DETAIL)).toBe(0)
  })
})

describe('K02: aksesibilitas', () => {
  it('tanpa temuan axe serious/critical (HR Admin, peringatan, tab Data pribadi)', async () => {
    detailApi(
      hrAdmin,
      detail(ACCESS.hrAdmin, {
        missing_fields: ['address'],
        warnings: [
          {
            code: 'contract_ending_soon',
            message: 'Kontrak PKWT berakhir 31 Des 2026 (25 hari lagi).',
            contract_id: CONTRACT_ID,
          },
        ],
      }),
    )
    renderApp(`${PAGE}?tab=pribadi`)

    expect(await screen.findByRole('button', { name: 'Tampilkan NIK' })).toBeInTheDocument()
    expect(await seriousAxeFindings()).toEqual([])
  })

  it('tanpa temuan axe serious/critical di tab Gaji dengan panel tambah gaji terbuka', async () => {
    detailApi(payrollAdmin, detail(ACCESS.payrollAdmin), {
      [`GET ${BASE}/salary`]: json(salary()),
    })
    const user = userEvent.setup()
    renderApp(`${PAGE}?tab=gaji`)

    await user.click(await screen.findByRole('button', { name: 'Tambah gaji' }))
    await user.type(await screen.findByLabelText(/Gaji pokok/), '4000000')
    expect(await seriousAxeFindings()).toEqual([])
  })
})
