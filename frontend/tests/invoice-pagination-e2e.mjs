// Run by the Go HTTP/PostgreSQL integration test against a disposable server.
import assert from "node:assert/strict"
import { createServer } from "vite"

const server = await createServer({ configFile: new URL("../vite.config.ts", import.meta.url).pathname, server: { middlewareMode: true }, appType: "custom" })
try {
  const { createSelfHostedHost } = await server.ssrLoadModule(new URL("../../packages/dashboard/src/hosts/self-hosted.ts", import.meta.url).pathname)
  const requests = []
  const host = createSelfHostedHost({
    baseUrl: process.env.SUPAY_PAGINATION_TEST_URL,
    apiKey: process.env.SUPAY_PAGINATION_TEST_KEY,
    fetchImpl: async (url, options) => {
      requests.push(new URL(url))
      assert.equal(new URL(url).pathname, "/v1/invoices", "one invoice page must not enumerate POS")
      assert.ok(requests.length <= 5, "client is enumerating the history")
      return fetch(url, options)
    },
  })
  host.setActiveCompanyId(process.env.SUPAY_PAGINATION_TEST_TENANT)
  const page = await host.listInvoices({ status: ["PENDING", "SENDING"], q: "histórico", limit: 5, offset: 40 })
  assert.equal(requests.length, 1)
  assert.equal(page.total, 668)
  assert.equal(page.limit, 5)
  assert.equal(page.offset, 40)
  assert.equal(page.items.length, 5)
  assert.ok(page.items.every(invoice => invoice.company_id === process.env.SUPAY_PAGINATION_TEST_TENANT && ["PENDING", "SENDING"].includes(invoice.status)))
  for (const status of ["PENDING", "REJECTED", "OFFLINE", "ACCEPTED"]) await host.listInvoices({ status: [status], limit: 5 })
  assert.equal(requests.length, 5)
  console.log("Actual dashboard HTTP client: 1 request for a filtered page; 4 requests for 4 dashboard sections; no history traversal.")
} finally {
  await server.close()
}
