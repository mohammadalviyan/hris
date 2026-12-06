import { buildWorkContextOptions } from '@/features/work-context/work-context-source'
import { branches, ENTITY_A, ENTITY_B } from '@/test/org-fixtures'

import { formatCoordinates, formatRate, percentInputToRate, rateToPercentInput } from './org-format'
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
