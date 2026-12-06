/**
 * Adapter API Organisasi (HRIS-007, O01 dan S01 sebagian): entitas, cabang, departemen, jabatan,
 * grade, wilayah upah minimum, bagan, dan profil tenant. Halaman memakai fungsi dan tipe dari
 * modul ini, bukan `api` langsung, agar aturan body (POST tanpa `null`, PATCH `null` =
 * mengosongkan) ada di satu tempat.
 */
import { api, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

type Schemas = components['schemas']

export type TimeZone = Schemas['TimeZone']
export type Tenant = Schemas['Tenant']
export type TenantUpdate = Schemas['TenantUpdate']
export type Entity = Schemas['Entity']
export type Branch = Schemas['Branch']
export type Department = Schemas['Department']
export type Position = Schemas['Position']
export type Grade = Schemas['Grade']
export type MinWageRegion = Schemas['MinWageRegion']
export type OrgChartPerson = Schemas['OrgChartNode']

/**
 * Nilai form: field opsional bernilai `null` bila kosong. Saat menambah, `null` tidak dikirim;
 * saat mengubah, `null` mengosongkan field itu di server.
 */
export interface EntityValues {
  readonly legal_name: string
  /** `undefined` = NPWP tidak diubah. */
  readonly npwp?: string | undefined
  readonly bpjs_tk_number: string | null
  readonly bpjs_kes_number: string | null
  readonly address: string | null
  readonly jkk_risk_rate: string
}

export interface BranchValues {
  readonly entity_id: string
  readonly name: string
  readonly address: string | null
  readonly time_zone: TimeZone
  readonly latitude: number | null
  readonly longitude: number | null
  readonly geofence_radius_m: number
  readonly min_wage_region_code: string | null
}

export interface DepartmentValues {
  readonly name: string
  readonly parent_id: string | null
  readonly cost_center: string | null
}

export interface PositionValues {
  readonly name: string
  readonly department_id: string | null
}

export interface GradeValues {
  readonly name: string
  /** `undefined` = tidak dikirim (pengguna tanpa `employees.salary.manage`). */
  readonly salary_min?: number | null | undefined
  readonly salary_max?: number | null | undefined
}

/** Ubah grade: field yang tidak dikirim tetap (HR Admin tanpa rentang, Payroll Admin tanpa nama). */
export type GradeUpdateValues = Partial<GradeValues>

export interface OrgChartFilter {
  readonly entity_id?: string
  readonly branch_id?: string
}

type Defined<T> = Exclude<T, null | undefined>
type Empty<T> = null extends T ? true : undefined extends T ? true : false
type OmitEmpty<T> = { [K in keyof T as Empty<T[K]> extends true ? never : K]: T[K] } & {
  [K in keyof T as Empty<T[K]> extends true ? K : never]?: Defined<T[K]>
}
type OmitUndefined<T> = { [K in keyof T]?: Exclude<T[K], undefined> }

/** Body POST: field `null`/`undefined` dibuang (kontrak menolak `null` di create). */
function omitEmpty<T extends object>(values: T): OmitEmpty<T> {
  return Object.fromEntries(
    Object.entries(values).filter(([, value]) => value !== null && value !== undefined),
  ) as OmitEmpty<T>
}

/** Body PATCH: `null` tetap dikirim (mengosongkan), `undefined` dibuang (tetap). */
function omitUndefined<T extends object>(values: T): OmitUndefined<T> {
  return Object.fromEntries(
    Object.entries(values).filter(([, value]) => value !== undefined),
  ) as OmitUndefined<T>
}

const byId = (value: string) => ({ params: { path: { id: value } } })
const done = async (result: Promise<unknown>): Promise<void> => {
  await result
}

export const orgClient = {
  tenant: {
    get: (signal: AbortSignal) => unwrap(api.GET('/api/v1/tenant', { signal })),
    update: (body: TenantUpdate) => unwrap(api.PATCH('/api/v1/tenant', { body })),
  },
  entities: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/entities', { signal }))).items,
    create: (values: EntityValues) =>
      unwrap(api.POST('/api/v1/entities', { body: omitEmpty(values) })),
    update: (id: string, values: EntityValues) =>
      unwrap(api.PATCH('/api/v1/entities/{id}', { ...byId(id), body: omitUndefined(values) })),
    /** NPWP asli; tercatat di log audit. */
    reveal: async (id: string) =>
      (await unwrap(api.POST('/api/v1/entities/{id}/reveal', byId(id)))).npwp,
  },
  branches: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/branches', { signal }))).items,
    create: (values: BranchValues) =>
      unwrap(api.POST('/api/v1/branches', { body: omitEmpty(values) })),
    /** Entitas cabang tidak bisa dipindah, jadi `entity_id` tidak dikirim. */
    update: (id: string, values: BranchValues) =>
      unwrap(
        api.PATCH('/api/v1/branches/{id}', {
          ...byId(id),
          body: {
            name: values.name,
            address: values.address,
            time_zone: values.time_zone,
            latitude: values.latitude,
            longitude: values.longitude,
            geofence_radius_m: values.geofence_radius_m,
            min_wage_region_code: values.min_wage_region_code,
          },
        }),
      ),
    remove: (id: string) => done(unwrap(api.DELETE('/api/v1/branches/{id}', byId(id)))),
  },
  departments: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/departments', { signal }))).items,
    create: (values: DepartmentValues) =>
      unwrap(api.POST('/api/v1/departments', { body: omitEmpty(values) })),
    update: (id: string, values: DepartmentValues) =>
      unwrap(api.PATCH('/api/v1/departments/{id}', { ...byId(id), body: values })),
    remove: (id: string) => done(unwrap(api.DELETE('/api/v1/departments/{id}', byId(id)))),
  },
  positions: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/positions', { signal }))).items,
    create: (values: PositionValues) =>
      unwrap(api.POST('/api/v1/positions', { body: omitEmpty(values) })),
    update: (id: string, values: PositionValues) =>
      unwrap(api.PATCH('/api/v1/positions/{id}', { ...byId(id), body: values })),
    remove: (id: string) => done(unwrap(api.DELETE('/api/v1/positions/{id}', byId(id)))),
  },
  grades: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/grades', { signal }))).items,
    create: (values: GradeValues) =>
      unwrap(api.POST('/api/v1/grades', { body: omitEmpty(values) })),
    update: (id: string, values: GradeUpdateValues) =>
      unwrap(api.PATCH('/api/v1/grades/{id}', { ...byId(id), body: omitUndefined(values) })),
    remove: (id: string) => done(unwrap(api.DELETE('/api/v1/grades/{id}', byId(id)))),
  },
  minWageRegions: {
    list: async (signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/min-wage-regions', { signal }))).items,
  },
  orgChart: {
    list: async (filter: OrgChartFilter, signal: AbortSignal) =>
      (await unwrap(api.GET('/api/v1/org-chart', { params: { query: filter }, signal }))).items,
  },
}
