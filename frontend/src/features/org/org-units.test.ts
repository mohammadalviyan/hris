import { buildWorkContextOptions } from '@/features/work-context/work-context-source'
import { branches, ENTITY_A, ENTITY_B } from '@/test/org-fixtures'

import {
  deletedToast,
  deleteTitle,
  editTitle,
  formatCoordinates,
  formatRate,
  formatRegion,
  percentInputToRate,
  rateToPercentInput,
  savedToast,
  withObjectWord,
} from './org-format'
import { buildTree, countTree, flattenTree } from './org-tree'

describe('tarif JKK tanpa float', () => {
  it.each([
    ['0.0024', '0,24'],
    ['0.0054', '0,54'],
    ['0.0174', '1,74'],
    ['0.01', '1'],
    ['0.05', '5'],
  ])('%s ↔ %s%%', (rate, percent) => {
    expect(rateToPercentInput(rate)).toBe(percent)
    expect(percentInputToRate(percent)).toBe(rate)
  })

  it('titik desimal juga diterima', () => {
    expect(percentInputToRate('1.27')).toBe('0.0127')
    expect(formatRate('0.0089')).toBe('0,89%')
  })

  it('koordinat memakai koma desimal Indonesia', () => {
    expect(formatCoordinates(-6.2088, 106.8456)).toBe('-6,2088; 106,8456')
  })
})

describe('label wilayah upah minimum', () => {
  it('provinsi tidak diulang bila sama dengan nama (seed wilayah tingkat provinsi)', () => {
    expect(formatRegion({ name: 'Aceh', province: 'Aceh' })).toBe('Aceh')
    expect(formatRegion({ name: 'Sulawesi Selatan', province: ' sulawesi selatan ' })).toBe(
      'Sulawesi Selatan',
    )
  })

  it('provinsi ditulis bila berbeda dari nama', () => {
    expect(formatRegion({ name: 'Kota Bandung', province: 'Jawa Barat' })).toBe(
      'Kota Bandung, Jawa Barat',
    )
  })
})

describe('toast Organisasi', () => {
  it.each([
    ['Cabang', 'Makassar', 'Cabang Makassar'],
    ['Cabang', 'Cabang Makassar', 'Cabang Makassar'],
    ['Cabang', 'cabang makassar', 'Cabang makassar'],
    ['Cabang', 'Cabang', 'Cabang'],
    ['Cabang', 'Cabangbaru', 'Cabang Cabangbaru'],
    ['Departemen', 'Departemen Keuangan', 'Departemen Keuangan'],
    ['Entitas', 'PT Nusantara Teknologi', 'Entitas PT Nusantara Teknologi'],
    ['Grade', 'G3', 'Grade G3'],
    ['Jabatan', '  Staf Keuangan ', 'Jabatan Staf Keuangan'],
  ])('%s + "%s" → "%s"', (word, name, expected) => {
    expect(withObjectWord(word, name)).toBe(expected)
  })

  it.each([
    ['Cabang', 'Bandung', 'Ubah cabang Bandung', 'Hapus cabang Bandung?'],
    ['Cabang', 'Cabang Makassar', 'Ubah Cabang Makassar', 'Hapus Cabang Makassar?'],
    ['Cabang', 'cabang makassar', 'Ubah cabang makassar', 'Hapus cabang makassar?'],
    ['Cabang', 'Cabangbaru', 'Ubah cabang Cabangbaru', 'Hapus cabang Cabangbaru?'],
    ['Departemen', 'Departemen Keuangan', 'Ubah Departemen Keuangan', 'Hapus Departemen Keuangan?'],
    ['Entitas', 'PT Nusantara', 'Ubah entitas PT Nusantara', 'Hapus entitas PT Nusantara?'],
    ['Jabatan', ' Staf Keuangan ', 'Ubah jabatan Staf Keuangan', 'Hapus jabatan Staf Keuangan?'],
    ['Grade', 'G3', 'Ubah grade G3', 'Hapus grade G3?'],
  ])('judul %s + "%s" → "%s" / "%s"', (word, name, edit, remove) => {
    expect(editTitle(word, name)).toBe(edit)
    expect(deleteTitle(word, name)).toBe(remove)
  })

  it('pola sama untuk simpan dan hapus', () => {
    expect(savedToast('Cabang', 'Cabang Makassar')).toBe('Cabang Makassar disimpan')
    expect(deletedToast('Cabang', 'Surabaya')).toBe('Cabang Surabaya dihapus')
  })
})

describe('buildTree', () => {
  const byId = (x: { id: string }) => x.id
  const parent = (x: { parent: string | null }) => x.parent

  it('induk di luar daftar menjadi akar; urutan per tingkat', () => {
    const tree = buildTree(
      [
        { id: 'b', parent: 'luar' },
        { id: 'a', parent: null },
        { id: 'c', parent: 'a' },
      ],
      byId,
      parent,
      (x, y) => x.id.localeCompare(y.id),
    )
    expect(flattenTree(tree).map(({ item, depth }) => `${item.id}:${depth}`)).toEqual([
      'a:0',
      'c:1',
      'b:0',
    ])
  })

  it('lingkaran data tidak membuat butir hilang atau berulang', () => {
    const tree = buildTree(
      [
        { id: 'x', parent: 'y' },
        { id: 'y', parent: 'x' },
        { id: 'z', parent: 'z' },
      ],
      byId,
      parent,
    )
    expect(countTree(tree)).toBe(3)
  })
})

describe('buildWorkContextOptions', () => {
  it('entitas dari GET /entities bisa dipilih; induk cabang di luar scope entitas tidak', () => {
    const options = buildWorkContextOptions(
      [{ id: ENTITY_A, legal_name: 'PT Nusantara Teknologi' }],
      branches,
    )
    expect(options.entities).toEqual([
      {
        id: ENTITY_A,
        name: 'PT Nusantara Teknologi',
        selectable: true,
        branches: [
          {
            id: 'b-jkt',
            name: 'Jakarta (Kantor Pusat)',
            entityId: ENTITY_A,
            timeZone: 'Asia/Jakarta',
          },
        ],
      },
      {
        id: ENTITY_B,
        name: 'PT Nusantara Digital',
        selectable: false,
        branches: [{ id: 'b-sby', name: 'Surabaya', entityId: ENTITY_B, timeZone: 'Asia/Jakarta' }],
      },
    ])
  })

  it('entitas tanpa cabang tetap bisa dipilih', () => {
    expect(buildWorkContextOptions([{ id: 'e', legal_name: 'PT Baru' }], []).entities).toEqual([
      { id: 'e', name: 'PT Baru', selectable: true, branches: [] },
    ])
  })
})
