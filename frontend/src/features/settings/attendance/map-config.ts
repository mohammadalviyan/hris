/**
 * Sumber ubin peta geofence. Hanya permintaan ubin (`{z}/{x}/{y}`) yang pergi ke server ubin;
 * koordinat cabang dan data karyawan tidak pernah dikirim ke sana (CLAUDE.md aturan 6). Bawaan
 * OpenStreetMap untuk pengembangan; produksi mengisi `VITE_MAP_TILE_URL` dan
 * `VITE_MAP_ATTRIBUTION` saat build (penyedia belum diputuskan, lihat docs/07-ui-screens.md).
 */
export const OSM_TILE_URL = 'https://tile.openstreetmap.org/{z}/{x}/{y}.png'
export const OSM_ATTRIBUTION =
  '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'

function configured(value: string | undefined): string | undefined {
  const trimmed = value?.trim()
  return trimmed === '' ? undefined : trimmed
}

export const MAP_TILE_URL = configured(import.meta.env.VITE_MAP_TILE_URL) ?? OSM_TILE_URL
export const MAP_ATTRIBUTION =
  configured(import.meta.env.VITE_MAP_ATTRIBUTION) ??
  (MAP_TILE_URL === OSM_TILE_URL ? OSM_ATTRIBUTION : '')

/** Tengah Indonesia; dipakai selama cabang belum punya titik. */
export const INDONESIA_CENTER = { lat: -2.5, lng: 118 } as const
export const INDONESIA_ZOOM = 5
/** Zoom saat titik cabang sudah ada: radius 100 m masih terlihat jelas. */
export const POINT_ZOOM = 17
