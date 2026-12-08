import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { json, problem, renderApp } from '@/test/fake-api'
import { hrAdmin, hrAdminWithoutScope, payrollAdmin, superAdmin } from '@/test/roles'

import {
  committedImport,
  CSV_HEADER,
  csvFile,
  FILE_COLUMNS,
  IMPORT_ID,
  IMPORT_PATH,
  importApi,
  IMPORTS,
  importWith,
  invalidRow,
  NEXT_IMPORT_ID,
  validRow,
} from './import-fixtures'

const IMPORT = '/karyawan/impor'
const RESUME = `${IMPORT}?impor=${IMPORT_ID}`
const ROW =
  'Rina Kartika,3174000000000012,rina@contoh.co.id,2027-01-04,PT Nusantara,Jakarta,5 hari,PKWTT,8500000'

type User = ReturnType<typeof userEvent.setup>

const stepHeading = () =>
  screen.findByRole('heading', {
    level: 2,
    name: /^(Unggah file|Petakan kolom|Periksa data|Selesai)$/,
  })

async function upload(user: User, content = `${CSV_HEADER}\n${ROW}`, name = 'karyawan.csv') {
  await user.upload(await screen.findByLabelText('File CSV karyawan'), csvFile(content, name))
}

/** Kalimat ringkasan langkah Periksa ("karyawan.csv: 2 baris, ..."). */
const summaryLine = (fileName: string) =>
  screen.getByText(
    (_, element) => element?.tagName === 'P' && element.textContent.startsWith(`${fileName}:`),
  )

/** Tangkap CSV yang diunduh lewat Blob + object URL. */
function captureDownloads() {
  const blobs: Blob[] = []
  const names: string[] = []
  Object.assign(URL, {
    createObjectURL: (blob: Blob) => {
      blobs.push(blob)
      return 'blob:unduhan'
    },
    revokeObjectURL: vi.fn(),
  })
  const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    names.push(this.download)
  })
  onTestFinished(() => {
    click.mockRestore()
    Reflect.deleteProperty(URL, 'createObjectURL')
    Reflect.deleteProperty(URL, 'revokeObjectURL')
  })
  return {
    names,
    async text(index = 0): Promise<{ bom: boolean; text: string }> {
      const blob = blobs[index]
      if (!blob) throw new Error('tidak ada unduhan')
      const bytes = new Uint8Array(await blob.arrayBuffer())
      const bom = bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf
      return { bom, text: new TextDecoder().decode(bom ? bytes.slice(3) : bytes) }
    },
  }
}

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
})

afterEach(() => {
  // Isi file (NIK, gaji) tidak pernah disimpan ke Web Storage.
  expect(sessionStorage.length).toBe(0)
  expect(localStorage.length).toBe(0)
})

describe('K04 akses', () => {
  it('Payroll Admin tidak bisa membuka impor', async () => {
    importApi(payrollAdmin)
    renderApp(IMPORT)
    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
  })

  it('HR Admin tanpa lingkup melihat pesan lingkup, bukan unggahan', async () => {
    const api = importApi(hrAdminWithoutScope)
    renderApp(IMPORT)
    expect(await screen.findByText('Lingkup data belum diatur')).toBeInTheDocument()
    expect(screen.queryByLabelText('File CSV karyawan')).not.toBeInTheDocument()
    expect(api.calls(`GET ${IMPORTS}/template`)).toBe(0)
  })
})

