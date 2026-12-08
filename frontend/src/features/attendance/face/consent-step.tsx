import { CircleAlert, LoaderCircle } from 'lucide-react'
import { type ReactNode, useId, useRef, useState } from 'react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { formatLongDate } from '@/lib/format'

import type { ConsentText } from './face-api'

/**
 * Langkah 1 T04: teks persetujuan biometrik dari API (judul, bagian, kalimat persetujuan; tidak
 * pernah ditulis di kode) dan kotak centang wajib. Tombol kirim tetap aktif; tanpa centang, form
 * menampilkan error di kotak centang dan memindahkan fokus ke sana. Beri `key` = versi teks agar
 * centang hilang saat teks berganti versi.
 */
export function ConsentStep({
  consent,
  onAgree,
  submitting,
  submitError,
  notice,
}: {
  readonly consent: ConsentText
  readonly onAgree: () => void
  readonly submitting: boolean
  /** Pesan bila persetujuan gagal disimpan. */
  readonly submitError?: string | null
  /** Info di atas teks, mis. teks sudah diperbarui sejak persetujuan terakhir. */
  readonly notice?: ReactNode
}) {
  const [checked, setChecked] = useState(false)
  const [showRequired, setShowRequired] = useState(false)
  const checkboxRef = useRef<HTMLButtonElement>(null)
  const checkboxId = useId()
  const errorId = useId()
  const textId = useId()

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
      {notice ? <Banner tone="info">{notice}</Banner> : null}
      <article
        aria-labelledby={textId}
        className="flex flex-col gap-4 rounded-lg border border-line bg-surface p-4"
      >
        <div className="flex flex-col gap-0.5">
          <h2 id={textId} className="text-title-2 text-ink">
            {consent.title}
          </h2>
          <p className="text-caption text-ink-muted">
            Versi {consent.version} · berlaku sejak {formatLongDate(consent.effective_from)}
          </p>
        </div>
        {consent.sections.map((section) => (
          <section key={section.heading} className="flex flex-col gap-1.5">
            <h3 className="text-label text-ink">{section.heading}</h3>
            {section.paragraphs.map((paragraph, index) => (
              // Paragraf statis satu versi teks; urutannya tidak pernah berubah.
              <p key={index} className="text-body text-ink">
                {paragraph}
              </p>
            ))}
          </section>
        ))}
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
            {consent.agreement}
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
          {submitError}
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
