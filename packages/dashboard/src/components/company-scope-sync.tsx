import * as React from "react"
import { useQueryClient } from "@tanstack/react-query"
import { useAuth } from "../auth-context"

/** Retire the outgoing workspace after React commits the new selection.
 * Every tenant query carries its company ID at queryKey[1]. Keeping the current
 * queries avoids destroying observers that are already loading the new view.
 */
export function CompanyScopeSync() {
  const queryClient = useQueryClient()
  const { activeCompany, user } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const userId = user?.id ?? ""
  React.useLayoutEffect(() => {
    if (!userId || !companyId) {
      void queryClient.cancelQueries()
      queryClient.clear()
      return
    }
    const outgoing = { predicate: (query: { queryKey: readonly unknown[] }) =>
      query.queryKey.length > 1 && query.queryKey[1] !== companyId }
    void queryClient.cancelQueries(outgoing)
    queryClient.removeQueries(outgoing)
  }, [queryClient, companyId, userId])
  return null
}
