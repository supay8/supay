import test from "node:test"
import assert from "node:assert/strict"
import {
  readInvoiceFilters,
  patchInvoiceFilters,
  parseFilterDate,
} from "../src/lib/invoice-filters.ts"
import { INVOICE_STATUSES } from "../src/lib/types.ts"

test("invoice URL restores combined statuses, page, dates, query and open detail", () => {
  const filters = readInvoiceFilters(
    new URLSearchParams(
      "status=PENDING,SENDING&status=REJECTED,PENDING&pos=pos-7&page=3&from=2026-10-01&to=2026-10-16&q=%20Ada%20&invoice=invoice-9"
    ),
    INVOICE_STATUSES
  )
  assert.deepEqual(filters.statuses, ["PENDING", "SENDING", "REJECTED"])
  assert.equal(filters.page, 2)
  assert.equal(filters.posFilter, "pos-7")
  assert.equal(filters.q, "Ada")
  assert.equal(filters.selectedId, "invoice-9")
  assert.equal(filters.range?.from?.getDate(), 1)
  assert.equal(filters.range?.to?.getDate(), 16)
})

test("malformed URLs cannot send invalid statuses, dates or unsafe offsets", () => {
  for (const page of [
    "0",
    "-1",
    "1.5",
    "Infinity",
    "9007199254740991",
    "abc",
  ]) {
    assert.equal(
      readInvoiceFilters(new URLSearchParams({ page }), INVOICE_STATUSES).page,
      0
    )
  }
  const filters = readInvoiceFilters(
    new URLSearchParams("status=UNKNOWN,ACCEPTED&from=2026-02-30&to=invalid"),
    INVOICE_STATUSES
  )
  assert.deepEqual(filters.statuses, ["ACCEPTED"])
  assert.equal(filters.range, undefined)
  assert.equal(parseFilterDate("2026-02-29"), undefined)
  assert.equal(parseFilterDate("2024-02-29")?.getDate(), 29)
  assert.equal(
    readInvoiceFilters(
      new URLSearchParams("from=2026-10-16&to=2026-10-01"),
      INVOICE_STATUSES
    ).to,
    undefined
  )
})

test("opening and closing a detail preserves list context and host parameters", () => {
  const list = new URLSearchParams(
    "status=REJECTED&page=4&q=Ada&host_view=cloud"
  )
  const opened = patchInvoiceFilters(list, { invoice: "invoice-9" })
  assert.equal(opened.get("invoice"), "invoice-9")
  assert.equal(opened.get("page"), "4")
  assert.equal(opened.get("q"), "Ada")
  assert.equal(opened.get("host_view"), "cloud")
  assert.equal(list.has("invoice"), false)
  assert.equal(
    patchInvoiceFilters(opened, { invoice: null }).toString(),
    list.toString()
  )
})

test("quick views replace all repeated statuses and reset pagination", () => {
  const next = patchInvoiceFilters(
    new URLSearchParams("status=ACCEPTED&status=REJECTED&page=8&pos=pos-7"),
    { status: ["PENDING", "SENDING"], page: null }
  )
  assert.deepEqual(readInvoiceFilters(next, INVOICE_STATUSES).statuses, [
    "PENDING",
    "SENDING",
  ])
  assert.equal(next.has("page"), false)
  assert.equal(next.get("pos"), "pos-7")
  assert.equal(
    patchInvoiceFilters(next, { status: [], pos: null }).toString(),
    ""
  )
})
