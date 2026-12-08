import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { seriousAxeFindings } from '@/test/axe'

import { ConsentStep } from './consent-step'
import { consentText as consent } from './face-fixtures'

describe('ConsentStep', () => {
  it('menampilkan teks, bagian, versi, dan kalimat persetujuan dari API', () => {
    render(<ConsentStep consent={consent} onAgree={vi.fn()} submitting={false} />)
    expect(
      screen.getByRole('heading', { name: 'Persetujuan pemrosesan data biometrik' }),
    ).toBeInTheDocument()
    expect(screen.getByText(/Versi biometric-v1/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Lokasi penyimpanan' })).toBeInTheDocument()
    expect(screen.getByText(/disimpan di server di Indonesia/)).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: consent.agreement })).toBeInTheDocument()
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
        submitError="Tidak dapat terhubung ke server."
      />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Persetujuan belum tersimpan')
  })

  it('tanpa temuan axe serius', async () => {
    const view = render(<ConsentStep consent={consent} onAgree={vi.fn()} submitting={false} />)
    expect(await seriousAxeFindings(view.container)).toEqual([])
  })
})
