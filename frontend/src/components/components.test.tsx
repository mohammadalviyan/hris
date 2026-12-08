import type { RowSelectionState, SortingState } from '@tanstack/react-table'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { z } from 'zod'

import { ApiError } from '@/api/client'
import { seriousAxeFindings } from '@/test/axe'
import { fakeApi, json, renderApp } from '@/test/fake-api'
import { hrAdmin } from '@/test/roles'
import { fixedDigits } from '@/lib/zod-id'

import { Banner } from './banner'
import { ConfirmDialog } from './confirm-dialog'
import { DataTable } from './data-table/data-table'
import { dataTableColumns } from './data-table/data-table-features'
import { EmptyState } from './empty-state'
import { ErrorState } from './error-state'
import { Form, FormSubmit, TextField } from './form/form'
import { useAppForm } from './form/form-utils'
import { SensitiveValue } from './sensitive-value'
import { SidePanel, SidePanelClose } from './side-panel'
import { StatCard } from './stat-card'
import { StatusBadge } from './status-badge'
import { Stepper } from './stepper'
import { ToastProvider } from './toast'
import { useToast } from './toast-context'
import { Button } from './ui/button'

describe('StatusBadge', () => {
  it.each([
    ['pending', 'Menunggu', 'kuning'],
    ['approved', 'Disetujui', 'hijau'],
    ['rejected', 'Ditolak', 'merah'],
    ['draft', 'Draf', 'abu'],
    ['locked', 'Dikunci', 'biru'],
  ] as const)('%s → teks "%s" dengan warna %s', (status, label, tone) => {
    render(<StatusBadge status={status} />)
    const badge = screen.getByText(label)
    expect(badge).toHaveAttribute('data-tone', tone)
  })
})

describe('StatCard', () => {
  it('siap: label, angka, pembanding', () => {
    render(<StatCard label="Hadir hari ini" value="212/240" comparison="+3 vs kemarin" />)
    expect(screen.getByText('212/240')).toBeInTheDocument()
    expect(screen.getByText('+3 vs kemarin')).toBeInTheDocument()
  })

  it('loading dan error dengan Coba lagi', async () => {
    const onRetry = vi.fn()
    const { rerender } = render(<StatCard label="Terlambat" loading />)
    expect(screen.getByRole('status')).toHaveTextContent('Memuat terlambat')

    rerender(<StatCard label="Terlambat" error={new ApiError(500, undefined)} onRetry={onRetry} />)
    expect(screen.getByRole('alert')).toHaveTextContent('Angka belum dapat dimuat')
    await userEvent.click(screen.getByRole('button', { name: 'Coba lagi' }))
    expect(onRetry).toHaveBeenCalledOnce()
  })
})

describe('Stepper', () => {
  it('menandai tahap selesai, aktif, berikut dengan teks', () => {
    render(
      <Stepper
        label="Status payroll run"
        steps={[
          { id: 'a', label: 'Draf' },
          { id: 'b', label: 'Ditinjau' },
          { id: 'c', label: 'Disetujui' },
        ]}
        current={1}
        description="Menunggu persetujuan Payroll Admin."
      />,
    )
    const list = screen.getByRole('list', { name: 'Status payroll run' })
    const items = within(list).getAllByRole('listitem')
    expect(items.map((item) => item.textContent)).toEqual([
      '1Draf(selesai)'.replace('1', ''),
      '2Ditinjau(tahap saat ini)',
      '3Disetujui(berikutnya)',
    ])
    expect(items[1]).toHaveAttribute('aria-current', 'step')
    expect(screen.getByText('Menunggu persetujuan Payroll Admin.')).toBeInTheDocument()
  })
})