describe('K04 unggah', () => {
  it('batas file dan kolom wajib dari server tampil sebelum memilih file; tanpa temuan axe serius', async () => {
    importApi(hrAdmin)
    renderApp(IMPORT)
    const choose = await screen.findByRole('button', { name: 'Pilih file CSV' })
    expect(await stepHeading()).toHaveTextContent('Unggah file')
    expect(choose).toHaveAccessibleDescription(/Paling besar 2 MB dan 2\.000 baris data/)
    expect(choose).toHaveAccessibleDescription(/Kolom wajib: Nama lengkap, NIK, Email kerja/)
    expect(choose).toHaveAccessibleDescription(/Kolom gaji di file diabaikan/)
    const guide = screen.getByRole('region', { name: 'Panduan kolom' })
    expect(within(guide).getByRole('rowheader', { name: 'NIK' })).toBeInTheDocument()
    expect(within(guide).queryByRole('rowheader', { name: 'Gaji pokok' })).not.toBeInTheDocument()
    expect(await seriousAxeFindings()).toEqual([])
  })

  it('template diunduh sebagai CSV UTF-8 ber-BOM, judul kolom dipisah titik koma', async () => {
    importApi(superAdmin)
    const user = userEvent.setup()
    const downloads = captureDownloads()
    renderApp(IMPORT)
    await user.click(await screen.findByRole('button', { name: 'Unduh template CSV' }))
    const { bom, text } = await downloads.text()
    expect(bom).toBe(true)
    expect(text).toMatch(/^Nama lengkap;NIK;Email kerja;Tanggal masuk;/)
    expect(text).toContain(';Gaji pokok\r\n')
    expect(downloads.names).toEqual(['template-impor-karyawan.csv'])
  })

  it('file bukan CSV atau terlalu besar ditolak sebelum dikirim', async () => {
    const api = importApi(hrAdmin)
    const user = userEvent.setup({ applyAccept: false })
    renderApp(IMPORT)
    await upload(user, 'a', 'data.xlsx')
    expect(await screen.findByRole('alert')).toHaveTextContent('data.xlsx bukan file CSV')

    await upload(user, 'x'.repeat(2 * 1024 * 1024 + 1), 'besar.csv')
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'besar.csv lebih besar dari 2 MB. Bagi data menjadi beberapa file',
    )
    expect(api.calls(`POST ${IMPORTS}`)).toBe(0)
  })

  it.each([
    [
      'invalid_format',
      () =>
        problem(422, 'validation-failed', {
          errors: [
            {
              field: 'file',
              code: 'invalid_format',
              message: 'Tanda kutip tidak tertutup di baris 4.',
            },
          ],
        }),
      /tidak dapat dibaca\. Tanda kutip tidak tertutup di baris 4\. Simpan ulang dari Excel/,
    ],
    [
      'too_large',
      () =>
        problem(422, 'validation-failed', {
          errors: [{ field: 'file', code: 'too_large', message: 'x' }],
        }),
      /melebihi 2 MB atau 2\.000 baris data/,
    ],
    [
      'required',
      () =>
        problem(422, 'validation-failed', {
          errors: [{ field: 'file', code: 'required', message: 'x' }],
        }),
      /kosong atau hanya berisi nama kolom/,
    ],
    ['413', () => problem(413, 'payload-too-large'), /lebih besar dari 2 MB/],
    [
      '409',
      () => problem(409, 'conflict', { detail: 'Batas impor aktif.' }),
      /sudah punya 5 impor yang belum selesai/,
    ],
  ])('penolakan server %s tampil dengan cara memperbaikinya', async (_, response, message) => {
    importApi(hrAdmin, { [`POST ${IMPORTS}`]: response })
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('File belum bisa dipakai')
    expect(alert).toHaveTextContent(message)
    expect(screen.getByRole('button', { name: 'Pilih file CSV' })).toBeEnabled()
  })

  it('file dikirim sebagai multipart dengan part file', async () => {
    const api = importApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user)
    await screen.findByRole('heading', { level: 2, name: 'Petakan kolom' })
    const request = api.requests.find((item) => item.method === 'POST' && item.path === IMPORTS)
    expect(request?.headers.get('Content-Type')).toMatch(/^multipart\/form-data; boundary=/)
    // FormData Node tidak membaca isi File jsdom, jadi hanya nama part yang diperiksa.
    expect(String(request?.body)).toContain('Content-Disposition: form-data; name="file"')
  })
})

