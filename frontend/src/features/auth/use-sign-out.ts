import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'

import { logout } from './auth-api'
import { forgetSession } from './session'

/** Keluar: hapus sesi di server lalu bersihkan data lokal dan kembali ke /masuk. */
export function useSignOut() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: logout,
    // Logout selalu dianggap berhasil di sisi klien; error tidak dilempar ke boundary.
    throwOnError: false,
    onSettled: async () => {
      // Keluar selalu membersihkan data lokal, juga bila server sudah tidak mengenali sesi.
      queryClient.clear()
      forgetSession(queryClient)
      await navigate({ to: '/masuk', search: { notice: 'signed-out' }, replace: true })
    },
  })
}
