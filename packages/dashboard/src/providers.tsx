import * as React from "react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { ThemeProvider } from "./components/theme-provider"
import { ErrorBoundary } from "./components/error-boundary"
import { TooltipProvider } from "./components/ui/tooltip"
import { Toaster } from "./components/ui/sonner"
import { HostError } from "./host"
import { CompanyScopeSync } from "./components/company-scope-sync"

export interface DashboardProvidersProps {
  children: React.ReactNode
  queryClient?: QueryClient
}

export function DashboardProviders({ children, queryClient }: DashboardProvidersProps) {
  const [client] = React.useState(() =>
    queryClient ?? new QueryClient({
      defaultOptions: {
        queries: {
          retry: (count, error) => count < 1 && !(error instanceof HostError && error.status < 500),
          refetchOnWindowFocus: false,
          staleTime: 30_000,
        },
      },
    })
  )

  return (
    <ThemeProvider>
      <QueryClientProvider client={client}>
        <CompanyScopeSync />
        <TooltipProvider>
          <ErrorBoundary>{children}</ErrorBoundary>
          <Toaster position="top-center" richColors />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  )
}
