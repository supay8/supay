import { saveBlob } from "./download"

export const auditSelectClass =
  "h-10 rounded-md border bg-background px-3 text-sm"

export function auditDate(value?: string | null) {
  return value && !value.startsWith("0001-")
    ? new Intl.DateTimeFormat("es-BO", {
        timeZone: "America/La_Paz",
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hourCycle: "h23",
      }).format(new Date(value))
    : "—"
}

export function exportAuditCsv(name: string, rows: unknown[][]) {
  const csv = rows
    .map((row) =>
      row
        .map((value) => {
          let text = String(value ?? "")
          if (/^[=+\-@\t\r]/.test(text)) text = `'${text}`
          return `"${text.replaceAll('"', '""')}"`
        })
        .join(",")
    )
    .join("\r\n")
  saveBlob(new Blob(["\ufeff", csv], { type: "text/csv;charset=utf-8" }), name)
}
