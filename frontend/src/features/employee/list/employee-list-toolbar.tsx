import { Search } from 'lucide-react'
import { type ReactNode, useEffect, useId, useState } from 'react'

import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

import { MAX_QUERY_LENGTH } from './employee-list-search'

/** Jeda mengetik sebelum pencarian dikirim. */
export const SEARCH_DEBOUNCE_MS = 300

/**
 * Pencarian nama, nomor karyawan, atau email. Nilai dikirim `SEARCH_DEBOUNCE_MS` setelah berhenti
 * mengetik, atau langsung saat Enter. Bila nilai URL berubah dari luar (Hapus filter, tombol
 * kembali), isian ikut berubah.
 */
export function SearchBox({
  value,
  onCommit,
}: {
  readonly value: string
  readonly onCommit: (value: string) => void
}) {
  const id = useId()
  const [text, setText] = useState(value)
  const [lastValue, setLastValue] = useState(value)
  if (value !== lastValue) {
    setLastValue(value)
    // Spasi di akhir yang sedang diketik tidak dibuang saat URL mengejar isian.
    if (text.trim() !== value) setText(value)
  }

  const pending = text.trim()
  useEffect(() => {
    if (pending === value) return
    const timer = setTimeout(() => {
      onCommit(pending)
    }, SEARCH_DEBOUNCE_MS)
    return () => {
      clearTimeout(timer)
    }
    // onCommit baru setiap render; cukup bereaksi pada isian dan nilai URL.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pending, value])

  return (
    <form
      role="search"
      className="relative w-full sm:w-72"
      onSubmit={(event) => {
        event.preventDefault()
        if (pending !== value) onCommit(pending)
      }}
    >
      <label htmlFor={id} className="sr-only">
        Cari karyawan
      </label>
      <Search
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-muted"
      />
      <Input
        id={id}
        type="search"
        value={text}
        maxLength={MAX_QUERY_LENGTH}
        placeholder="Cari nama, nomor, atau email"
        autoComplete="off"
        className="pl-9"
        onChange={(event) => {
          setText(event.target.value)
        }}
      />
    </form>
  )
}

/** Filter satu nilai dengan pilihan "Semua …" di atas. Label tersembunyi, dibaca pembaca layar. */
export function FilterSelect({
  label,
  value,
  allLabel,
  onChange,
  children,
  className,
}: {
  readonly label: string
  readonly value: string
  readonly allLabel: string
  readonly onChange: (value: string) => void
  readonly children: ReactNode
  readonly className?: string
}) {
  const id = useId()
  return (
    <div className={cn('w-full sm:w-auto', className)}>
      <label htmlFor={id} className="sr-only">
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={(event) => {
          onChange(event.target.value)
        }}
        className={cn(
          'h-10 w-full min-w-0 cursor-pointer rounded-md border border-input bg-surface px-3 text-sm outline-none sm:w-auto sm:max-w-56',
          value === '' ? 'text-ink-muted' : 'font-semibold text-ink',
        )}
      >
        <option value="">{allLabel}</option>
        {children}
      </select>
    </div>
  )
}
