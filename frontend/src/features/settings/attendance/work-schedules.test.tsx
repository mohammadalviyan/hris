import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { SCHEDULE_OFFICE, schedules } from '@/test/attendance-fixtures'
import { fakeApi, json, problem, renderApp } from '@/test/fake-api'
import { hrAdmin } from '@/test/roles'

function scheduleApi(extra: Parameters<typeof fakeApi>[0] = {}) {
  return fakeApi({
    'GET /api/v1/auth/me': json(hrAdmin),
    'GET /api/v1/work-schedules': json({ items: schedules }),
    ...extra,
  })
}

const open = () => renderApp('/pengaturan?tab=jadwal-kerja')

describe('S02 Jadwal kerja', () => {
  it('menampilkan ringkasan hari, jam, istirahat, toleransi, dan pemakaian', async () => {
    scheduleApi()
    open()

    const table = await screen.findByRole('table', { name: 'Daftar jadwal kerja' })
    const office = (await within(table).findByText('Kantor pusat')).closest('tr')
    expect(office).not.toBeNull()
    const row = within(office as HTMLElement)
    expect(row.getByText('Sen–Jum')).toBeInTheDocument()
    expect(row.getByText('08:00–17:00')).toBeInTheDocument()
    expect(row.getByText('60 menit')).toBeInTheDocument()
    expect(row.getByText('15 menit')).toBeInTheDocument()
    expect(row.getByText('Dipakai 1 cabang')).toBeInTheDocument()
    const shop = within(within(table).getByText('Toko').closest('tr') as HTMLElement)
    expect(shop.getByText('Sen–Sab')).toBeInTheDocument()
    expect(shop.getByText('Tanpa istirahat')).toBeInTheDocument()
    expect(shop.getByText('Tanpa toleransi')).toBeInTheDocument()
  })

  it('kosong: ajakan membuat jadwal pertama', async () => {
    scheduleApi({ 'GET /api/v1/work-schedules': json({ items: [] }) })
    open()
    expect(
      await screen.findByRole('heading', { name: 'Belum ada jadwal kerja' }),
    ).toBeInTheDocument()
  })

  it('menambah jadwal: jam diketik bebas, hari dari checkbox, body sesuai kontrak', async () => {
    const api = scheduleApi({
      'POST /api/v1/work-schedules': json({ ...schedules[0], id: 'new', name: 'Shift pagi' }, 201),
    })
    const user = userEvent.setup()
    open()

    await user.click(await screen.findByRole('button', { name: 'Tambah jadwal' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah jadwal kerja' })
    const field = (label: RegExp) => within(panel).getByLabelText(label)

    // Bawaan Senin–Jumat 08:00–17:00; ringkasan terlihat sebelum simpan.
    expect(within(panel).getByText('Sen–Jum, 08:00–17:00, istirahat 60 menit')).toBeInTheDocument()

    await user.type(field(/^Nama jadwal/), 'Shift pagi')
    await user.click(within(panel).getByRole('checkbox', { name: 'Sabtu' }))
    await user.clear(field(/^Jam masuk/))
    await user.type(field(/^Jam masuk/), '7.30')
    await user.tab()
    expect(field(/^Jam masuk/)).toHaveValue('07:30')
    await user.clear(field(/^Jam pulang/))
    await user.type(field(/^Jam pulang/), '1530')
    await user.clear(field(/^Istirahat/))
    await user.type(field(/^Istirahat/), '30')
    await user.clear(field(/^Toleransi telat/))
    await user.type(field(/^Toleransi telat/), '10')
    expect(within(panel).getByText('Sen–Sab, 07:30–15:30, istirahat 30 menit')).toBeInTheDocument()

    await user.click(within(panel).getByRole('button', { name: 'Tambah jadwal' }))
    await waitFor(() => {
      expect(api.lastBody('POST /api/v1/work-schedules')).toEqual({
        name: 'Shift pagi',
        days_of_week: [1, 2, 3, 4, 5, 6],
        start_time: '07:30',
        end_time: '15:30',
        break_minutes: 30,
        late_tolerance_min: 10,
      })
    })
    expect(await screen.findByText('Jadwal Shift pagi disimpan')).toBeInTheDocument()
  })

  it('menolak tanpa hari kerja, jam pulang sebelum jam masuk, dan istirahat terlalu lama', async () => {
    const api = scheduleApi()
    const user = userEvent.setup()
    open()

    await user.click(await screen.findByRole('button', { name: 'Tambah jadwal' }))
    const panel = await screen.findByRole('dialog', { name: 'Tambah jadwal kerja' })
    await user.type(within(panel).getByLabelText(/^Nama jadwal/), 'Malam')
    for (const day of ['Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat']) {
      await user.click(within(panel).getByRole('checkbox', { name: day }))
    }
    await user.clear(within(panel).getByLabelText(/^Jam pulang/))
    await user.type(within(panel).getByLabelText(/^Jam pulang/), '07:00')
    await user.click(within(panel).getByRole('button', { name: 'Tambah jadwal' }))

    const summary = await within(panel).findByRole('alert')
    expect(summary).toHaveTextContent('Pilih minimal satu hari kerja.')
    expect(summary).toHaveTextContent('Jam pulang harus setelah jam masuk di hari yang sama.')
    expect(api.calls('POST /api/v1/work-schedules')).toBe(0)

    await user.click(within(panel).getByRole('button', { name: 'Senin–Jumat' }))
    await user.clear(within(panel).getByLabelText(/^Jam pulang/))
    await user.type(within(panel).getByLabelText(/^Jam pulang/), '09:00')
    await user.clear(within(panel).getByLabelText(/^Istirahat/))
    await user.type(within(panel).getByLabelText(/^Istirahat/), '120')
    await user.click(within(panel).getByRole('button', { name: 'Tambah jadwal' }))
    expect(
      await within(panel).findByText('Istirahat harus lebih singkat dari jam kerja (60 menit).', {
        selector: '[data-slot="form-field"] p',
      }),
    ).toBeInTheDocument()
    expect(api.calls('POST /api/v1/work-schedules')).toBe(0)
  })

  it('mengubah jadwal dengan PUT dan menyebut cabang yang terdampak', async () => {
    const api = scheduleApi({
      [`PUT /api/v1/work-schedules/${SCHEDULE_OFFICE}`]: json(schedules[0]),
    })
    const user = userEvent.setup()
    open()

    await user.click(await screen.findByRole('button', { name: 'Ubah Kantor pusat' }))
    const panel = await screen.findByRole('dialog', { name: 'Ubah jadwal Kantor pusat' })
    expect(panel).toHaveTextContent('Berlaku untuk 1 cabang mulai perhitungan kehadiran berikutnya')
    await user.clear(within(panel).getByLabelText(/^Toleransi telat/))
    await user.type(within(panel).getByLabelText(/^Toleransi telat/), '5')
    await user.click(within(panel).getByRole('button', { name: 'Simpan jadwal' }))

    await waitFor(() => {
      expect(api.lastBody(`PUT /api/v1/work-schedules/${SCHEDULE_OFFICE}`)).toMatchObject({
        name: 'Kantor pusat',
        late_tolerance_min: 5,
      })
    })
  })

  it('hapus jadwal yang masih dipakai: 409 dari server tampil di dialog', async () => {
    const detail =
      'Jadwal Kantor pusat masih dipakai 3 cabang. Ganti jadwal di kebijakan cabang itu sebelum menghapus.'
    scheduleApi({
      [`DELETE /api/v1/work-schedules/${SCHEDULE_OFFICE}`]: () =>
        problem(409, 'conflict', { detail }),
    })
    const user = userEvent.setup()
    open()

    await user.click(await screen.findByRole('button', { name: 'Hapus Kantor pusat' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Hapus jadwal Kantor pusat?' })
    expect(dialog).toHaveTextContent('masih dipakai 1 cabang')
    await user.click(within(dialog).getByRole('button', { name: 'Hapus jadwal' }))
    expect(await within(dialog).findByText(detail)).toBeInTheDocument()
    expect(dialog).toBeInTheDocument()
  })

  it('tanpa pelanggaran axe serius di daftar dan form', async () => {
    scheduleApi()
    const user = userEvent.setup()
    open()
    await screen.findByRole('table', { name: 'Daftar jadwal kerja' })
    expect(await seriousAxeFindings()).toEqual([])

    await user.click(screen.getByRole('button', { name: 'Tambah jadwal' }))
    await screen.findByRole('dialog', { name: 'Tambah jadwal kerja' })
    expect(await seriousAxeFindings()).toEqual([])
  })
})
