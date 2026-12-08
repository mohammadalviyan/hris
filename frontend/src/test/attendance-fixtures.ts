/** Data contoh pengaturan kehadiran (S02, S03) untuk test. */
import type {
  BranchAttendancePolicy,
  Holiday,
  WorkSchedule,
} from '@/features/settings/attendance/attendance-api'

import { ENTITY_A, ENTITY_B } from './org-fixtures'

export const SCHEDULE_OFFICE = '0193a5d2-0000-7000-8000-0000000005a1'
export const SCHEDULE_SAT = '0193a5d2-0000-7000-8000-0000000005a2'

export const schedules: WorkSchedule[] = [
  {
    id: SCHEDULE_OFFICE,
    name: 'Kantor pusat',
    days_of_week: [1, 2, 3, 4, 5],
    start_time: '08:00',
    end_time: '17:00',
    break_minutes: 60,
    late_tolerance_min: 15,
    branch_count: 1,
  },
  {
    id: SCHEDULE_SAT,
    name: 'Toko',
    days_of_week: [1, 2, 3, 4, 5, 6],
    start_time: '09:00',
    end_time: '15:00',
    break_minutes: 0,
    late_tolerance_min: 0,
    branch_count: 0,
  },
]

export const policies: BranchAttendancePolicy[] = [
  {
    branch_id: 'b-jkt',
    branch_name: 'Jakarta (Kantor Pusat)',
    entity_id: ENTITY_A,
    entity_name: 'PT Nusantara Teknologi',
    time_zone: 'Asia/Jakarta',
    latitude: -6.2088,
    longitude: 106.8456,
    geofence_radius_m: 100,
    policy: {
      schedule_id: SCHEDULE_OFFICE,
      schedule_name: 'Kantor pusat',
      require_face: true,
      require_geofence: true,
      allow_outside_with_reason: true,
      updated_at: '2026-12-01T03:00:00Z',
    },
  },
  {
    branch_id: 'b-sby',
    branch_name: 'Surabaya',
    entity_id: ENTITY_B,
    entity_name: 'PT Nusantara Digital',
    time_zone: 'Asia/Jakarta',
    latitude: null,
    longitude: null,
    geofence_radius_m: 150,
    policy: null,
  },
]

export const HOLIDAY_COMPANY_ALL = '0193a5d2-0000-7000-8000-0000000007c1'
export const HOLIDAY_COMPANY_A = '0193a5d2-0000-7000-8000-0000000007c2'

export const holidays2026: Holiday[] = [
  {
    date: '2026-08-17',
    name: 'Hari Kemerdekaan Republik Indonesia',
    kind: 'national',
    source: 'SKB 3 Menteri No. 1497/2025',
    id: null,
    entity_id: null,
    entity_name: null,
  },
  {
    date: '2026-12-25',
    name: 'Hari Raya Natal',
    kind: 'national',
    source: 'SKB 3 Menteri No. 1497/2025',
    id: null,
    entity_id: null,
    entity_name: null,
  },
  {
    date: '2026-12-24',
    name: 'Cuti bersama Hari Raya Natal',
    kind: 'collective_leave',
    source: 'SKB 3 Menteri No. 1497/2025',
    id: null,
    entity_id: null,
    entity_name: null,
  },
  {
    date: '2026-08-12',
    name: 'Ulang tahun perusahaan',
    kind: 'company',
    source: null,
    id: HOLIDAY_COMPANY_ALL,
    entity_id: null,
    entity_name: null,
  },
  {
    date: '2026-12-28',
    name: 'Libur akhir tahun Teknologi',
    kind: 'company',
    source: null,
    id: HOLIDAY_COMPANY_A,
    entity_id: ENTITY_A,
    entity_name: 'PT Nusantara Teknologi',
  },
]
