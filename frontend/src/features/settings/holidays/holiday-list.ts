/** Pengelompokan kalender libur per bulan dan hitungan per jenis (S03). */
import type { StatusTone } from '@/components/status-badge'
import { formatMonthYear } from '@/lib/format'

import type { Holiday, HolidayKind } from '../attendance/attendance-api'

export interface HolidayMonth {
  /** `2026-12` */
  readonly month: string
  /** `Desember 2026` */
  readonly label: string
  readonly items: readonly Holiday[]
}

const KIND_ORDER: Readonly<Record<HolidayKind, number>> = {
  national: 0,
  collective_leave: 1,
  company: 2,
}

/**
 * Urut tanggal, lalu libur nasional, cuti bersama, libur perusahaan, lalu nama (urutan yang sama
 * dengan server, diulang agar tampilan tidak bergantung padanya), dikelompokkan per bulan.
 */
export function groupByMonth(holidays: readonly Holiday[]): HolidayMonth[] {
  const sorted = [...holidays].sort(
    (a, b) =>
      a.date.localeCompare(b.date) ||
      KIND_ORDER[a.kind] - KIND_ORDER[b.kind] ||
      a.name.localeCompare(b.name, 'id-ID'),
  )
  const groups = new Map<string, Holiday[]>()
  for (const holiday of sorted) {
    const month = holiday.date.slice(0, 7)
    const items = groups.get(month)
    if (items) items.push(holiday)
    else groups.set(month, [holiday])
  }
  return [...groups].map(([month, items]) => ({
    month,
    label: formatMonthYear(`${month}-01`),
    items,
  }))
}

export function holidayCounts(holidays: readonly Holiday[]): Readonly<Record<HolidayKind, number>> {
  const counts = { national: 0, collective_leave: 0, company: 0 }
  for (const holiday of holidays) counts[holiday.kind] += 1
  return counts
}

export const HOLIDAY_KIND: Readonly<Record<HolidayKind, { label: string; tone: StatusTone }>> = {
  national: { label: 'Libur nasional', tone: 'merah' },
  collective_leave: { label: 'Cuti bersama', tone: 'ungu' },
  company: { label: 'Libur perusahaan', tone: 'biru' },
}

/** Tahun berjalan di zona bawaan (WIB). */
export function currentYear(now: Date = new Date()): number {
  return Number(
    new Intl.DateTimeFormat('en-US', { timeZone: 'Asia/Jakarta', year: 'numeric' }).format(now),
  )
}
