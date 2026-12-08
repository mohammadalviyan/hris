/** Search param K04 (`/karyawan/impor?impor=<id>`): impor yang sedang dibuka, untuk dimuat ulang. */
export interface EmployeeImportSearch {
  readonly impor?: string | undefined
}

const IMPORT_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export function validateEmployeeImportSearch(
  search: Record<string, unknown>,
): EmployeeImportSearch {
  const value = search.impor
  return { impor: typeof value === 'string' && IMPORT_ID.test(value) ? value : undefined }
}
