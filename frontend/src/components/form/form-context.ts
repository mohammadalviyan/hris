import { createContext, useContext } from 'react'
import {
  type FieldPath,
  type FieldValues,
  get,
  useFormContext,
  useFormState,
} from 'react-hook-form'

export interface FormMeta {
  /** Awalan id unik per form agar id field tidak bentrok di satu halaman. */
  readonly idPrefix: string
  /** Label tiap field, dipakai ringkasan error. Diisi `FormField` saat dirender. */
  readonly labels: Map<string, string>
}

export const FormMetaContext = createContext<FormMeta | null>(null)

export function fieldDomId(prefix: string, name: string): string {
  return `${prefix}-${name.replaceAll('.', '-')}`
}

export interface FormFieldIds {
  readonly id: string
  readonly hintId: string
  readonly errorId: string
  readonly warningId: string
  readonly error: string | undefined
}

/**
 * Id dan error satu field untuk kontrol buatan sendiri (mis. select Radix lewat `useController`),
 * agar label, keterangan, dan error tersambung sama seperti di `FormField`.
 */
export function useFormFieldIds<T extends FieldValues>(name: FieldPath<T>): FormFieldIds {
  const meta = useContext(FormMetaContext)
  if (!meta) throw new Error('Field form harus berada di dalam <Form>')
  const { control } = useFormContext<T>()
  const { errors } = useFormState({ control, name })
  const fieldError: unknown = get(errors, name)
  const id = fieldDomId(meta.idPrefix, name)
  return {
    id,
    hintId: `${id}-hint`,
    errorId: `${id}-error`,
    warningId: `${id}-warning`,
    error: errorMessage(fieldError),
  }
}

function errorMessage(value: unknown): string | undefined {
  if (typeof value !== 'object' || value === null || !('message' in value)) return undefined
  return typeof value.message === 'string' ? value.message : undefined
}
