/**
 * Tab Riwayat perubahan: `GET /employees/{id}/history` (dari log audit, terbaru dulu, paginasi
 * cursor). Server sudah menyaring entri gaji dan dokumen menurut hak pemanggil dan hanya
 * mengirim nilai sensitif dalam bentuk ter-mask.
 */
import { api, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

export type HistoryPage = components['schemas']['EmployeeHistoryPage']
export type HistoryEntry = components['schemas']['EmployeeHistoryEntry']
export type HistoryChange = components['schemas']['EmployeeHistoryChange']

export const HISTORY_PAGE_SIZE = 25

export const historyClient = {
  list: (employeeId: string, cursor: string | null, signal: AbortSignal): Promise<HistoryPage> =>
    unwrap(
      api.GET('/api/v1/employees/{id}/history', {
        params: {
          path: { id: employeeId },
          query: { limit: HISTORY_PAGE_SIZE, ...(cursor ? { cursor } : {}) },
        },
        signal,
      }),
    ),
}
