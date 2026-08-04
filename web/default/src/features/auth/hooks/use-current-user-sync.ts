/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useEffect } from 'react'
import { useQuery, type QueryClient } from '@tanstack/react-query'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'
import { getSelf } from '@/lib/api'

const CURRENT_USER_REFRESH_INTERVAL = 30 * 1000

export const currentUserQueryKey = ['auth', 'current-user'] as const

async function fetchCurrentUser(): Promise<AuthUser> {
  const response = await getSelf()
  if (!response.success || !response.data) {
    throw new Error(response.message || 'Failed to refresh current user')
  }
  return response.data as AuthUser
}

export async function refreshCurrentUser(
  queryClient: QueryClient
): Promise<AuthUser> {
  const user = await queryClient.fetchQuery({
    queryKey: currentUserQueryKey,
    queryFn: fetchCurrentUser,
    staleTime: 0,
  })
  useAuthStore.getState().auth.setUser(user)
  return user
}

export function useCurrentUserSync(): void {
  const setUser = useAuthStore((state) => state.auth.setUser)
  const query = useQuery({
    queryKey: currentUserQueryKey,
    queryFn: fetchCurrentUser,
    staleTime: 10 * 1000,
    refetchInterval: CURRENT_USER_REFRESH_INTERVAL,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: 'always',
    retry: 1,
  })

  useEffect(() => {
    if (query.data) {
      setUser(query.data)
    }
  }, [query.data, setUser])
}
