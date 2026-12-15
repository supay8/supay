import type { InvoiceStatus } from "../lib/types"

export const TRANSIENT_STATUSES: InvoiceStatus[] = ["PENDING", "SENDING"]

export const INVOICE_STATUS_LABELS: Record<InvoiceStatus, string> = {
  PENDING: "Borrador",
  SENDING: "Enviando",
  SENT: "Enviada",
  ACCEPTED: "Aceptada",
  REJECTED: "Rechazada",
  OBSERVED: "Observada",
  OFFLINE: "En contingencia",
  CANCELLED: "Anulada",
}

/**
 * Catálogo oficial motivoAnulacion del SIAT (sincronizarParametricaMotivoAnulacion).
 * Solo se usa como respaldo si el catálogo sincronizado de la empresa no está
 * disponible: el backend valida contra el catálogo sincronizado.
 */
export const MOTIVOS_ANULACION: ReadonlyArray<{ codigo: number; label: string }> = [
  { codigo: 1, label: "Factura mal emitida" },
  { codigo: 2, label: "Nota de crédito-débito mal emitida" },
  { codigo: 3, label: "Datos de emisión incorrectos" },
  { codigo: 4, label: "Factura o nota de crédito-débito devuelta" },
]

export const PLACEHOLDER_COMPANY_ID = "00000000-0000-0000-0000-000000000000"

/** Describes fiscal certainty without treating a local save as SIN acceptance. */
export const INVOICE_STATUS_DESCRIPTIONS: Record<InvoiceStatus, string> = {
  PENDING: "Borrador guardado. Aún no tiene confirmación de emisión del SIAT.",
  SENDING:
    "La emisión está en curso o pendiente de conciliación. Consulta su estado antes de volver a emitir desde tu sistema.",
  SENT: "Envío registrado. Falta confirmar el resultado de la validación ante el SIAT.",
  ACCEPTED: "El SIAT confirmó la aceptación de esta factura.",
  REJECTED:
    "El SIAT rechazó esta factura. Revisa su respuesta en la pestaña SIAT antes de corregirla desde tu sistema.",
  OBSERVED:
    "La factura tiene observaciones. Revisa el detalle del SIAT para conocer qué requiere atención.",
  OFFLINE:
    "Factura preparada en contingencia. Su aceptación está pendiente del registro del evento, envío del paquete y validación ante el SIAT.",
  CANCELLED:
    "La factura está anulada. Puedes consultar su información y el resultado fiscal en este detalle.",
}
