import { MsalProvider } from '@azure/msal-react'
import { QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'

import { msalInstance } from '@/lib/auth'
import { queryClient } from '@/lib/query/query-client'

export function Providers({ children }: { children: ReactNode }) {
  return (
    <MsalProvider instance={msalInstance}>
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    </MsalProvider>
  )
}
