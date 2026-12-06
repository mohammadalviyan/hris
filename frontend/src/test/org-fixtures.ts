/** Data contoh Organisasi untuk test (seed dev: PT Nusantara Teknologi dan PT Nusantara Digital). */
import type {
  Branch,
  Department,
  Entity,
  Grade,
  MinWageRegion,
  OrgChartPerson,
  Position,
} from '@/features/org/org-api'

export const ENTITY_A = '0193a5d2-0000-7000-8000-00000000e001'
export const ENTITY_B = '0193a5d2-0000-7000-8000-00000000e002'

export const entities: Entity[] = [
  {
    id: ENTITY_A,
    legal_name: 'PT Nusantara Teknologi',
    npwp_masked: '0012********1000',
    bpjs_tk_number: '12345678',
    bpjs_kes_number: '87654321',
    address: 'Jl. Sudirman No. 1, Jakarta',
    jkk_risk_rate: '0.0024',
  },
]

export const branches: Branch[] = [
  {
    id: 'b-jkt',
    entity_id: ENTITY_A,
    entity_name: 'PT Nusantara Teknologi',
    name: 'Jakarta (Kantor Pusat)',
    address: null,
    time_zone: 'Asia/Jakarta',
    latitude: -6.2088,
    longitude: 106.8456,
    geofence_radius_m: 100,
    min_wage_region_code: 'ID-JK',
  },
  {
    id: 'b-sby',
    entity_id: ENTITY_B,
    entity_name: 'PT Nusantara Digital',
    name: 'Surabaya',
    address: null,
    time_zone: 'Asia/Jakarta',
    latitude: null,
    longitude: null,
    geofence_radius_m: 150,
    min_wage_region_code: null,
  },
]

export const regions: MinWageRegion[] = [
  {
    code: 'ID-JK',
    name: 'DKI Jakarta',
    province: 'DKI Jakarta',
    amount: 5_396_761,
    effective_from: '2026-01-01',
  },
  {
    code: '32.73',
    name: 'Kota Bandung',
    province: 'Jawa Barat',
    amount: 4_482_914,
    effective_from: '2026-01-01',
  },
]

export const departments: Department[] = [
  { id: 'd-ops', name: 'Operasional', parent_id: null, cost_center: 'CC-100' },
  { id: 'd-fin', name: 'Keuangan', parent_id: null, cost_center: 'CC-400' },
  { id: 'd-tax', name: 'Pajak', parent_id: 'd-fin', cost_center: null },
  { id: 'd-pay', name: 'Penggajian', parent_id: 'd-fin', cost_center: null },
  { id: 'd-pph', name: 'PPh 21', parent_id: 'd-tax', cost_center: null },
]

export const positions: Position[] = [
  { id: 'p-1', name: 'Staf Keuangan', department_id: 'd-fin' },
  { id: 'p-2', name: 'Sekretaris', department_id: null },
]

export const grades: Grade[] = [
  {
    id: 'g-3',
    name: 'G3',
    salary_min: 8_000_000,
    salary_max: 12_000_000,
    salary_range_hidden: false,
  },
]

export const hiddenGrades: Grade[] = [
  { id: 'g-3', name: 'G3', salary_min: null, salary_max: null, salary_range_hidden: true },
]

/** Bagan seorang karyawan: atasan, dirinya dan rekan seatasan, bawahan langsungnya. */
export const chartFor = (selfId: string): OrgChartPerson[] => [
  {
    id: 'e-boss',
    full_name: 'Bambang Sutrisno',
    position_name: 'Manajer Keuangan',
    department_name: 'Keuangan',
    branch_name: 'Jakarta (Kantor Pusat)',
    manager_id: 'e-outside',
  },
  {
    id: selfId,
    full_name: 'Rizky Pratama',
    position_name: 'Staf Keuangan',
    department_name: 'Keuangan',
    branch_name: 'Jakarta (Kantor Pusat)',
    manager_id: 'e-boss',
  },
  {
    id: 'e-peer',
    full_name: 'Dewi Lestari',
    position_name: null,
    department_name: null,
    branch_name: null,
    manager_id: 'e-boss',
  },
  {
    id: 'e-report',
    full_name: 'Agus Salim',
    position_name: 'Staf Pajak',
    department_name: 'Pajak',
    branch_name: null,
    manager_id: selfId,
  },
]

export const items = (list: readonly unknown[]) => () => Response.json({ items: list })