describe('K04 petakan kolom', () => {
  it('memakai pemetaan server; HR Admin tanpa kolom gaji dan contoh NIK ter-mask', async () => {
    importApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user)

    const heading = await screen.findByRole('heading', { level: 2, name: 'Petakan kolom' })
    await waitFor(() => {
      expect(heading).toHaveFocus()
    })
    expect(screen.getByText(/2 baris data · 9 kolom/)).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: /^Nama lengkap/ })).toHaveDisplayValue(
      'Nama lengkap',
    )
    expect(screen.getByRole('combobox', { name: /^No\. HP/ })).toHaveDisplayValue('Tidak dipakai')
    expect(screen.queryByRole('combobox', { name: /^Gaji pokok/ })).not.toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: /^NIK/ })).toHaveAccessibleDescription(
      'Contoh: ••••••••0012',
    )
    expect(screen.queryByText(/3174000000000012/)).not.toBeInTheDocument()

    const ignored = screen.getByText('1 kolom file tidak diimpor').closest('[role="status"]')
    expect(ignored).toHaveTextContent('Gaji.')
    expect(ignored).toHaveTextContent(/Gaji tidak ikut diimpor; gaji diisi oleh Payroll Admin/)
    expect(await seriousAxeFindings()).toEqual([])
  })

  it('Super Admin mendapat kolom gaji dari template server', async () => {
    importApi(superAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user)
    const salary = await screen.findByRole('combobox', { name: /^Gaji pokok/ })
    await user.selectOptions(salary, 'Gaji')
    expect(salary).toHaveAccessibleDescription('Contoh: •••0000')
  })

  it('pemetaan tidak berubah dan sudah valid: lanjut tanpa PUT', async () => {
    const api = importApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user)
    await user.click(await screen.findByRole('button', { name: 'Lanjut periksa data' }))
    expect(await screen.findByRole('heading', { level: 2, name: 'Periksa data' })).toBeVisible()
    expect(api.calls(`PUT ${IMPORT_PATH}/mapping`)).toBe(0)
  })

  it('kolom wajib yang belum dipetakan menahan lanjut; pemetaan baru dikirim lalu divalidasi ulang', async () => {
    const unmapped = FILE_COLUMNS.map((item) =>
      item.field === 'contract_type' ? { ...item, field: null } : item,
    )
    const api = importApi(hrAdmin, {
      [`POST ${IMPORTS}`]: json(
        importWith({
          status: 'needs_mapping',
          columns: unmapped,
          missing_fields: ['contract_type'],
          rows: [{ ...validRow(2), status: 'pending' }],
        }),
        201,
      ),
      [`PUT ${IMPORT_PATH}/mapping`]: json(importWith()),
    })
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user)

    const next = await screen.findByRole('button', { name: 'Lanjut periksa data' })
    await user.selectOptions(screen.getByRole('combobox', { name: /^Pola kerja/ }), 'Nama lengkap')
    await user.click(next)

    const summary = await screen.findByRole('alert')
    await waitFor(() => {
      expect(summary).toHaveFocus()
    })
    expect(summary).toHaveTextContent('Periksa 2 pemetaan kolom sebelum lanjut')
    expect(summary).toHaveTextContent('Kolom "Nama lengkap" sudah dipakai untuk Nama lengkap.')
    expect(summary).toHaveTextContent('Pilih kolom untuk Status kerja.')
    const contract = screen.getByRole('combobox', { name: /^Status kerja/ })
    expect(contract).toHaveAttribute('aria-invalid', 'true')
    await user.click(within(summary).getByRole('link', { name: 'Pilih kolom untuk Status kerja.' }))
    expect(contract).toHaveFocus()
    expect(api.calls(`PUT ${IMPORT_PATH}/mapping`)).toBe(0)

    await user.selectOptions(contract, 'Status kerja')
    await user.selectOptions(screen.getByRole('combobox', { name: /^Pola kerja/ }), 'Pola kerja')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    await user.click(next)

    expect(await screen.findByRole('heading', { level: 2, name: 'Periksa data' })).toBeVisible()
    expect(api.lastBody(`PUT ${IMPORT_PATH}/mapping`)).toEqual({
      columns: FILE_COLUMNS.map((item) => ({ index: item.index, field: item.field })),
    })
  })

  it('error 422 pemetaan dari server tampil di field-nya', async () => {
    importApi(hrAdmin, {
      [`PUT ${IMPORT_PATH}/mapping`]: () =>
        problem(422, 'validation-failed', {
          errors: [
            { field: 'columns.1.field', code: 'invalid', message: 'Kolom NIK tidak valid.' },
          ],
        }),
    })
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user)
    await user.selectOptions(await screen.findByRole('combobox', { name: /^No\. HP/ }), 'Gaji')
    await user.click(screen.getByRole('button', { name: 'Lanjut periksa data' }))
    await waitFor(() => {
      expect(screen.getByRole('combobox', { name: /^NIK/ })).toHaveAccessibleDescription(
        /Kolom NIK tidak valid\./,
      )
    })
    expect(screen.getByRole('heading', { level: 2, name: 'Petakan kolom' })).toBeVisible()
  })
})

