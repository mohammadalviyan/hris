import axe from 'axe-core'

export interface AxeFinding {
  readonly id: string
  readonly impact: string | null | undefined
  readonly help: string
  readonly nodes: readonly string[]
}

/**
 * Jalankan axe-core pada `root` (bawaan seluruh dokumen) dan kembalikan temuan serious/critical.
 * jsdom tidak menghitung layout, jadi `color-contrast` hanya bisa dicek di browser; pasangan warna
 * token sudah diverifikasi 4.5:1 di docs/design/tokens.json.
 */
export async function seriousAxeFindings(root: Element = document.body): Promise<AxeFinding[]> {
  const results = await axe.run(root, { resultTypes: ['violations'] })
  return results.violations
    .filter((violation) => violation.impact === 'serious' || violation.impact === 'critical')
    .map((violation) => ({
      id: violation.id,
      impact: violation.impact,
      help: violation.help,
      nodes: violation.nodes.map((node) => node.html),
    }))
}
