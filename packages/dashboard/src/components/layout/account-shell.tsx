import { AppShell } from "./app-shell"

/** Personal routes never require a selected fiscal company. */
export function AccountShell() {
  return <AppShell scope="account" />
}
