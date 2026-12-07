import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { renderApp } from '@/test/fake-api'
import { hrAdmin, hrAdminWithoutScope, payrollAdmin, superAdmin } from '@/test/roles'

import { formApi } from '../form/form-fixtures'

const IMPORT = '/karyawan/impor'

const HEADER =
  'Nama lengkap *,NIK *,Email kerja *,Tanggal masuk *,Entitas *,Cabang *,Status kerja *,Gaji pokok,Hobi'
const ROW =
  'Rina Kartika,3174000000000012,rina@contoh.co.id,2027-01-04,PT Nusantara,Jakarta,PKWTT,8500000,catur'

const csvFile = (content: string, name = 'karyawan.csv') =>
  new File([content], name, { type: 'text/csv' })

const stepHeading = () =>
  screen.findByRole('heading', { level: 2, name: /Unggah file|Petakan kolom|Periksa data|Selesai/ })

async function upload(user: ReturnType<typeof userEvent.setup>, file: File) {
  await user.upload(await screen.findByLabelText('File CSV karyawan'), file)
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
    formApi(payrollAdmin)
    renderApp(IMPORT)
    expect(await screen.findByRole('heading', { name: 'Tidak punya akses' })).toBeInTheDocument()
  })

  it('HR Admin tanpa lingkup melihat pesan lingkup, bukan unggahan', async () => {
    formApi(hrAdminWithoutScope)
    renderApp(IMPORT)
    expect(await screen.findByText('Lingkup data belum diatur')).toBeInTheDocument()
    expect(screen.queryByLabelText('File CSV karyawan')).not.toBeInTheDocument()
  })
})

describe('K04 unggah', () => {
  it('batas file dan template tampil sebelum memilih file; tanpa temuan axe serius', async () => {
    formApi(hrAdmin)
    renderApp(IMPORT)
    expect(await stepHeading()).toHaveTextContent('Unggah file')
    const choose = screen.getByRole('button', { name: 'Pilih file CSV' })
    expect(choose).toHaveAccessibleDescription(/Paling besar 1 MB dan 1\.000 baris data/)
    expect(choose).toHaveAccessibleDescription(/Kolom gaji tidak diimpor/)
    expect(screen.getByRole('button', { name: 'Unduh template CSV' })).toBeInTheDocument()
    // Panduan kolom HR Admin tanpa gaji.
    const guide = screen.getByRole('region', { name: 'Panduan kolom' })
    expect(within(guide).getByRole('rowheader', { name: 'NIK' })).toBeInTheDocument()
    expect(within(guide).queryByRole('rowheader', { name: 'Gaji pokok' })).not.toBeInTheDocument()
    expect(await seriousAxeFindings()).toEqual([])
  })

  it('template diunduh sebagai CSV ber-BOM dengan nama kolom', async () => {
    formApi(superAdmin)
    const user = userEvent.setup()
    const created: Blob[] = []
    const createObjectURL = vi.fn((blob: Blob) => {
      created.push(blob)
      return 'blob:template'
    })
    // jsdom tidak punya createObjectURL; dipasang untuk test ini saja.
    Object.assign(URL, { createObjectURL, revokeObjectURL: vi.fn() })
    onTestFinished(() => {
      Reflect.deleteProperty(URL, 'createObjectURL')
      Reflect.deleteProperty(URL, 'revokeObjectURL')
    })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    renderApp(IMPORT)
    await user.click(await screen.findByRole('button', { name: 'Unduh template CSV' }))
    expect(click).toHaveBeenCalled()
    const [blob] = created
    if (!blob) throw new Error('template tidak dibuat')
    const bytes = new Uint8Array(await blob.arrayBuffer())
    expect([...bytes.slice(0, 3)]).toEqual([0xef, 0xbb, 0xbf])
    const text = new TextDecoder().decode(bytes.slice(3))
    expect(text).toMatch(/^Nama lengkap \*,NIK \*,Email kerja \*/)
    expect(text).toContain('Gaji pokok')
    click.mockRestore()
  })

  it.each([
    ['data.xlsx', 'a', /bukan file CSV/],
    ['kosong.csv', HEADER, /hanya berisi nama kolom/],
    ['rusak.csv', `${HEADER}\n"Rina,1`, /tanda kutip tidak ditutup/],
    ['ganda.csv', 'Nama,nama\nA,B', /muncul dua kali/],
  ])('%s ditolak dengan pesan yang menjelaskan perbaikannya', async (name, content, message) => {
    formApi(hrAdmin)
    const user = userEvent.setup({ applyAccept: false })
    renderApp(IMPORT)
    await upload(user, csvFile(content, name))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('File belum bisa dipakai')
    expect(alert).toHaveTextContent(message)
    expect(screen.getByRole('button', { name: 'Pilih file CSV' })).toBeEnabled()
  })
})