describe('ConfirmDialog', () => {
  function Example({ onConfirm }: { readonly onConfirm: () => Promise<void> }) {
    return (
      <ConfirmDialog
        trigger={<Button>Kunci payroll</Button>}
        title="Kunci payroll Desember 2026?"
        description="240 slip akan final dan tidak bisa diubah."
        confirmLabel="Kunci payroll"
        requireText={{ value: 'Desember 2026', label: 'Ketik Desember 2026' }}
        onConfirm={onConfirm}
      />
    )
  }

  it('meminta teks konfirmasi, menjalankan aksi, lalu menutup dan mengembalikan fokus', async () => {
    const user = userEvent.setup()
    const onConfirm = vi.fn(() => Promise.resolve())
    render(<Example onConfirm={onConfirm} />)

    const trigger = screen.getByRole('button', { name: 'Kunci payroll' })
    await user.click(trigger)
    const dialog = await screen.findByRole('alertdialog', { name: 'Kunci payroll Desember 2026?' })
    expect(dialog).toHaveAccessibleDescription(/240 slip akan final/)

    await user.click(within(dialog).getByRole('button', { name: 'Kunci payroll' }))
    expect(
      within(dialog).getByText('Ketik Desember 2026 persis untuk melanjutkan.'),
    ).toBeInTheDocument()
    expect(onConfirm).not.toHaveBeenCalled()

    await user.type(within(dialog).getByLabelText('Ketik Desember 2026'), 'Desember 2026')
    await user.click(within(dialog).getByRole('button', { name: 'Kunci payroll' }))

    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    })
    expect(onConfirm).toHaveBeenCalledOnce()
    expect(trigger).toHaveFocus()
  })

  it('gagal: pesan error tampil dan dialog tetap terbuka', async () => {
    const user = userEvent.setup()
    render(<Example onConfirm={() => Promise.reject(new TypeError('Failed to fetch'))} />)

    await user.click(screen.getByRole('button', { name: 'Kunci payroll' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.type(within(dialog).getByLabelText('Ketik Desember 2026'), 'Desember 2026')
    await user.click(within(dialog).getByRole('button', { name: 'Kunci payroll' }))

    expect(await within(dialog).findByRole('alert')).toHaveTextContent('Tidak dapat terhubung')
    expect(screen.getByRole('alertdialog')).toBeInTheDocument()
  })
})

describe('SidePanel', () => {
  function Example({
    dirty,
    onSave,
  }: {
    readonly dirty: boolean
    readonly onSave?: () => Promise<void>
  }) {
    const [open, setOpen] = useState(false)
    return (
      <>
        <Button
          onClick={() => {
            setOpen(true)
          }}
        >
          Ajukan cuti
        </Button>
        <SidePanel
          open={open}
          onOpenChange={setOpen}
          title="Ajukan cuti"
          dirty={dirty}
          {...(onSave ? { onSave } : {})}
          footer={
            <SidePanelClose asChild>
              <Button variant="outline">Batal</Button>
            </SidePanelClose>
          }
        >
          <p>Isi panel</p>
        </SidePanel>
      </>
    )
  }

  it('Esc menutup panel dan fokus kembali ke pemicu', async () => {
    const user = userEvent.setup()
    render(<Example dirty={false} />)
    const trigger = screen.getByRole('button', { name: 'Ajukan cuti' })

    await user.click(trigger)
    expect(await screen.findByRole('dialog', { name: 'Ajukan cuti' })).toBeInTheDocument()
    await user.keyboard('{Escape}')

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })
    expect(trigger).toHaveFocus()
  })

  it('ada perubahan: Esc menawarkan buang perubahan', async () => {
    const user = userEvent.setup()
    render(<Example dirty />)

    await user.click(screen.getByRole('button', { name: 'Ajukan cuti' }))
    await screen.findByRole('dialog', { name: 'Ajukan cuti' })
    await user.keyboard('{Escape}')

    const confirm = await screen.findByRole('alertdialog', { name: 'Tutup panel tanpa menyimpan?' })
    await user.click(within(confirm).getByRole('button', { name: 'Lanjut mengisi' }))
    expect(screen.getByRole('dialog', { name: 'Ajukan cuti' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Batal' }))
    const again = await screen.findByRole('alertdialog')
    await user.click(within(again).getByRole('button', { name: 'Buang perubahan' }))
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Ajukan cuti' })).not.toBeInTheDocument()
    })
  })

  it('ada perubahan dan bisa disimpan: Simpan perubahan lalu tutup', async () => {
    const user = userEvent.setup()
    const onSave = vi.fn(() => Promise.resolve())
    render(<Example dirty onSave={onSave} />)

    await user.click(screen.getByRole('button', { name: 'Ajukan cuti' }))
    await screen.findByRole('dialog', { name: 'Ajukan cuti' })
    await user.click(screen.getByRole('button', { name: 'Tutup panel' }))
    const confirm = await screen.findByRole('alertdialog')
    expect(within(confirm).getByRole('button', { name: 'Buang perubahan' })).toBeInTheDocument()
    await user.click(within(confirm).getByRole('button', { name: 'Simpan perubahan' }))

    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Ajukan cuti' })).not.toBeInTheDocument()
    })
    expect(onSave).toHaveBeenCalledOnce()
  })

  it('loading, error, dan kosong menggantikan isi', () => {
    const { rerender } = render(
      <SidePanel open onOpenChange={() => undefined} title="Detail kehadiran" loading />,
    )
    expect(screen.getByRole('status')).toHaveTextContent('Memuat detail kehadiran')
    rerender(
      <SidePanel
        open
        onOpenChange={() => undefined}
        title="Detail kehadiran"
        error={new ApiError(500, undefined)}
      />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Data belum dapat dimuat')
    rerender(
      <SidePanel
        open
        onOpenChange={() => undefined}
        title="Detail kehadiran"
        empty={{ title: 'Tidak ada catatan hari ini' }}
      />,
    )
    expect(screen.getByRole('heading', { name: 'Tidak ada catatan hari ini' })).toBeInTheDocument()
  })
})

