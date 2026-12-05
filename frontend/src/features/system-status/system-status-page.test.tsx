import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { createQueryClient } from '@/app/query-client'

import { SystemStatusPage } from './system-status-page'

function renderPage() {
  const queryClient = createQueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <SystemStatusPage />
    </QueryClientProvider>,
  )
}

describe('SystemStatusPage', () => {
  it('menampilkan status sehat saat /healthz menjawab 200', async () => {
    const fetchFake = vi.fn<typeof fetch>(() =>
      Promise.resolve(new Response('{}', { status: 200 })),
    )
    vi.stubGlobal('fetch', fetchFake)

    renderPage()

    expect(screen.getByRole('status')).toHaveTextContent('Memeriksa koneksi ke API')
    expect(await screen.findByRole('heading', { name: 'API berjalan normal' })).toBeInTheDocument()
    const request = fetchFake.mock.calls[0]?.[0]
    expect(request).toBeInstanceOf(Request)
    expect(request instanceof Request && new URL(request.url).pathname).toBe('/healthz')
  })

  it('menampilkan error lalu pulih setelah pengguna menekan Periksa ulang koneksi', async () => {
    const fetchFake = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(new Response(null, { status: 503 }))
      .mockResolvedValueOnce(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchFake)
    const user = userEvent.setup()

    renderPage()

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('API menjawab dengan status 503')

    await user.click(screen.getByRole('button', { name: 'Periksa ulang koneksi' }))

    expect(await screen.findByRole('heading', { name: 'API berjalan normal' })).toBeInTheDocument()
    expect(fetchFake).toHaveBeenCalledTimes(2)
  })
})