describe('K04 petakan kolom', () => {
  it('kolom dicocokkan otomatis; HR Admin tidak mendapat kolom gaji dan gaji tidak diimpor', async () => {
    formApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user, csvFile(`${HEADER}\n${ROW}\n\n`))

    expect(await stepHeading()).toHaveTextContent('Petakan kolom')
    expect(await stepHeading()).toHaveFocus()
    expect(screen.getByText(/1 baris data · 9 kolom/)).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: /^Nama lengkap/ })).toHaveValue('Nama lengkap *')
    expect(screen.getByRole('combobox', { name: /^Cabang/ })).toHaveValue('Cabang *')
    expect(screen.getByRole('combobox', { name: /^No\. HP/ })).toHaveValue('')
    expect(screen.queryByRole('combobox', { name: /^Gaji pokok/ })).not.toBeInTheDocument()

    // Contoh NIK ter-mask.
    expect(screen.getByRole('combobox', { name: /^NIK/ })).toHaveAccessibleDescription(
      'Contoh: ••••••••0012',
    )
    expect(screen.queryByText(/3174000000000012/)).not.toBeInTheDocument()

    const ignored = screen.getByText('2 kolom file tidak diimpor').closest('[role="status"]')
    expect(ignored).toHaveTextContent('Gaji pokok, Hobi.')
    expect(ignored).toHaveTextContent(/Gaji tidak ikut diimpor dan tidak dikirim ke server/)
    expect(await seriousAxeFindings()).toEqual([])
  })

  it('Super Admin mendapat kolom gaji yang dicocokkan otomatis', async () => {
    formApi(superAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user, csvFile(`${HEADER}\n${ROW}`))
    const salary = await screen.findByRole('combobox', { name: /^Gaji pokok/ })
    expect(salary).toHaveValue('Gaji pokok')
    // Gaji termasuk nilai sensitif: contoh ter-mask.
    expect(salary).toHaveAccessibleDescription('Contoh: •••0000')
    expect(screen.getByText('1 kolom file tidak diimpor')).toBeInTheDocument()
  })

  it('kolom wajib yang belum dipetakan menahan lanjut dengan ringkasan yang menuju pilihannya', async () => {
    formApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user, csvFile('Nama,Surel,Lainnya\nRina,rina@contoh.co.id,x'))
    await screen.findByRole('combobox', { name: /^Nama lengkap/ })

    await user.selectOptions(screen.getByRole('combobox', { name: /^NIK/ }), 'Nama')
    const next = screen.getByRole('button', { name: 'Lanjut periksa data' })
    expect(next).toBeEnabled()
    await user.click(next)

    const summary = await screen.findByRole('alert')
    await waitFor(() => {
      expect(summary).toHaveFocus()
    })
    expect(summary).toHaveTextContent('Periksa 5 pemetaan kolom sebelum lanjut')
    expect(summary).toHaveTextContent('Kolom "Nama" sudah dipakai untuk Nama lengkap.')
    const nik = screen.getByRole('combobox', { name: /^NIK/ })
    expect(nik).toHaveAttribute('aria-invalid', 'true')

    await user.click(within(summary).getByRole('link', { name: /Kolom "Nama" sudah dipakai/ }))
    expect(nik).toHaveFocus()

    // Error diperbarui saat pilihan berubah.
    await user.selectOptions(nik, 'Lainnya')
    expect(nik).not.toHaveAttribute('aria-invalid')
    expect(screen.getByRole('alert')).toHaveTextContent('Periksa 4 pemetaan kolom')
    expect(await stepHeading()).toHaveTextContent('Petakan kolom')
  })

  it('Ganti file kembali ke unggah dan pemetaan manual dipakai lagi untuk file berikutnya', async () => {
    formApi(hrAdmin)
    const user = userEvent.setup()
    renderApp(IMPORT)
    await upload(user, csvFile('Nama,Kode KTP\nRina,3174000000000012'))
    await user.selectOptions(await screen.findByRole('combobox', { name: /^NIK/ }), 'Kode KTP')
    await user.click(screen.getByRole('button', { name: 'Ganti file' }))
    expect(await stepHeading()).toHaveTextContent('Unggah file')

    await upload(user, csvFile('Kode KTP,Nama,Email\n3174000000000012,Rina,rina@contoh.co.id'))
    expect(await screen.findByRole('combobox', { name: /^NIK/ })).toHaveValue('Kode KTP')
    expect(screen.getByRole('combobox', { name: /^Email kerja/ })).toHaveValue('Email')
  })
})
