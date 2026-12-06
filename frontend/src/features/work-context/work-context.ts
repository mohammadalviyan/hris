/**
 * Pemilih entitas/cabang di header (docs/09-ui-spec.md#arsitektur-informasi): hanya mempersempit
 * tampilan data area kerja, disimpan di `localStorage` per id pengguna (tidak ikut ke perangkat
 * lain, tanpa endpoint baru). Server tetap menegakkan scope; pilihan tersimpan yang sudah di luar
 * scope atau tidak ada lagi di daftar kembali ke "Semua entitas".
 */
import type { Me } from '@/features/access/menu'
import { DEFAULT_TIME_ZONE } from '@/lib/format'

export interface BranchOption {
  readonly id: string
  readonly name: string
  readonly entityId: string
  /** Zona waktu IANA cabang (`Asia/Jakarta`, `Asia/Makassar`, `Asia/Jayapura`). */
  readonly timeZone: string
}

export interface EntityOption {
  readonly id: string
  readonly name: string
  /**
   * `false` bila entitas hanya tampil sebagai induk cabang yang ada di scope pengguna, tetapi
   * entitasnya sendiri tidak (scope cabang saja): hanya cabangnya yang bisa dipilih.
   */
  readonly selectable: boolean
  readonly branches: readonly BranchOption[]
}

export interface WorkContextOptions {
  readonly entities: readonly EntityOption[]
}

/** `entityId` dan `branchId` `null` = "Semua entitas" (tanpa filter tambahan). */
export interface WorkContextSelection {
  readonly entityId: string | null
  readonly branchId: string | null
}

export const ALL_ENTITIES: WorkContextSelection = { entityId: null, branchId: null }
export const ALL_ENTITIES_LABEL = 'Semua entitas'
export const EMPTY_OPTIONS: WorkContextOptions = { entities: [] }

/** Peran yang datanya dibatasi entitas/cabang dan yang melihat pemilih di header. */
const PICKER_ROLES: ReadonlySet<Me['roles'][number]> = new Set([
  'super_admin',
  'hr_admin',
  'payroll_admin',
])

/**
 * Pemilih hanya untuk peran admin. Karyawan dan Atasan melihat data diri dan tim langsung, yang
 * tidak dipersempit entitas/cabang, jadi pemilih tidak ditampilkan bagi mereka.
 */
export function canUseWorkContext(me: Me): boolean {
  return me.roles.some((role) => PICKER_ROLES.has(role))
}

export function storageKey(userId: string): string {
  return `hris.work-context.${userId}`
}

function isSelection(value: unknown): value is WorkContextSelection {
  if (typeof value !== 'object' || value === null) return false
  const { entityId, branchId } = value as Record<string, unknown>
  const idOrNull = (id: unknown) => id === null || (typeof id === 'string' && id !== '')
  return idOrNull(entityId) && idOrNull(branchId)
}

/** Pilihan tersimpan; nilai rusak atau tidak ada = "Semua entitas". */
export function readStoredSelection(storage: Storage, userId: string): WorkContextSelection {
  try {
    const raw = storage.getItem(storageKey(userId))
    if (raw === null) return ALL_ENTITIES
    const parsed: unknown = JSON.parse(raw)
    return isSelection(parsed) ? parsed : ALL_ENTITIES
  } catch {
    return ALL_ENTITIES
  }
}

export function writeStoredSelection(
  storage: Storage,
  userId: string,
  selection: WorkContextSelection,
): void {
  try {
    if (selection.entityId === null && selection.branchId === null) {
      storage.removeItem(storageKey(userId))
    } else {
      storage.setItem(storageKey(userId), JSON.stringify(selection))
    }
  } catch {
    // Penyimpanan penuh atau diblokir (mode privat): pilihan tetap berlaku sampai muat ulang.
  }
}

type Scope = Me['scope']

function entityInScope(scope: Scope, entityId: string): boolean {
  return scope.all || scope.entity_ids.includes(entityId)
}

function branchInScope(scope: Scope, branch: BranchOption): boolean {
  return scope.all || scope.branch_ids.includes(branch.id) || entityInScope(scope, branch.entityId)
}

/**
 * Pilihan yang berlaku: pilihan tersimpan bila masih ada di daftar dari server dan di scope
 * pengguna, selain itu "Semua entitas". Daftar dari server sudah dibatasi scope; pengecekan
 * scope di sini menjaga bila daftar masih dari cache lama.
 */
export function resolveSelection(
  stored: WorkContextSelection,
  options: WorkContextOptions,
  scope: Scope,
): WorkContextSelection {
  if (stored.entityId === null && stored.branchId === null) return ALL_ENTITIES
  if (stored.branchId !== null) {
    for (const entity of options.entities) {
      const branch = entity.branches.find((candidate) => candidate.id === stored.branchId)
      if (branch && branchInScope(scope, branch)) {
        return { entityId: branch.entityId, branchId: branch.id }
      }
    }
    return ALL_ENTITIES
  }
  const entity = options.entities.find((candidate) => candidate.id === stored.entityId)
  if (entity?.selectable && entityInScope(scope, entity.id)) {
    return { entityId: entity.id, branchId: null }
  }
  return ALL_ENTITIES
}

/** Teks tombol pemilih: "Semua entitas", "PT Nusantara Digital", atau "PT ... · Bandung". */
export function selectionLabel(
  selection: WorkContextSelection,
  options: WorkContextOptions,
): string {
  const entity = options.entities.find((candidate) => candidate.id === selection.entityId)
  if (!entity) return ALL_ENTITIES_LABEL
  const branch = entity.branches.find((candidate) => candidate.id === selection.branchId)
  return branch ? `${entity.name} · ${branch.name}` : entity.name
}

/** Zona waktu tampilan jam: cabang terpilih, atau WIB bila belum memilih cabang. */
export function selectionTimeZone(
  selection: WorkContextSelection,
  options: WorkContextOptions,
): string {
  for (const entity of options.entities) {
    const branch = entity.branches.find((candidate) => candidate.id === selection.branchId)
    if (branch) return branch.timeZone
  }
  return DEFAULT_TIME_ZONE
}

/** Nilai radio item: `all`, `entity:<id>`, `branch:<id>`. */
export function encodeSelection(selection: WorkContextSelection): string {
  if (selection.branchId !== null) return `branch:${selection.branchId}`
  if (selection.entityId !== null) return `entity:${selection.entityId}`
  return 'all'
}

export function decodeSelection(value: string, options: WorkContextOptions): WorkContextSelection {
  const [kind, id] = value.split(':', 2)
  if (kind === 'entity' && id) return { entityId: id, branchId: null }
  if (kind === 'branch' && id) {
    const branch = options.entities
      .flatMap((entity) => entity.branches)
      .find((candidate) => candidate.id === id)
    return branch ? { entityId: branch.entityId, branchId: branch.id } : ALL_ENTITIES
  }
  return ALL_ENTITIES
}

/** Parameter query untuk endpoint area kerja (`docs/04-api.md`: `entity_id`, `branch_id`). */
export function selectionQuery(selection: WorkContextSelection): {
  entity_id?: string
  branch_id?: string
} {
  return {
    ...(selection.entityId !== null ? { entity_id: selection.entityId } : {}),
    ...(selection.branchId !== null ? { branch_id: selection.branchId } : {}),
  }
}
