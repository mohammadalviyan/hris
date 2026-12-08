/**
 * Adapter API pengaturan kehadiran (HRIS-014, S02 dan S03 sebagian): jadwal kerja, kebijakan
 * kehadiran cabang, titik geofence cabang, dan kalender libur. Halaman memakai fungsi dan query
 * dari modul ini, bukan `api` langsung.
 */
import { type QueryClient, queryOptions } from '@tanstack/react-query'

import { api, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'
import { orgKeys } from '@/features/org/org-queries'
import { workContextOptionsQuery } from '@/features/work-context/work-context-source'

type Schemas = components['schemas']

export type WorkSchedule = Schemas['WorkSchedule']
export type WorkScheduleInput = Schemas['WorkScheduleInput']
export type AttendancePolicy = Schemas['AttendancePolicy']
export type AttendancePolicyInput = Schemas['AttendancePolicyInput']
export type BranchAttendancePolicy = Schemas['BranchAttendancePolicy']
export type Holiday = Schemas['Holiday']
export type HolidayKind = Schemas['HolidayKind']
export type CompanyHolidayCreate = Schemas['CompanyHolidayCreate']

/** Titik dan radius geofence; dikirim lewat `PATCH /branches/{id}` (hanya tiga field ini). */
export interface BranchLocation {
  readonly latitude: number | null
  readonly longitude: number | null
  readonly geofence_radius_m: number
}

const byId = (id: string) => ({ params: { path: { id } } })

export const attendanceClient = {
  schedules: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/work-schedules', { signal }))).items,
    create: (body: WorkScheduleInput) => unwrap(api.POST('/api/v1/work-schedules', { body })),
    update: (id: string, body: WorkScheduleInput) =>
      unwrap(api.PUT('/api/v1/work-schedules/{id}', { ...byId(id), body })),
    remove: async (id: string) => {
      await unwrap(api.DELETE('/api/v1/work-schedules/{id}', byId(id)))
    },
  },
  policies: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/attendance-policies', { signal }))).items,
    set: (branchId: string, body: AttendancePolicyInput) =>
      unwrap(api.PUT('/api/v1/branches/{id}/attendance-policy', { ...byId(branchId), body })),
  },
  branchLocation: {
    update: (branchId: string, body: BranchLocation) =>
      unwrap(api.PATCH('/api/v1/branches/{id}', { ...byId(branchId), body })),
  },
  holidays: {
    list: async (year: number, signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/holidays', { params: { query: { year } }, signal }))).items,
  },
  companyHolidays: {
    create: (body: CompanyHolidayCreate) => unwrap(api.POST('/api/v1/company-holidays', { body })),
    remove: async (id: string) => {
      await unwrap(api.DELETE('/api/v1/company-holidays/{id}', byId(id)))
    },
  },
}

export const attendanceKeys = {
  all: ['attendance-settings'] as const,
  schedules: ['attendance-settings', 'schedules'] as const,
  policies: ['attendance-settings', 'policies'] as const,
  holidays: ['attendance-settings', 'holidays'] as const,
}

export const schedulesQuery = queryOptions({
  queryKey: attendanceKeys.schedules,
  queryFn: ({ signal }) => attendanceClient.schedules.list(signal),
})

export const policiesQuery = queryOptions({
  queryKey: attendanceKeys.policies,
  queryFn: ({ signal }) => attendanceClient.policies.list(signal),
})

export const holidaysQuery = (year: number) =>
  queryOptions({
    queryKey: [...attendanceKeys.holidays, year] as const,
    queryFn: ({ signal }) => attendanceClient.holidays.list(year, signal),
  })

/** Setelah jadwal atau kebijakan berubah: jumlah cabang per jadwal dan daftar cabang ikut berubah. */
export async function invalidateAttendance(queryClient: QueryClient): Promise<void> {
  await queryClient.invalidateQueries({ queryKey: attendanceKeys.all })
}

/** Titik cabang juga tampil di Organisasi › Cabang dan pemilih cabang di header. */
export async function invalidateBranches(queryClient: QueryClient): Promise<void> {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: attendanceKeys.policies }),
    queryClient.invalidateQueries({ queryKey: orgKeys.branches }),
    queryClient.invalidateQueries({ queryKey: workContextOptionsQuery.queryKey }),
  ])
}