describe('K04 periksa', () => {
  it('jumlah valid dan bermasalah, filter Bermasalah lebih dulu, error per sel', async () => {
    importApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(RESUME)

    expect(await screen.findByRole('heading', { level: 2, name: 'Periksa data' })).toBeVisible()
    expect(summaryLine('karyawan.csv')).toHaveTextContent(
      'karyawan.csv: 2 baris, 1 valid, 1 bermasalah.',
    )
    expect(screen.getByRole('button', { name: 'Bermasalah (1)' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )

    const table = screen.getByRole('table', { name: /Hasil pemeriksaan baris/ })
    const [, row] = within(table).getAllByRole('row')
    if (!row) throw new Error('baris tidak ada')
    expect(within(row).getByRole('rowheader')).toHaveTextContent('3')
    expect(row).toHaveTextContent('Bermasalah')
    expect(row).toHaveTextContent(
      'Error: NIK rusak oleh Excel (notasi ilmiah atau digit akhir jadi 0).',
    )
    expect(row).toHaveTextContent(
      'Cabang tidak ditemukan. Tulis nama persis seperti di Organisasi.',
    )
    // Error kolom yang tidak tampil ditulis di bawah status, dengan nama kolomnya.
    expect(row).toHaveTextContent(
      'No. karyawan atasan: Baris atasan di file ini bermasalah, jadi atasan belum bisa ditautkan.',
    )
    expect(screen.getByText('Baris 1–1 dari 1')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Valid (1)' }))
    expect(within(screen.getByRole('table')).getByText('Rina Kartika')).toBeInTheDocument()
    expect(within(screen.getByRole('table')).queryByText('Budi Santoso')).not.toBeInTheDocument()
    expect(await seriousAxeFindings()).toEqual([])
  })

  it('tanpa baris valid: tidak ada tombol impor, unggah file perbaikan jadi aksi utama', async () => {
    importApi(hrAdmin, { [`GET ${IMPORT_PATH}`]: json(importWith({ rows: [invalidRow] })) })
    renderApp(RESUME)
    expect(await screen.findByText('Tidak ada baris yang bisa diimpor')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Impor \d/ })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Unggah file perbaikan' })).toHaveAttribute(
      'data-variant',
      'default',
    )
  })

  it('konfirmasi menyebut jumlah yang diimpor dan dilewati; klik ganda hanya satu commit; hasil dipantau sampai selesai', async () => {
    let release: (() => void) | undefined
    const api = importApi(hrAdmin, {
      [`POST ${IMPORT_PATH}/commit`]: () =>
        new Promise<Response>((resolve) => {
          release = () => {
            resolve(Response.json(importWith({ status: 'committing' }), { status: 202 }))
          }
        }),
      [`GET ${IMPORT_PATH}`]: [json(importWith()), json(committedImport())],
    })
    const user = userEvent.setup()
    renderApp(RESUME)
    await user.click(await screen.findByRole('button', { name: 'Impor 1 karyawan' }))

    const dialog = await screen.findByRole('alertdialog', { name: 'Impor 1 karyawan?' })
    expect(dialog).toHaveTextContent(
      'Karyawan baru dibuat dari 1 baris valid. 1 baris bermasalah dilewati dan tidak diimpor.',
    )
    expect(dialog).toHaveTextContent('gaji diisi oleh Payroll Admin')
    const confirm = within(dialog).getByRole('button', { name: 'Impor 1 karyawan' })
    await user.click(confirm)
    await user.click(confirm)
    expect(api.calls(`POST ${IMPORT_PATH}/commit`)).toBe(1)
    release?.()

    expect(await screen.findByText('Menyimpan karyawan…')).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 2, name: 'Selesai' })).toBeVisible()
    expect(
      await screen.findByText('1 karyawan ditambahkan', {}, { timeout: 5000 }),
    ).toBeInTheDocument()
  }, 10_000)

  it('commit ditolak 409: pesan server di dialog, dialog tetap terbuka', async () => {
    importApi(hrAdmin, {
      [`POST ${IMPORT_PATH}/commit`]: () =>
        problem(409, 'conflict', { detail: 'Tidak ada baris valid untuk disimpan.' }),
    })
    const user = userEvent.setup()
    renderApp(RESUME)
    await user.click(await screen.findByRole('button', { name: 'Impor 1 karyawan' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Impor 1 karyawan' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'Tidak ada baris valid untuk disimpan.',
    )
  })

  it('unggah file perbaikan memakai lagi pemetaan manual dan membuang impor lama', async () => {
    const manual = FILE_COLUMNS.map((item) =>
      item.index === 1 ? { ...item, header: 'Kode KTP' } : item,
    )
    const fresh = importWith({
      id: NEXT_IMPORT_ID,
      file_name: 'perbaikan.csv',
      status: 'needs_mapping',
      columns: manual.map((item) => (item.index === 1 ? { ...item, field: null } : item)),
      missing_fields: ['nik'],
      rows: [{ ...validRow(2), status: 'pending' }],
    })
    const fixed = importWith({
      id: NEXT_IMPORT_ID,
      file_name: 'perbaikan.csv',
      columns: manual,
      rows: [validRow(2), validRow(3, 'Budi Santoso')],
    })
    const api = importApi(hrAdmin, {
      [`GET ${IMPORT_PATH}`]: json(importWith({ columns: manual })),
      [`POST ${IMPORTS}`]: json(fresh, 201),
      [`PUT ${IMPORTS}/${NEXT_IMPORT_ID}/mapping`]: json(fixed),
      [`GET ${IMPORTS}/${NEXT_IMPORT_ID}`]: json(fixed),
    })
    const user = userEvent.setup()
    const { router } = renderApp(RESUME)
    await user.click(await screen.findByRole('button', { name: 'Unggah file perbaikan' }))
    expect(await screen.findByText('Mengganti file')).toBeInTheDocument()
    await upload(user, `${CSV_HEADER}\n${ROW}`, 'perbaikan.csv')

    await waitFor(() => {
      expect(summaryLine('perbaikan.csv')).toHaveTextContent(
        'perbaikan.csv: 2 baris, 2 valid, 0 bermasalah.',
      )
    })
    expect(api.lastBody(`PUT ${IMPORTS}/${NEXT_IMPORT_ID}/mapping`)).toMatchObject({
      columns: expect.arrayContaining([{ index: 1, field: 'nik' }]) as unknown,
    })
    await waitFor(() => {
      expect(api.calls(`DELETE ${IMPORT_PATH}`)).toBe(1)
    })
    expect(router.state.location.search).toEqual({ impor: NEXT_IMPORT_ID })
  })

  it('Batalkan impor menghapus impor dan kembali ke unggah', async () => {
    const api = importApi(hrAdmin)
    const user = userEvent.setup()
    const { router } = renderApp(RESUME)
    await user.click(await screen.findByRole('button', { name: 'Batalkan impor' }))
    expect(await screen.findByRole('button', { name: 'Pilih file CSV' })).toBeInTheDocument()
    expect(api.calls(`DELETE ${IMPORT_PATH}`)).toBe(1)
    expect(router.state.location.search).toEqual({})
  })

  it('impor yang kedaluwarsa atau milik orang lain: pesan dan mulai baru', async () => {
    importApi(hrAdmin, { [`GET ${IMPORT_PATH}`]: () => problem(404, 'not-found') })
    const user = userEvent.setup()
    renderApp(RESUME)
    expect(
      await screen.findByRole('heading', { name: 'Impor tidak ditemukan' }),
    ).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Mulai impor baru' }))
    expect(await screen.findByRole('button', { name: 'Pilih file CSV' })).toBeInTheDocument()
  })
})

