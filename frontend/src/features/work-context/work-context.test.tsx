import { QueryClientProvider, queryOptions } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { createQueryClient } from '@/app/query-client'
import type { Me } from '@/features/access/menu'
import { hrAdmin, superAdmin } from '@/test/roles'

import {
  ALL_ENTITIES,
  readStoredSelection,
  resolveSelection,
  selectionQuery,
  selectionTimeZone,
  storageKey,
  type WorkContextOptions,
  writeStoredSelection,
} from './work-context'
import { WorkContextPicker } from './work-context-picker'
import { WorkContextProvider } from './work-context-provider'
import type { WorkContextOptionsQuery } from './work-context-source'
import { useWorkContext } from './work-context-state'

const ENTITY_A = '0193a5d2-0000-7000-8000-00000000e001'
const ENTITY_B = '0193a5d2-0000-7000-8000-00000000e002'

const OPTIONS: WorkContextOptions = {
  entities: [
    {
      id: ENTITY_A,
      name: 'PT Nusantara Teknologi',
      selectable: true,
      branches: [
        { id: 'jkt', name: 'Jakarta (Kantor Pusat)', entityId: ENTITY_A, timeZone: 'Asia/Jakarta' },
        { id: 'mks', name: 'Makassar', entityId: ENTITY_A, timeZone: 'Asia/Makassar' },
      ],
    },
    {
      id: ENTITY_B,
      name: 'PT Nusantara Digital',
      // Scope cabang saja: entitas induk tampil tapi tidak bisa dipilih utuh.
      selectable: false,
      branches: [{ id: 'sby', name: 'Surabaya', entityId: ENTITY_B, timeZone: 'Asia/Jakarta' }],
    },
  ],
}

const ENTITY_SCOPE: Me['scope'] = {
  all: false,
  entity_ids: [ENTITY_A],
  branch_ids: [],
  department_ids: [],
}

describe('resolveSelection', () => {
  it('pilihan yang masih di daftar dan scope dipakai', () => {
    expect(resolveSelection({ entityId: ENTITY_A, branchId: null }, OPTIONS, ENTITY_SCOPE)).toEqual(
      {
        entityId: ENTITY_A,
        branchId: null,
      },
    )
    expect(resolveSelection({ entityId: null, branchId: 'mks' }, OPTIONS, ENTITY_SCOPE)).toEqual({
      entityId: ENTITY_A,
      branchId: 'mks',
    })
  })

  it.each([
    ['entitas tidak ada di daftar', { entityId: 'hilang', branchId: null }],
    ['cabang tidak ada di daftar', { entityId: ENTITY_A, branchId: 'hilang' }],
    ['entitas di luar scope', { entityId: ENTITY_B, branchId: null }],
    ['cabang entitas lain di luar scope', { entityId: ENTITY_B, branchId: 'sby' }],
  ] as const)('%s → Semua entitas', (_, stored) => {
    expect(resolveSelection(stored, OPTIONS, ENTITY_SCOPE)).toEqual(ALL_ENTITIES)
  })

  it('scope cabang: cabangnya bisa dipilih, entitas induknya tidak', () => {
    const branchScope: Me['scope'] = {
      all: false,
      entity_ids: [],
      branch_ids: ['sby'],
      department_ids: [],
    }
    expect(resolveSelection({ entityId: null, branchId: 'sby' }, OPTIONS, branchScope)).toEqual({
      entityId: ENTITY_B,
      branchId: 'sby',
    })
    expect(resolveSelection({ entityId: ENTITY_B, branchId: null }, OPTIONS, branchScope)).toEqual(
      ALL_ENTITIES,
    )
  })

  it('zona waktu dan parameter query mengikuti cabang', () => {
    const makassar = { entityId: ENTITY_A, branchId: 'mks' }
    expect(selectionTimeZone(makassar, OPTIONS)).toBe('Asia/Makassar')
    expect(selectionTimeZone(ALL_ENTITIES, OPTIONS)).toBe('Asia/Jakarta')
    expect(selectionQuery(makassar)).toEqual({ entity_id: ENTITY_A, branch_id: 'mks' })
    expect(selectionQuery(ALL_ENTITIES)).toEqual({})
  })
})

