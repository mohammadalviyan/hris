import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'
import { policies, SCHEDULE_OFFICE, SCHEDULE_SAT, schedules } from '@/test/attendance-fixtures'
import { fakeApi, json, problem, renderApp } from '@/test/fake-api'
import { branches } from '@/test/org-fixtures'
import { hrAdmin, hrAdminWithoutScope } from '@/test/roles'

import type { GeofenceMapCanvasProps } from './geofence-map-canvas'

// Leaflet butuh layout dan kanvas yang tidak ada di jsdom. Peta tiruan menampilkan titik dan
// radius yang diterimanya, dan tombol untuk meniru klik peta serta ubin yang gagal dimuat.
const fakeMap = vi.hoisted(() => ({ broken: false }))
vi.mock('./geofence-map-canvas', () => ({
  default: function FakeMap({ point, radius, onPointChange, onTileError }: GeofenceMapCanvasProps) {
    if (fakeMap.broken) throw new Error('Leaflet gagal dimuat')
    return (
      <div data-testid="geofence-map">
        <p>{point ? `Penanda di ${point.lat}, ${point.lng}` : 'Tanpa penanda'}</p>
        <p>{radius === null ? 'Tanpa lingkaran' : `Lingkaran ${radius} m`}</p>
        <button
          type="button"
          onClick={() => {
            onPointChange({ lat: -7.2575, lng: 112.7521 })
          }}
        >
          Klik peta di Surabaya
        </button>
        <button type="button" onClick={onTileError}>
          Ubin gagal
        </button>
      </div>
    )
  },
}))

beforeEach(() => {
  fakeMap.broken = false
})

function attendanceApi(extra: Parameters<typeof fakeApi>[0] = {}) {
  return fakeApi({
    'GET /api/v1/auth/me': json(hrAdmin),
    'GET /api/v1/work-schedules': json({ items: schedules }),
    'GET /api/v1/attendance-policies': json({ items: policies }),
    ...extra,
  })
}

const open = () => renderApp('/pengaturan?tab=kehadiran-cabang')

async function openPanel(user: ReturnType<typeof userEvent.setup>, branch: string) {
  await user.click(await screen.findByRole('button', { name: `Atur kehadiran ${branch}` }))
  return screen.findByRole('dialog', { name: `Atur kehadiran ${branch}` })
}

describe('S02 Kehadiran cabang: daftar', () => {
  it('menampilkan jadwal, aturan clock-in, dan titik per cabang', async () => {
    attendanceApi()
    open()

    const table = await screen.findByRole('table', { name: 'Kehadiran per cabang' })
    const jakarta = within(
      (await within(table).findByText('Jakarta (Kantor Pusat)')).closest('tr') as HTMLElement,
    )
    expect(jakarta.getByText('Kantor pusat')).toBeInTheDocument()
    expect(await jakarta.findByText('Sen–Jum, 08:00–17:00, istirahat 60 menit')).toBeInTheDocument()
    expect(jakarta.getByText('Wajib wajah')).toBeInTheDocument()
    expect(jakarta.getByText('Wajib di lokasi')).toBeInTheDocument()
    expect(jakarta.getByText('Di luar lokasi dengan alasan')).toBeInTheDocument()
    expect(jakarta.getByText('-6,2088; 106,8456')).toBeInTheDocument()
    expect(jakarta.getByText('Radius 100 m')).toBeInTheDocument()

    const surabaya = within(within(table).getByText('Surabaya').closest('tr') as HTMLElement)
    expect(surabaya.getAllByText('Belum diatur')).toHaveLength(2)
    expect(
      screen.getByText(/1 cabang belum diatur: karyawannya belum bisa clock-in/),
    ).toBeInTheDocument()
  })

  it('HR Admin tanpa lingkup melihat pesan lingkup, tanpa memanggil API', async () => {
    const api = fakeApi({
      'GET /api/v1/auth/me': json(hrAdminWithoutScope),
      'GET /api/v1/work-schedules': json({ items: schedules }),
    })
    open()
    expect(
      await screen.findByRole('heading', { name: 'Lingkup data belum diatur' }),
    ).toBeInTheDocument()
    expect(api.calls('GET /api/v1/attendance-policies')).toBe(0)
  })

  it('error memuat daftar: pesan dan Coba lagi', async () => {
    attendanceApi({
      'GET /api/v1/attendance-policies': [
        () => problem(500, 'internal'),
        json({ items: policies }),
      ],
    })
    const user = userEvent.setup()
    open()
    await user.click(await screen.findByRole('button', { name: 'Coba lagi' }))
    expect(await screen.findByText('Surabaya')).toBeInTheDocument()
  })
})

