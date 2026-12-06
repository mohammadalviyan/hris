import { zodResolver } from '@hookform/resolvers/zod'
import {
  type DefaultValues,
  type FieldErrors,
  type FieldPath,
  type FieldValues,
  useForm,
  type UseFormReturn,
} from 'react-hook-form'
import type { z } from 'zod'

import { ApiError } from '@/api/client'
import { configureZodIndonesian } from '@/lib/zod-id'

/**
 * `useForm` dengan skema Zod dan perilaku form HRIS: error tampil saat keluar dari field
 * (`onTouched`), lalu diperbarui saat mengetik; submit selalu bisa ditekan. Pesan Zod bawaan
 * memakai Bahasa Indonesia (`lib/zod-id.ts`). Fokus setelah simpan gagal diatur `Form` (ke
 * ringkasan error), jadi fokus otomatis React Hook Form ke field pertama dimatikan: keduanya
 * berebut fokus dan hasilnya bergantung urutan timer.
 */
export function useAppForm<TSchema extends z.ZodType<FieldValues, FieldValues>>(
  schema: TSchema,
  defaultValues: DefaultValues<z.input<TSchema>>,
): UseFormReturn<z.input<TSchema>, unknown, z.output<TSchema>> {
  configureZodIndonesian()
  return useForm<z.input<TSchema>, unknown, z.output<TSchema>>({
    resolver: zodResolver(schema),
    defaultValues,
    mode: 'onTouched',
    shouldFocusError: false,
  })
}

/**
 * Pasang error 422 dari server (`errors[]` problem+json) ke field form. Mengembalikan `true`
 * bila ada field yang cocok. Field yang tidak ada di form diabaikan (ditampilkan lewat root).
 */
export function applyServerErrors<T extends FieldValues>(
  form: Pick<UseFormReturn<T>, 'setError' | 'getValues'>,
  error: unknown,
): boolean {
  if (!(error instanceof ApiError)) return false
  const values: unknown = form.getValues()
  let applied = false
  for (const fieldError of error.fieldErrors) {
    if (!hasPath(values, fieldError.field)) continue
    form.setError(fieldError.field as FieldPath<T>, {
      type: 'server',
      message: fieldError.message,
    })
    applied = true
  }
  return applied
}

function hasPath(values: unknown, path: string): boolean {
  let current: unknown = values
  for (const key of path.split('.')) {
    if (typeof current !== 'object' || current === null || !(key in current)) return false
    current = (current as Record<string, unknown>)[key]
  }
  return true
}

export interface CollectedError {
  readonly name: string
  readonly message: string
}

/** Semua error field (termasuk bersarang) dalam urutan field, tanpa error `root`. */
export function collectErrors(errors: FieldErrors, prefix = ''): CollectedError[] {
  const result: CollectedError[] = []
  for (const [key, value] of Object.entries(errors)) {
    if (key === 'root' && prefix === '') continue
    if (!value || typeof value !== 'object') continue
    const name = prefix ? `${prefix}.${key}` : key
    if ('message' in value && typeof value.message === 'string') {
      result.push({ name, message: value.message })
    } else {
      result.push(...collectErrors(value as FieldErrors, name))
    }
  }
  return result
}
