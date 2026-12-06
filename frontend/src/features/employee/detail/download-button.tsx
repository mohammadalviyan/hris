import { useMutation } from '@tanstack/react-query'
import { Download, LoaderCircle } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { describeError } from '@/lib/errors'

import { startDownload } from './employee-labels'

/**
 * Tombol unduh lewat URL presigned: minta URL (tercatat di log audit), lalu buka unduhannya.
 * Gagal → pesan di sebelah tombol, tombol tetap bisa dicoba lagi.
 */
export function DownloadButton({
  label,
  accessibleLabel,
  getUrl,
}: {
  /** Teks tombol, mis. "Unduh". */
  readonly label: string
  /** Label lengkap untuk pembaca layar, mis. "Unduh KTP.pdf". */
  readonly accessibleLabel: string
  readonly getUrl: () => Promise<string>
}) {
  const download = useMutation({
    mutationFn: getUrl,
    onSuccess: (url) => {
      startDownload(url)
    },
  })

  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <Button
        size="sm"
        variant="outline"
        aria-label={accessibleLabel}
        aria-busy={download.isPending || undefined}
        onClick={() => {
          if (!download.isPending) download.mutate()
        }}
      >
        {download.isPending ? (
          <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
        ) : (
          <Download aria-hidden="true" />
        )}
        {label}
      </Button>
      {download.isError ? (
        <span role="alert" className="text-caption font-medium text-status-merah-fg">
          Unduhan belum dapat dimulai. {describeError(download.error).message}
        </span>
      ) : null}
    </span>
  )
}