describe('Toast', () => {
  function Trigger({ onUndo }: { readonly onUndo: () => void }) {
    const toast = useToast()
    return (
      <Button
        onClick={() => {
          toast.show({ message: 'Cuti diajukan', action: { onAction: onUndo } })
        }}
      >
        Ajukan cuti
      </Button>
    )
  }

  it('Urungkan memanggil aksi lalu toast hilang', async () => {
    const user = userEvent.setup()
    const onUndo = vi.fn()
    render(
      <ToastProvider>
        <Trigger onUndo={onUndo} />
      </ToastProvider>,
    )

    await user.click(screen.getByRole('button', { name: 'Ajukan cuti' }))
    const region = screen.getByRole('region', { name: 'Notifikasi' })
    expect(within(region).getByRole('status')).toHaveTextContent('Cuti diajukan')
    await user.click(within(region).getByRole('button', { name: 'Urungkan' }))

    expect(onUndo).toHaveBeenCalledOnce()
    expect(within(region).queryByText('Cuti diajukan')).not.toBeInTheDocument()
  })

  it('hilang sendiri setelah 10 detik bila ada aksi', () => {
    vi.useFakeTimers()
    try {
      render(
        <ToastProvider>
          <Trigger onUndo={() => undefined} />
        </ToastProvider>,
      )
      act(() => {
        screen.getByRole('button', { name: 'Ajukan cuti' }).click()
      })
      act(() => {
        vi.advanceTimersByTime(9_000)
      })
      expect(screen.getByText('Cuti diajukan')).toBeInTheDocument()
      act(() => {
        vi.advanceTimersByTime(1_000)
      })
      expect(screen.queryByText('Cuti diajukan')).not.toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('Banner', () => {
  it('error diumumkan sebagai alert, peringatan sebagai status', () => {
    render(
      <>
        <Banner tone="error" title="Run lain sudah dikunci" />
        <Banner tone="warning" title="Payroll belum dikunci" />
      </>,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Run lain sudah dikunci')
    expect(screen.getByRole('status')).toHaveTextContent('Payroll belum dikunci')
  })
})

describe('SensitiveValue', () => {
  it('ter-mask; tanpa hak tidak ada tombol', () => {
    render(<SensitiveValue label="NPWP" masked="09••••••••••3000" />)
    expect(screen.getByText('09••••••••••3000')).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('Tampilkan memanggil reveal, Sembunyikan kembali ke mask', async () => {
    const user = userEvent.setup()
    const onReveal = vi.fn(() => Promise.resolve('3174051234560012'))
    render(<SensitiveValue label="NIK" masked="3174••••••••0012" onReveal={onReveal} />)

    await user.click(screen.getByRole('button', { name: 'Tampilkan NIK' }))
    expect(await screen.findByText('3174051234560012')).toBeInTheDocument()
    expect(onReveal).toHaveBeenCalledOnce()

    await user.click(screen.getByRole('button', { name: 'Sembunyikan NIK' }))
    expect(screen.queryByText('3174051234560012')).not.toBeInTheDocument()
  })

  it('reveal gagal menampilkan pesan', async () => {
    const user = userEvent.setup()
    render(
      <SensitiveValue
        label="NIK"
        masked="3174••••••••0012"
        onReveal={() => Promise.reject(new ApiError(500, undefined))}
      />,
    )
    await user.click(screen.getByRole('button', { name: 'Tampilkan NIK' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('NIK belum dapat ditampilkan')
  })
})

describe('EmptyState dan ErrorState', () => {
  it('state kosong dengan aksi berikutnya', () => {
    render(<EmptyState title="Belum ada karyawan" action={<Button>Tambah karyawan</Button>} />)
    expect(screen.getByRole('heading', { name: 'Belum ada karyawan' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Tambah karyawan' })).toBeInTheDocument()
  })

  it('gangguan jaringan menjelaskan cara memperbaiki', () => {
    render(<ErrorState error={new TypeError('Failed to fetch')} />)
    expect(screen.getByRole('alert')).toHaveTextContent('Periksa koneksi internet Anda')
  })
})

interface Person {
  readonly id: string
  readonly name: string
  readonly salary: number
}

const PEOPLE: readonly Person[] = [
  { id: 'a', name: 'Rizky Pratama', salary: 18_000_000 },
  { id: 'b', name: 'Siti Nurhaliza', salary: 12_500_000 },
  { id: 'c', name: 'Andi Saputra', salary: 35_000_000 },
]

const col = dataTableColumns<Person>()
const PEOPLE_COLUMNS = [
  col.accessor('name', { header: 'Nama' }),
  col.accessor('salary', { header: 'Gaji pokok', meta: { align: 'end' } }),
]

describe('DataTable', () => {
  function Table({
    data,
    loading = false,
    error,
    onRetry,
    filtered = false,
    onClearFilters,
    onBulk,
  }: {
    readonly data: readonly Person[] | undefined
    readonly loading?: boolean
    readonly error?: unknown
    readonly onRetry?: () => void
    readonly filtered?: boolean
    readonly onClearFilters?: () => void
    readonly onBulk?: (ids: readonly string[]) => void
  }) {
    const [sorting, setSorting] = useState<SortingState>([])
    const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
    return (
      <DataTable
        label="Daftar karyawan"
        columns={PEOPLE_COLUMNS}
        data={data}
        getRowId={(row) => row.id}
        loading={loading}
        error={error}
        {...(onRetry ? { onRetry } : {})}
        sorting={sorting}
        onSortingChange={setSorting}
        manualSorting={false}
        filters={filtered ? [{ id: 'q', label: 'Cari: zzz', onRemove: () => undefined }] : []}
        {...(onClearFilters ? { onClearFilters } : {})}
        selection={{
          rowSelection,
          onRowSelectionChange: setRowSelection,
          rowLabel: (row) => row.name,
          bulkActions: (ids) => (
            <Button size="sm" onClick={() => onBulk?.(ids)}>
              Setujui sekaligus
            </Button>
          ),
        }}
        emptyState={<EmptyState title="Belum ada karyawan" />}
      />
    )
  }

  const bodyNames = () =>
    within(screen.getByRole('table'))
      .getAllByRole('row')
      .slice(1)
      .map((row) => within(row).getAllByRole('cell')[1]?.textContent)

  it('wadah gulir menjadi blok acuan teks sr-only agar halaman tidak melebar di 375 px', () => {
    render(<Table data={PEOPLE} />)
    expect(screen.getByRole('region', { name: 'Daftar karyawan' })).toHaveClass(
      'relative',
      'overflow-x-auto',
    )
  })

  it('loading menampilkan kerangka dan mengumumkan status', () => {
    render(<Table data={undefined} loading />)
    expect(screen.getByRole('status')).toHaveTextContent('Memuat daftar karyawan')
    expect(screen.getByRole('table')).toHaveAttribute('aria-busy', 'true')
  })

  it('kosong tanpa filter: state kosong; dengan filter: tidak ada hasil + hapus filter', async () => {
    const onClear = vi.fn()
    const { rerender } = render(<Table data={[]} />)
    expect(screen.getByRole('heading', { name: 'Belum ada karyawan' })).toBeInTheDocument()

    rerender(<Table data={[]} filtered onClearFilters={onClear} />)
    expect(screen.getByRole('heading', { name: 'Tidak ada data yang cocok' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Hapus filter Cari: zzz' })).toBeInTheDocument()
    const [clearAll] = screen.getAllByRole('button', { name: 'Hapus semua filter' })
    if (!clearAll) throw new Error('Tombol hapus filter tidak ditemukan')
    await userEvent.click(clearAll)
    expect(onClear).toHaveBeenCalled()
  })

  it('error dengan Coba lagi', async () => {
    const onRetry = vi.fn()
    render(<Table data={undefined} error={new ApiError(500, undefined)} onRetry={onRetry} />)
    expect(screen.getByRole('alert')).toHaveTextContent('Terjadi gangguan di server')
    await userEvent.click(screen.getByRole('button', { name: 'Coba lagi' }))
    expect(onRetry).toHaveBeenCalledOnce()
  })

  it('sort lewat header kolom', async () => {
    const user = userEvent.setup()
    render(<Table data={PEOPLE} />)

    const header = screen.getByRole('columnheader', { name: /Gaji pokok/ })
    expect(header).toHaveAttribute('aria-sort', 'none')
    await user.click(within(header).getByRole('button'))
    expect(header).toHaveAttribute('aria-sort', 'ascending')
    expect(bodyNames()).toEqual(['Siti Nurhaliza', 'Rizky Pratama', 'Andi Saputra'])
  })

  it('pilih banyak lalu aksi massal menerima id terpilih', async () => {
    const user = userEvent.setup()
    const onBulk = vi.fn()
    render(<Table data={PEOPLE} onBulk={onBulk} />)

    await user.click(screen.getByRole('checkbox', { name: 'Pilih Rizky Pratama' }))
    await user.click(screen.getByRole('checkbox', { name: 'Pilih Andi Saputra' }))
    expect(screen.getByText('2 dipilih')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Setujui sekaligus' }))
    expect(onBulk).toHaveBeenCalledWith(['a', 'c'])

    await user.click(screen.getByRole('checkbox', { name: 'Pilih semua baris di halaman ini' }))
    expect(screen.getByText('3 dipilih')).toBeInTheDocument()
  })
})

describe('Form', () => {
  const schema = z.object({
    name: z.string().trim().min(1, 'Isi nama lengkap.'),
    nik: fixedDigits('NIK', 16),
    email: z.email(),
  })

  function EmployeeForm({
    onSubmit,
  }: {
    readonly onSubmit: (values: z.output<typeof schema>) => Promise<void>
  }) {
    const form = useAppForm(schema, { name: '', nik: '', email: '' })
    return (
      <Form form={form} onSubmit={onSubmit} aria-label="Data karyawan">
        <TextField name="name" label="Nama lengkap" required />
        <TextField name="nik" label="NIK" required hint="16 digit sesuai KTP" />
        <TextField name="email" label="Email kerja" required />
        <FormSubmit>Simpan karyawan</FormSubmit>
      </Form>
    )
  }

  it('simpan kosong: error di bawah field + ringkasan berisi label, fokus ke ringkasan', async () => {
    const user = userEvent.setup()
    const onSubmit = vi.fn(() => Promise.resolve())
    render(<EmployeeForm onSubmit={onSubmit} />)

    await user.click(screen.getByRole('button', { name: 'Simpan karyawan' }))

    const summary = await screen.findByRole('alert')
    expect(summary).toHaveTextContent('Periksa 3 isian sebelum menyimpan')
    expect(
      within(summary).getByRole('link', { name: 'Nama lengkap: Isi nama lengkap.' }),
    ).toBeInTheDocument()
    // Fokus pindah di commit yang sama dengan ringkasan, tanpa menunggu frame berikutnya, dan
    // tidak direbut timer lain (dulu fokus otomatis React Hook Form lewat setTimeout).
    expect(summary).toHaveFocus()
    await act(() => new Promise((resolve) => setTimeout(resolve, 20)))
    expect(summary).toHaveFocus()
    expect(screen.getByLabelText(/^NIK/)).toHaveAccessibleDescription(
      '16 digit sesuai KTP Isi NIK.',
    )
    expect(screen.getByLabelText(/^Email kerja/)).toHaveAttribute('aria-invalid', 'true')
    expect(onSubmit).not.toHaveBeenCalled()

    await user.click(within(summary).getByRole('link', { name: /Email kerja/ }))
    expect(screen.getByLabelText(/^Email kerja/)).toHaveFocus()
  })

  it('pesan NIK menyebut jumlah digit sekarang saat keluar dari field', async () => {
    const user = userEvent.setup()
    render(<EmployeeForm onSubmit={() => Promise.resolve()} />)

    await user.type(screen.getByLabelText(/^NIK/), '317405123456001')
    await user.tab()

    expect(await screen.findByText('NIK harus 16 digit (sekarang 15 digit).')).toBeInTheDocument()
  })

  it('email tidak valid memakai pesan Indonesia bawaan', async () => {
    const user = userEvent.setup()
    render(<EmployeeForm onSubmit={() => Promise.resolve()} />)

    await user.type(screen.getByLabelText(/^Email kerja/), 'rizky@')
    await user.tab()

    expect(
      await screen.findByText('Format email belum benar, contoh: nama@perusahaan.co.id.'),
    ).toBeInTheDocument()
  })

  it('422 dari server dipasang ke field; error lain tampil di ringkasan', async () => {
    const user = userEvent.setup()
    const onSubmit = vi
      .fn<(values: z.output<typeof schema>) => Promise<void>>()
      .mockRejectedValueOnce(
        new ApiError(422, {
          type: 'urn:hris:problem:validation',
          title: 'Isian tidak valid',
          status: 422,
          errors: [
            { field: 'email', code: 'taken', message: 'Email sudah dipakai karyawan lain.' },
          ],
        }),
      )
      .mockRejectedValueOnce(new ApiError(500, undefined))
    render(<EmployeeForm onSubmit={onSubmit} />)

    await user.type(screen.getByLabelText(/^Nama lengkap/), 'Rizky Pratama')
    await user.type(screen.getByLabelText(/^NIK/), '3174 0512 3456 0012')
    await user.type(screen.getByLabelText(/^Email kerja/), 'rizky@nusantara.co.id')
    await user.click(screen.getByRole('button', { name: 'Simpan karyawan' }))

    expect(
      await screen.findByText('Email sudah dipakai karyawan lain.', { selector: 'p' }),
    ).toBeInTheDocument()
    expect(onSubmit).toHaveBeenCalledWith({
      name: 'Rizky Pratama',
      nik: '3174051234560012',
      email: 'rizky@nusantara.co.id',
    })

    await user.click(screen.getByRole('button', { name: 'Simpan karyawan' }))
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Terjadi gangguan di server')
    })
    // Isian tidak hilang setelah gagal.
    expect(screen.getByLabelText(/^Nama lengkap/)).toHaveValue('Rizky Pratama')
  })
})

describe('Galeri komponen (/dev/komponen)', () => {
  it('semua komponen tampil di dalam shell tanpa temuan axe serious/critical', async () => {
    fakeApi({ 'GET /api/v1/auth/me': json(hrAdmin) })
    renderApp('/dev/komponen')

    expect(
      await screen.findByRole('heading', { level: 1, name: 'Galeri komponen' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Galeri komponen' })).not.toBeInTheDocument()
    expect(await seriousAxeFindings()).toEqual([])
  })
})
