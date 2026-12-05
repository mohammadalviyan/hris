import { queryOptions, useQuery } from '@tanstack/react-query'

import { getHealth } from '@/api/health'

export const healthQueryOptions = queryOptions({
  queryKey: ['system', 'health'],
  queryFn: ({ signal }) => getHealth(signal),
  retry: false,
})

export function useHealthQuery() {
  return useQuery(healthQueryOptions)
}