describe('S02 Kehadiran cabang: panel', () => {
  it('wajib geofence tanpa titik: dijelaskan, ditolak saat simpan, tautan ke field titik', async () => {
    const api = attendanceApi()
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Surabaya')

    // Cabang tanpa titik: wajib lokasi tidak dicentang otomatis.
    const geofence = within(panel).getByRole('checkbox', {
      name: 'Wajib clock-in di lokasi cabang',
    })
    expect(geofence).not.toBeChecked()
    expect(
      within(panel).queryByRole('checkbox', { name: /di luar lokasi dengan alasan/ }),
    ).not.toBeInTheDocument()

    await user.click(geofence)
    expect(within(panel).getByText(/Cabang ini belum punya titik lokasi/)).toBeInTheDocument()
    await user.click(within(panel).getByRole('button', { name: 'Tentukan titik lokasi' }))
    expect(within(panel).getByLabelText(/^Latitude/)).toHaveFocus()

    await user.selectOptions(within(panel).getByLabelText(/^Jadwal kerja/), SCHEDULE_SAT)
    await user.click(within(panel).getByRole('button', { name: 'Simpan pengaturan' }))
    expect(await within(panel).findByRole('alert')).toHaveTextContent(
      'Wajib geofence butuh titik lokasi cabang.',
    )
    expect(api.calls('PUT /api/v1/branches/b-sby/attendance-policy')).toBe(0)
    expect(api.calls('PATCH /api/v1/branches/b-sby')).toBe(0)
  })

  it('titik dari klik peta mengisi field; simpan mengirim titik dulu, lalu kebijakan', async () => {
    const api = attendanceApi({
      'PATCH /api/v1/branches/b-sby': json({ ...branches[1], latitude: -7.2575 }),
      'PUT /api/v1/branches/b-sby/attendance-policy': json(policies[1]),
    })
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Surabaya')

    expect(await within(panel).findByText('Tanpa penanda')).toBeInTheDocument()
    await user.click(within(panel).getByRole('button', { name: 'Klik peta di Surabaya' }))
    expect(within(panel).getByLabelText(/^Latitude/)).toHaveValue('-7,2575')
    expect(within(panel).getByLabelText(/^Longitude/)).toHaveValue('112,7521')
    expect(within(panel).getByText('Penanda di -7.2575, 112.7521')).toBeInTheDocument()
    expect(within(panel).getByText('Lingkaran 150 m')).toBeInTheDocument()

    await user.selectOptions(within(panel).getByLabelText(/^Jadwal kerja/), SCHEDULE_OFFICE)
    await user.click(
      within(panel).getByRole('checkbox', { name: 'Wajib clock-in di lokasi cabang' }),
    )
    await user.click(
      within(panel).getByRole('checkbox', {
        name: 'Izinkan clock-in di luar lokasi dengan alasan',
      }),
    )
    await user.click(within(panel).getByRole('button', { name: 'Simpan pengaturan' }))

    await waitFor(() => {
      expect(api.calls('PUT /api/v1/branches/b-sby/attendance-policy')).toBe(1)
    })
    const order = api.requests
      .filter((request) => request.method !== 'GET')
      .map((request) => `${request.method} ${request.path}`)
    expect(order).toEqual([
      'PATCH /api/v1/branches/b-sby',
      'PUT /api/v1/branches/b-sby/attendance-policy',
    ])
    expect(api.lastBody('PATCH /api/v1/branches/b-sby')).toEqual({
      latitude: -7.2575,
      longitude: 112.7521,
      geofence_radius_m: 150,
    })
    expect(api.lastBody('PUT /api/v1/branches/b-sby/attendance-policy')).toEqual({
      schedule_id: SCHEDULE_OFFICE,
      require_face: true,
      require_geofence: true,
      allow_outside_with_reason: true,
    })
    expect(await screen.findByText('Kehadiran Surabaya disimpan')).toBeInTheDocument()
  })

  it('field angka menggeser peta dan radius; keyboard saja cukup tanpa peta', async () => {
    const api = attendanceApi({
      'PATCH /api/v1/branches/b-jkt': json(branches[0]),
    })
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Jakarta (Kantor Pusat)')

    expect(await within(panel).findByText('Penanda di -6.2088, 106.8456')).toBeInTheDocument()
    const radius = within(panel).getByLabelText(/^Radius geofence/)
    await user.clear(radius)
    await user.type(radius, '250')
    expect(within(panel).getByText('Lingkaran 250 m')).toBeInTheDocument()
    await user.clear(within(panel).getByLabelText(/^Latitude/))
    await user.type(within(panel).getByLabelText(/^Latitude/), '-6.1754')
    expect(within(panel).getByText('Penanda di -6.1754, 106.8456')).toBeInTheDocument()

    await user.click(within(panel).getByRole('button', { name: 'Simpan pengaturan' }))
    await waitFor(() => {
      expect(api.lastBody('PATCH /api/v1/branches/b-jkt')).toEqual({
        latitude: -6.1754,
        longitude: 106.8456,
        geofence_radius_m: 250,
      })
    })
    // Kebijakan tidak berubah: tidak dikirim ulang.
    expect(api.calls('PUT /api/v1/branches/b-jkt/attendance-policy')).toBe(0)
  })

  it('radius di luar 10–5.000 m ditolak di field', async () => {
    attendanceApi()
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Jakarta (Kantor Pusat)')
    const radius = within(panel).getByLabelText(/^Radius geofence/)
    await user.clear(radius)
    await user.type(radius, '6000')
    await user.tab()
    expect(
      within(panel).getByText('Radius geofence harus 10 sampai 5.000 meter.', {
        selector: '[data-slot="form-field"] p',
      }),
    ).toBeInTheDocument()
    expect(within(panel).getByText('Tanpa lingkaran')).toBeInTheDocument()
  })

  it('mematikan wajib lokasi lalu menghapus titik: kebijakan dikirim dulu', async () => {
    const api = attendanceApi({
      'PATCH /api/v1/branches/b-jkt': json({ ...branches[0], latitude: null, longitude: null }),
      'PUT /api/v1/branches/b-jkt/attendance-policy': json(policies[0]),
    })
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Jakarta (Kantor Pusat)')

    await user.click(
      within(panel).getByRole('checkbox', { name: 'Wajib clock-in di lokasi cabang' }),
    )
    await user.click(within(panel).getByRole('button', { name: 'Hapus titik' }))
    await user.click(within(panel).getByRole('button', { name: 'Simpan pengaturan' }))

    await waitFor(() => {
      expect(api.calls('PATCH /api/v1/branches/b-jkt')).toBe(1)
    })
    const order = api.requests
      .filter((request) => request.method !== 'GET')
      .map((request) => `${request.method} ${request.path}`)
    expect(order).toEqual([
      'PUT /api/v1/branches/b-jkt/attendance-policy',
      'PATCH /api/v1/branches/b-jkt',
    ])
    // Di luar lokasi tidak bermakna tanpa wajib lokasi: dikirim false.
    expect(api.lastBody('PUT /api/v1/branches/b-jkt/attendance-policy')).toMatchObject({
      require_geofence: false,
      allow_outside_with_reason: false,
    })
  })

  it('422 dari server di field kebijakan tampil di field, panel tetap terbuka', async () => {
    attendanceApi({
      'PUT /api/v1/branches/b-sby/attendance-policy': () =>
        problem(422, 'validation', {
          errors: [{ field: 'schedule_id', code: 'invalid', message: 'Jadwal tidak ditemukan.' }],
        }),
    })
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Surabaya')
    await user.selectOptions(within(panel).getByLabelText(/^Jadwal kerja/), SCHEDULE_OFFICE)
    await user.click(within(panel).getByRole('button', { name: 'Simpan pengaturan' }))
    expect(
      await within(panel).findByText('Jadwal tidak ditemukan.', {
        selector: '[data-slot="form-field"] p',
      }),
    ).toBeInTheDocument()
  })

  it('422 dari PATCH cabang di latitude tampil di field titik', async () => {
    const message = 'Titik tidak bisa dihapus selama kebijakan cabang mewajibkan geofence.'
    attendanceApi({
      'PATCH /api/v1/branches/b-jkt': () =>
        problem(422, 'validation', {
          errors: [{ field: 'latitude', code: 'invalid', message }],
        }),
    })
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Jakarta (Kantor Pusat)')
    const radius = within(panel).getByLabelText(/^Radius geofence/)
    await user.clear(radius)
    await user.type(radius, '120')
    await user.click(within(panel).getByRole('button', { name: 'Simpan pengaturan' }))
    expect(
      await within(panel).findByText(message, { selector: '[data-slot="form-field"] p' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('dialog', { name: 'Atur kehadiran Jakarta (Kantor Pusat)' }),
    ).toBeInTheDocument()
  })

  it('ubin peta gagal: pesan, field tetap bisa dipakai', async () => {
    attendanceApi()
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Surabaya')
    await user.click(await within(panel).findByRole('button', { name: 'Ubin gagal' }))
    expect(within(panel).getByText(/Gambar peta tidak dapat dimuat/)).toBeInTheDocument()
    await user.type(within(panel).getByLabelText(/^Latitude/), '-7,25')
    expect(within(panel).getByLabelText(/^Latitude/)).toHaveValue('-7,25')
  })

  it('peta gagal dimuat sama sekali: form tetap tampil dengan field angka', async () => {
    fakeMap.broken = true
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    attendanceApi()
    const user = userEvent.setup()
    open()
    const panel = await openPanel(user, 'Surabaya')
    expect(await within(panel).findByText(/Peta tidak dapat dimuat/)).toBeInTheDocument()
    expect(within(panel).getByLabelText(/^Latitude/)).toBeInTheDocument()
    expect(within(panel).getByLabelText(/^Radius geofence/)).toHaveValue('150')
  })

  it('tanpa pelanggaran axe serius di daftar dan panel', async () => {
    attendanceApi()
    const user = userEvent.setup()
    open()
    await screen.findByText('Surabaya')
    expect(await seriousAxeFindings()).toEqual([])
    const panel = await openPanel(user, 'Jakarta (Kantor Pusat)')
    await within(panel).findByTestId('geofence-map')
    expect(await seriousAxeFindings()).toEqual([])
  })
})