describe('penyimpanan per pengguna', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('disimpan per id pengguna dan dibaca kembali', () => {
    writeStoredSelection(localStorage, 'user-1', { entityId: ENTITY_A, branchId: null })
    expect(readStoredSelection(localStorage, 'user-1')).toEqual({
      entityId: ENTITY_A,
      branchId: null,
    })
    expect(readStoredSelection(localStorage, 'user-2')).toEqual(ALL_ENTITIES)
  })

  it('nilai rusak dianggap Semua entitas', () => {
    localStorage.setItem(storageKey('user-1'), '{rusak')
    expect(readStoredSelection(localStorage, 'user-1')).toEqual(ALL_ENTITIES)
    localStorage.setItem(storageKey('user-1'), JSON.stringify({ entityId: 5 }))
    expect(readStoredSelection(localStorage, 'user-1')).toEqual(ALL_ENTITIES)
  })
})

function Probe() {
  const context = useWorkContext()
  return (
    <output aria-label="Konteks">
      {context.ready
        ? `${context.selection.entityId ?? '-'}/${context.selection.branchId ?? '-'}/${context.timeZone}`
        : 'memuat'}
    </output>
  )
}

function renderPicker(me: Me, options: WorkContextOptions = OPTIONS) {
  const query = queryOptions({
    queryKey: ['work-context', 'options', 'test', options] as const,
    queryFn: () => Promise.resolve(options),
    throwOnError: false,
  }) as unknown as WorkContextOptionsQuery
  const client = createQueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <WorkContextProvider me={me} optionsQuery={query}>
        <WorkContextPicker />
        <Probe />
      </WorkContextProvider>
    </QueryClientProvider>,
  )
}

describe('WorkContextPicker', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('memilih cabang menyimpannya per pengguna dan memakai zona cabang', async () => {
    const user = userEvent.setup()
    renderPicker(hrAdmin)

    await user.click(await screen.findByRole('button', { name: /Tampilkan data untuk/ }))
    const menu = await screen.findByRole('menu')
    await user.click(within(menu).getByRole('menuitemradio', { name: 'Makassar' }))

    expect(screen.getByRole('status', { name: 'Konteks' })).toHaveTextContent(
      `${ENTITY_A}/mks/Asia/Makassar`,
    )
    expect(screen.getByRole('button', { name: /Tampilkan data untuk/ })).toHaveTextContent(
      'PT Nusantara Teknologi · Makassar',
    )
    expect(JSON.parse(localStorage.getItem(storageKey(hrAdmin.user.id)) ?? 'null')).toEqual({
      entityId: ENTITY_A,
      branchId: 'mks',
    })
  })

  it('entitas tanpa hak dipilih utuh tidak punya opsi "Semua cabang"', async () => {
    const user = userEvent.setup()
    renderPicker(hrAdmin)

    await user.click(await screen.findByRole('button', { name: /Tampilkan data untuk/ }))
    const menu = await screen.findByRole('menu')
    expect(within(menu).getAllByRole('menuitemradio', { name: 'Semua cabang' })).toHaveLength(1)
    expect(within(menu).getByRole('menuitemradio', { name: 'Semua entitas' })).toBeChecked()
  })

  it('pilihan tersimpan di luar scope kembali ke Semua entitas dan dihapus', async () => {
    writeStoredSelection(localStorage, hrAdmin.user.id, { entityId: ENTITY_B, branchId: 'sby' })
    renderPicker(hrAdmin)

    await waitFor(() => {
      expect(screen.getByRole('status', { name: 'Konteks' })).toHaveTextContent('-/-/Asia/Jakarta')
    })
    expect(screen.getByRole('button', { name: /Tampilkan data untuk/ })).toHaveTextContent(
      'Semua entitas',
    )
    await waitFor(() => {
      expect(localStorage.getItem(storageKey(hrAdmin.user.id))).toBeNull()
    })
  })

  it('pilihan tersimpan yang masih berlaku dipulihkan setelah muat ulang', async () => {
    writeStoredSelection(localStorage, superAdmin.user.id, { entityId: ENTITY_B, branchId: 'sby' })
    renderPicker(superAdmin)

    await waitFor(() => {
      expect(screen.getByRole('status', { name: 'Konteks' })).toHaveTextContent(
        `${ENTITY_B}/sby/Asia/Jakarta`,
      )
    })
  })

  it('tanpa endpoint (daftar kosong) hanya ada Semua entitas', async () => {
    const user = userEvent.setup()
    writeStoredSelection(localStorage, superAdmin.user.id, { entityId: ENTITY_A, branchId: null })
    renderPicker(superAdmin, { entities: [] })

    await user.click(await screen.findByRole('button', { name: /Tampilkan data untuk/ }))
    const menu = await screen.findByRole('menu')
    expect(
      within(menu)
        .getAllByRole('menuitemradio')
        .map((item) => item.textContent),
    ).toEqual(['Semua entitas'])
  })
})