describe('K04 selesai', () => {
  it('hasil per baris, tautan ke karyawan baru, dan laporan CSV', async () => {
    importApi(hrAdmin, { [`GET ${IMPORT_PATH}`]: json(committedImport()) })
    const user = userEvent.setup()
    const downloads = captureDownloads()
    renderApp(RESUME)

    expect(await screen.findByRole('heading', { level: 2, name: 'Selesai' })).toBeVisible()
    const banner = screen.getByText('1 karyawan ditambahkan').closest('[role="status"]')
    expect(banner).toHaveTextContent('1 baris gagal disimpan. 1 baris bermasalah dilewati.')
    expect(screen.getByRole('button', { name: 'Tidak diimpor (2)' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(screen.getByRole('table')).toHaveTextContent('Gagal disimpan. NIK sudah dipakai.')
    // Regresi 375 px: teks sr-only (absolute) di sel harus terpotong wadah gulir, jadi wadahnya
    // menjadi blok acuan. Tanpa `relative`, halaman melebar ke lebar tabel.
    const scroller = screen.getByRole('region', { name: 'Hasil impor per baris' })
    expect(scroller).toHaveClass('relative', 'overflow-x-auto')
    expect(scroller.querySelector('.sr-only')).not.toBeNull()

    await user.click(screen.getByRole('button', { name: 'Ditambahkan (1)' }))
    expect(screen.getByRole('link', { name: 'Rina Kartika' })).toHaveAttribute(
      'href',
      '/karyawan/0193a5d2-0000-7000-8000-0000000000e9',
    )

    await user.click(screen.getByRole('button', { name: 'Unduh laporan' }))
    expect(downloads.names).toEqual(['laporan-impor-karyawan.csv'])
    const { bom, text } = await downloads.text()
    expect(bom).toBe(true)
    const lines = text.split('\r\n')
    expect(lines[0]).toBe(
      'Baris;Status;Keterangan;Nama lengkap;NIK;Email kerja;Tanggal masuk;Entitas;Cabang;Pola kerja;Status kerja',
    )
    expect(lines[1]).toMatch(/^2;Ditambahkan;;Rina Kartika;3174\*{8}0012;/)
    // Keterangan berisi `;` sehingga dikutip.
    expect(lines[2]).toContain('3;Bermasalah;"NIK: NIK rusak oleh Excel')
    expect(lines[2]).toContain('Bandungg;5 hari;PKWTT')
    expect(lines[3]).toContain('4;Gagal disimpan;Gagal disimpan. NIK sudah dipakai.;Citra Dewi;')
    expect(await seriousAxeFindings()).toEqual([])
  })

  it('laporan menetralkan sel yang dibaca Excel sebagai rumus', async () => {
    const formula = importWith({
      status: 'committed',
      rows: [
        {
          ...validRow(2, '=HYPERLINK("http://x","klik")'),
          status: 'created',
          employee_id: '0193a5d2-0000-7000-8000-0000000000e9',
        },
      ],
    })
    importApi(hrAdmin, { [`GET ${IMPORT_PATH}`]: json(formula) })
    const user = userEvent.setup()
    const downloads = captureDownloads()
    renderApp(RESUME)
    await user.click(await screen.findByRole('button', { name: 'Unduh laporan' }))
    const { text } = await downloads.text()
    expect(text).toContain(`;"'=HYPERLINK(""http://x"",""klik"")";`)
    expect(text).not.toMatch(/;=HYPERLINK/)
  })
})
