import { useState } from 'react'

/** Panel yang terbuka: tambah baru, atau ubah satu baris. */
export type Editing<T> = { readonly mode: 'create' } | { readonly mode: 'edit'; readonly item: T }

/** State panel tambah/ubah satu daftar. */
export function useEditing<T>() {
  const [editing, setEditing] = useState<Editing<T> | null>(null)
  return {
    editing,
    create: () => {
      setEditing({ mode: 'create' })
    },
    edit: (item: T) => {
      setEditing({ mode: 'edit', item })
    },
    close: () => {
      setEditing(null)
    },
  }
}
