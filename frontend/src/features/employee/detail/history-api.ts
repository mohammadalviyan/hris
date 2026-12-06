/**
 * Adapter tab Riwayat perubahan (`GET /employees/{id}/history`, dari log audit, paginasi cursor).
 *
 * Endpoint itu sedang dibuat backend. Sampai kontraknya masuk `schema.gen.ts`, adapter ini
 * mengembalikan data contoh dengan bentuk yang sama (`{ items, next_cursor }`) ditambah
 * `sample: true` agar layar memberi tahu pengguna. Saat kontrak masuk, hanya
 * `historyClient.list` dan tipe di file ini yang diganti; komponen tab tidak berubah.
 */

/** Satu field yang berubah; nilai sensitif sudah di-mask oleh server. */
export interface HistoryChange {
  readonly field: string
  /** Nama field siap tampil, mis. "Jabatan". */
  readonly label: string
  readonly before: string | null
  readonly after: string | null
}

export interface HistoryEntry {
  readonly id: string
  /** Waktu RFC 3339. */
  readonly at: string
  /** Nama aksi audit bertitik, mis. `employee.update`. */
  readonly action: string
  /** Kalimat siap tampil, mis. "Data pribadi diubah". */
  readonly summary: string
  /** `null` untuk perubahan oleh sistem (job, `hrisctl`). */
  readonly actor: { readonly name: string } | null
  readonly changes: readonly HistoryChange[]
}

export interface HistoryPage {
  readonly items: readonly HistoryEntry[]
  readonly next_cursor: string | null
  /** Hanya dari adapter contoh: halaman ini bukan data asli. */
  readonly sample?: boolean
}

export const HISTORY_PAGE_SIZE = 25

const SAMPLE_PAGES: readonly HistoryPage[] = [
  {
    items: [
      {
        id: 'contoh-1',
        at: '2026-12-04T09:15:00+07:00',
        action: 'employee.job.create',
        summary: 'Jabatan baru ditambahkan',
        actor: { name: 'Siti Nurhaliza' },
        changes: [
          {
            field: 'position',
            label: 'Jabatan',
            before: 'Staf Keuangan',
            after: 'Senior Staf Keuangan',
          },
          { field: 'effective_from', label: 'Berlaku mulai', before: null, after: '1 Jan 2027' },
        ],
      },
      {
        id: 'contoh-2',
        at: '2026-11-20T14:02:00+07:00',
        action: 'employee.update',
        summary: 'Data pribadi diubah',
        actor: { name: 'Siti Nurhaliza' },
        changes: [
          { field: 'phone', label: 'Telepon', before: '0812••••1234', after: '0813••••5678' },
        ],
      },
    ],
    next_cursor: 'contoh-halaman-2',
    sample: true,
  },
  {
    items: [
      {
        id: 'contoh-3',
        at: '2026-03-02T08:00:00+07:00',
        action: 'employee.create',
        summary: 'Karyawan ditambahkan',
        actor: null,
        changes: [],
      },
    ],
    next_cursor: null,
    sample: true,
  },
]

export const historyClient = {
  list: (_employeeId: string, cursor: string | null, signal: AbortSignal): Promise<HistoryPage> => {
    signal.throwIfAborted()
    const page = cursor === 'contoh-halaman-2' ? SAMPLE_PAGES[1] : SAMPLE_PAGES[0]
    return Promise.resolve(page ?? { items: [], next_cursor: null })
  },
}
