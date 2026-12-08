import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'

import { ConsentStep } from './consent-step'

const consent = {
  version: '2026-12-01',
  title: 'Persetujuan data biometrik',
  body: 'Data wajah dipakai untuk clock-in.\n\nDisimpan di Indonesia.',
}

describe('ConsentStep', () => {
  it('menampilkan teks dan versi dari API sebagai paragraf', () => {
    render(<ConsentStep consent={consent} onAgree={vi.fn()} submitting={false} />)
    expect(screen.getByRole('heading', { name: 'Persetujuan data biometrik' })).toBeInTheDocument()
    expect(screen.getByText('Versi 2026-12-01')).toBeInTheDocument()
    expect(screen.getByText('Disimpan di Indonesia.')).toBeInTheDocument()
  })

  it('tidak mengirim tanpa centang: error di kotak centang dan fokus ke sana', async () => {
    const user = userEvent.setup()
    const onAgree = vi.fn()
    render(<ConsentStep consent={consent} onAgree={onAgree} submitting={false} />)
    await user.click(screen.getByRole('button', { name: 'Setuju dan lanjutkan' }))
    expect(onAgree).not.toHaveBeenCalled()
    const checkbox = screen.getByRole('checkbox')
    expect(checkbox).toHaveFocus()
    expect(checkbox).toHaveAttribute('aria-invalid', 'true')
    expect(checkbox).toHaveAccessibleDescription('Centang persetujuan untuk melanjutkan.')

    await user.keyboard(' ')
    expect(screen.queryByText('Centang persetujuan untuk melanjutkan.')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Setuju dan lanjutkan' }))
    expect(onAgree).toHaveBeenCalledTimes(1)
  })

  it('mengabaikan kirim ganda selama menyimpan dan menampilkan error simpan', async () => {
    const user = userEvent.setup()
    const onAgree = vi.fn()
    const { rerender } = render(<ConsentStep consent={consent} onAgree={onAgree} submitting />)
    await user.click(screen.getByRole('checkbox'))
    await user.click(screen.getByRole('button', { name: 'Setuju dan lanjutkan' }))
    expect(onAgree).not.toHaveBeenCalled()
    rerender(
      <ConsentStep
        consent={consent}
        onAgree={onAgree}
        submitting={false}
        submitError={new TypeError('offline')}
      />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Persetujuan belum tersimpan')
  })

  it('tanpa temuan axe serius', async () => {
    const view = render(<ConsentStep consent={consent} onAgree={vi.fn()} submitting={false} />)
    expect(await seriousAxeFindings(view.container)).toEqual([])
  })
})
