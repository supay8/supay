import assert from "node:assert/strict"
import test from "node:test"

import {
  ACCOUNT_NAV_SECTIONS,
  SETTINGS_SECTIONS,
  findSettingsSection,
  isNavItemActive,
  mergeNavSections,
  settingsSectionsFor,
} from "../src/lib/nav-config.ts"
import type { NavSection } from "../src/lib/nav-config.ts"
import { groupRoutesByScope } from "../src/lib/route-scopes.ts"

const billing: NavSection = {
  label: "Plan",
  flat: false,
  items: [{ label: "Facturación y plan", to: "/company/billing", icon: (() => null) as never }],
}

test("groupRoutesByScope defaults to company and keeps every scope", () => {
  const groups = groupRoutesByScope([
    { path: "/billing" },
    { path: "/account/billing", scope: "account" },
    { path: "/company/billing", scope: "settings" },
    { path: "/checkout", scope: "public" },
  ])
  assert.deepEqual(groups.company.map((r) => r.path), ["/billing"])
  assert.deepEqual(groups.account.map((r) => r.path), ["/account/billing"])
  assert.deepEqual(groups.settings.map((r) => r.path), ["/company/billing"])
  assert.deepEqual(groups.public.map((r) => r.path), ["/checkout"])
  assert.equal(groupRoutesByScope().company.length, 0)
})

test("mergeNavSections appends arrays and supports a merge function", () => {
  assert.equal(mergeNavSections(ACCOUNT_NAV_SECTIONS, [billing]).at(-1), billing)
  assert.equal(mergeNavSections(ACCOUNT_NAV_SECTIONS), ACCOUNT_NAV_SECTIONS)
  const replaced = mergeNavSections(SETTINGS_SECTIONS, (d) => d.slice(0, 1))
  assert.equal(replaced.length, 1)
})

test("extended settings sections drive lookup, activity and sandbox filtering", () => {
  const settings = mergeNavSections(SETTINGS_SECTIONS, [billing])
  assert.equal(findSettingsSection("/company/billing")?.label, undefined)
  assert.equal(findSettingsSection("/company/billing", settings)?.label, "Plan")
  assert.equal(isNavItemActive("/company/billing", "/company"), false)
  assert.equal(isNavItemActive("/company/billing", "/company", settings), true)
  const sandbox = settingsSectionsFor(true, settings)
  assert.ok(sandbox.some((s) => s.label === "Plan"))
  assert.ok(!sandbox.flatMap((s) => s.items).some((i) => i.to === "/company/siat"))
})
