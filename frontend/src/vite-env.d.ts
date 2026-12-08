/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Template URL ubin peta (`{z}/{x}/{y}`), mis. server ubin di Indonesia. Bawaan OpenStreetMap. */
  readonly VITE_MAP_TILE_URL?: string
  /** Atribusi HTML penyedia ubin peta, wajib sesuai lisensi penyedia. */
  readonly VITE_MAP_ATTRIBUTION?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
