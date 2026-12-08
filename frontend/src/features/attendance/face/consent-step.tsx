import { CircleAlert, LoaderCircle } from 'lucide-react'
import { useId, useRef, useState } from 'react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { describeError } from '@/lib/errors'

export interface ConsentText {
  readonly version: string
  readonly title: string
  /** Teks persetujuan dari API, apa adanya; paragraf dipisah baris kosong. */
  readonly body: string
}

/**
 * Langkah 1 T04: teks persetujuan biometrik dari API (tidak pernah ditulis di kode) dan kotak
 * centang wajib. Tombol kirim tetap aktif; tanpa centang, form menampilkan error di kotak centang
 * dan memindahkan fokus ke sana.
 */
export function ConsentStep({
  consent,
  onAgree,
  submitting,
  submitError,
}: {
  readonly consent: ConsentText
  readonly onAgree: () => void
  readonly submitting: boolean
  readonly submitError?: unknown
}) {
  const [checked, setChecked] = useState(false)
  const [showRequired, setShowRequired] = useState(false)
  const checkboxRef = useRef<HTMLButtonElement>(null)
  const checkboxId = useId()
  const errorId = useId()
  const textId = useId()
  const paragraphs = consent.body
    .split(/\n\s*\n/)
    .map((paragraph) => paragraph.trim())
    .filter(Boolean)

  return (
    <form
      noValidate
      aria-labelledby={textId}
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (submitting) return
        if (!checked) {
          setShowRequired(true)
          checkboxRef.current?.focus()
          return
        }
        onAgree()
      }}
    >
      <article
        aria-labelledby={textId}
        className="flex flex-col gap-3 rounded-lg border border-line bg-surface p-4"
      >
        <div className="flex flex-col gap-0.5">
          <h2 id={textId} className="text-title-2 text-ink">
            {consent.title}
          </h2>
          <p className="text-caption text-ink-muted">Versi {consent.version}</p>
        </div>
        <div className="flex flex-col gap-2 text-body whitespace-pre-line text-ink">
          {paragraphs.map((paragraph, index) => (
            // Paragraf teks statis dari API; urutannya tidak berubah selama halaman terbuka.
            <p key={index}>{paragraph}</p>
          ))}
        </div>
      </article>

      <div className="flex flex-col gap-1.5">
        <div className="flex items-start gap-3">
          <Checkbox
            ref={checkboxRef}
            id={checkboxId}
            checked={checked}
            aria-invalid={showRequired && !checked ? true : undefined}
            aria-describedby={showRequired && !checked ? errorId : undefined}
            // Area sentuh 44 px di ponsel; kotak tetap 20 px.
            className="relative mt-0.5 size-5 after:absolute after:-inset-3"
            onCheckedChange={(value) => {
              setChecked(value === true)
              if (value === true) setShowRequired(false)
            }}
          />
          <label htmlFor={checkboxId} className="text-body text-ink">
            Saya sudah membaca dan menyetujui pemakaian data wajah saya untuk clock-in sesuai teks
            di atas.
          </label>
        </div>
        {showRequired && !checked ? (
          <p
            id={errorId}
            className="flex items-center gap-1 pl-8 text-caption font-medium text-status-merah-fg"
          >
            <CircleAlert aria-hidden="true" className="size-3.5 shrink-0" />
            Centang persetujuan untuk melanjutkan.
          </p>
        ) : null}
      </div>

      {submitError ? (
        <Banner tone="error" title="Persetujuan belum tersimpan">
          {describeError(submitError).message}
        </Banner>
      ) : null}

      <Button
        type="submit"
        size="lg"
        className="w-full sm:w-auto sm:self-end"
        aria-busy={submitting || undefined}
      >
        {submitting ? (
          <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
        ) : null}
        Setuju dan lanjutkan
      </Button>
    </form>
  )
}
