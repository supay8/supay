package http

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"log/slog"
	"net"
	"net/http"
	"reflect"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/usecase"
	goSiat "github.com/supay8/go-siat"
	"gorm.io/gorm"
)

// Taxonomía de códigos de error del contrato HTTP. Los clientes (y el SDK)
// programan contra estos códigos, nunca contra los mensajes: el texto puede
// cambiar, el código no.
const (
	CodeValidation       = "VALIDATION_ERROR"
	CodeNotFound         = "NOT_FOUND"
	CodeConflict         = "CONFLICT"
	CodeUnauthorized     = "UNAUTHORIZED"
	CodeForbidden        = "FORBIDDEN"
	CodeSiatRejected     = "SIAT_REJECTED"
	CodeSiatUnavailable  = "SIAT_UNAVAILABLE"
	CodeInternal         = "INTERNAL"
	CodeRateLimited      = "RATE_LIMITED"
	CodeMethodNotAllowed = "METHOD_NOT_ALLOWED"
)

// errorDetail es un mensaje individual dentro de un error (p.ej. cada
// observación devuelta por el SIAT en un rechazo).
type errorDetail struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// errorBody es el payload estándar de error.
type errorBody struct {
	RequestID   string        `json:"requestId,omitempty"`
	Reason      string        `json:"reason,omitempty"`
	Operation   string        `json:"operation,omitempty"`
	Retryable   bool          `json:"retryable"`
	Code        string        `json:"code"`
	Message     string        `json:"message"`
	Field       string        `json:"field,omitempty"`
	Suggestions []string      `json:"sugerencias,omitempty"`
	Action      string        `json:"accion,omitempty"`
	InvoiceID   string        `json:"invoiceId,omitempty"`
	Details     []errorDetail `json:"details,omitempty"`
}

// errorEnvelope es la forma única de error en toda la API:
// {"error": {"code": "...", "message": "...", "details": [...]}}.
type errorEnvelope struct {
	Error errorBody `json:"error"`
}

// classifyError mapea cualquier error de la aplicación a su status HTTP y
// cuerpo público. Es el ÚNICO punto de mapeo error→respuesta.
func classifyError(err error) (int, errorBody) {
	var contextual *domain.OperationError
	if errors.As(err, &contextual) {
		status, body := classifyError(contextual.Cause)
		if contextual.Reason != "" {
			body.Reason = contextual.Reason
		}
		if contextual.Operation != "" {
			body.Operation = contextual.Operation
		}
		if contextual.Field != "" {
			body.Field = contextual.Field
		}
		if contextual.Message != "" {
			body.Message = contextual.Message
		}
		if contextual.Action != "" {
			body.Action = contextual.Action
		}
		return status, body
	}
	if errors.Is(err, domain.ErrCertificateUnavailable) {
		return http.StatusConflict, errorBody{Code: CodeConflict, Reason: "CERTIFICATE_UNAVAILABLE", Message: "El certificado digital de la empresa no está disponible en el almacenamiento del servidor.", Action: "Suba el certificado .p12 nuevamente desde el panel y verifique que STORAGE_PATH apunte al volumen de certificados. Luego reintente la emisión."}
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "42P01", "42703":
			return http.StatusInternalServerError, errorBody{Code: CodeInternal, Reason: "DATABASE_SCHEMA_MISMATCH", Message: "La estructura de la base de datos no coincide con la versión de la API.", Action: "Solicite al administrador verificar las migraciones de esta versión y conserve la referencia de diagnóstico."}
		case "23505":
			return http.StatusConflict, errorBody{Code: CodeConflict, Reason: "DUPLICATE_RECORD", Message: "Ya existe un registro con los mismos datos únicos.", Action: "Consulte el registro existente antes de volver a crearlo."}
		case "23503":
			return http.StatusConflict, errorBody{Code: CodeConflict, Reason: "RELATED_RECORD_CONFLICT", Message: "La operación entra en conflicto con un registro relacionado.", Action: "Verifique que el recurso relacionado exista y no tenga dependencias incompatibles."}
		default:
			return http.StatusInternalServerError, errorBody{Code: CodeInternal, Reason: "DATABASE_ERROR", Message: "No se pudo completar la operación en la base de datos.", Action: "Conserve la referencia de diagnóstico y contacte a soporte."}
		}
	}
	var network net.Error
	var upstream *goSiat.SiatError
	if !errors.As(err, &upstream) && (errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &network) && network.Timeout())) {
		return http.StatusGatewayTimeout, errorBody{Code: CodeInternal, Reason: "OPERATION_TIMEOUT", Message: "Se agotó el tiempo de espera para completar la operación.", Action: "Consulte el estado del recurso antes de repetir una operación que modifica datos."}
	}

	var fiscalRejection *domain.SiatRejectionError
	if errors.As(err, &fiscalRejection) {
		body := errorBody{
			Code:        CodeSiatRejected,
			Operation:   fiscalRejection.Operation,
			Message:     "El SIAT rechazó la operación: " + fiscalRejection.Operation,
			Suggestions: []string{"Revise las observaciones del SIAT, el punto de venta y el intervalo de la contingencia."},
			Action:      "Consulte el evento y corrija los datos indicados antes de volver a registrarlo.",
		}
		for _, message := range fiscalRejection.Messages {
			body.Details = append(body.Details, errorDetail{Code: message.Code, Message: message.Message})
			if message.Code == 914 {
				body.Message = "El SIAT rechazó el CUFD usado para la operación (914). Revise el CUFD vigente del punto de venta."
				body.Field = "cufd"
				body.Suggestions = []string{"Verifique el punto de venta y la vigencia del CUFD de registro.", "Conserve el CUFD histórico con el que se emitieron las facturas offline."}
				body.Action = "Actualice el CUFD vigente y consulte el evento antes de volver a registrarlo."
			}
		}
		return http.StatusUnprocessableEntity, body
	}
	var rejected *usecase.EmissionRejectedError
	if errors.As(err, &rejected) {
		details := make([]errorDetail, 0, len(rejected.Mensajes))
		for _, m := range rejected.Mensajes {
			details = append(details, errorDetail{Code: m.Codigo, Message: m.Descripcion})
		}
		if len(details) == 0 {
			details = append(details, errorDetail{
				Code:    rejected.CodigoEstado,
				Message: "El SIAT no devolvió una descripción del rechazo.",
			})
		}
		return http.StatusUnprocessableEntity, errorBody{
			Code:    CodeSiatRejected,
			Message: "el documento fue rechazado por el SIAT",
			Details: details,
		}
	}

	if errors.Is(err, usecase.ErrSiatNoDisponible) {
		return http.StatusServiceUnavailable, errorBody{
			Code:    CodeSiatUnavailable,
			Message: "el servicio SIAT no está disponible",
		}
	}

	var siatErr *goSiat.SiatError
	if errors.As(err, &siatErr) {
		if goSiat.IsNetworkError(err) || goSiat.IsRetryable(err) {
			return http.StatusServiceUnavailable, errorBody{
				Code:    CodeSiatUnavailable,
				Message: "el servicio SIAT no está disponible",
			}
		}
		return http.StatusBadGateway, siatUpstreamBody(siatErr)
	}

	var badRequest *domain.BadRequestError
	var notFound *domain.NotFoundError
	var unauthorized *domain.UnauthorizedError
	var forbidden *domain.ForbiddenError
	switch {
	case isConflict(err):
		return http.StatusConflict, errorBody{Code: CodeConflict, Message: err.Error()}
	case errors.As(err, &unauthorized):
		return http.StatusUnauthorized, errorBody{Code: CodeUnauthorized, Message: err.Error()}
	case errors.As(err, &forbidden):
		return http.StatusForbidden, errorBody{Code: CodeForbidden, Message: err.Error()}
	case errors.As(err, &badRequest):
		return http.StatusBadRequest, errorBody{Code: CodeValidation, Message: err.Error()}
	case errors.As(err, &notFound), errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, errorBody{Code: CodeNotFound, Message: err.Error()}
	default:
		// Error no tipado: se trata como interno. El detalle nunca viaja al
		// cliente (puede contener SQL, URLs de SOAP, etc.), solo se loguea.
		return http.StatusInternalServerError, errorBody{
			Code:    CodeInternal,
			Message: "error interno del servidor",
		}
	}
}

// enrichError convierte un error técnico en una respuesta que indica al
// integrador qué revisar y cuál es el siguiente paso seguro.
func enrichError(status int, body errorBody) errorBody {
	if body.Reason == "" {
		body.Reason = body.Code
	}
	// A retry flag is advisory; mutations must first be reconciled by resource ID.
	body.Retryable = body.Code == CodeSiatUnavailable || body.Code == CodeRateLimited
	originalAction := body.Action
	if body.Reason == "SIAT_AUTH_REJECTED" {
		body.Retryable = false
		body.Suggestions = []string{"Verifique el token delegado de la empresa en el portal del SIN y su ambiente y sistema autorizados."}
		return body
	}

	if body.Field == "" {
		body.Field = inferErrorField(body.Message)
	}
	if len(body.Suggestions) > 0 && body.Action != "" {
		return body
	}
	switch body.Code {
	case CodeValidation:
		body.Suggestions = []string{
			"Revise el tipo, formato y valor del campo indicado.",
			"Revise los campos indicados antes de volver a emitir la factura.",
		}
		body.Action = "Corrija el payload y vuelva a enviar la solicitud."
	case CodeUnauthorized:
		body.Suggestions = []string{"Envíe un Bearer token vigente o una API key válida."}
		body.Action = "Corrija la autenticación y repita la solicitud."
	case CodeForbidden:
		body.Suggestions = []string{"Seleccione una empresa asociada al usuario autenticado."}
		body.Action = "Corrija X-Company-ID y vuelva a intentar."
	case CodeNotFound:
		body.Suggestions = []string{
			"Verifique que el identificador exista y pertenezca a la empresa autenticada.",
			"Consulte primero el recurso mediante su endpoint GET.",
		}
		body.Action = "Corrija el identificador y vuelva a intentar."
	case CodeConflict:
		body.Suggestions = []string{
			"Consulte el recurso existente antes de crear o modificar otro.",
			"Sincronice catálogos y parámetros SIAT si el conflicto depende de configuración tributaria.",
		}
		body.Action = "Resuelva el conflicto indicado y repita la operación."
	case CodeSiatRejected:
		body.Suggestions = []string{
			"Revise las observaciones incluidas en details.",
			"Valide nuevamente los datos y catálogos utilizados por la factura.",
		}
		body.Action = "Corrija la factura rechazada antes de solicitar una nueva emisión."
	case CodeSiatUnavailable:
		body.Suggestions = []string{
			"Espere unos segundos y consulte el estado de la factura.",
			"Consulte y reintente la factura existente por su ID, conservando su CUF.",
		}
		body.Action = "Reintente más tarde; no duplique la factura."
	case CodeMethodNotAllowed:
		body.Action = "Verifique el método y la ruta en la documentación de la API."
	case CodeRateLimited:
		body.Suggestions = []string{"Respete el header Retry-After antes de realizar otro intento."}
		body.Action = "Espere el intervalo indicado y vuelva a intentar."
	default:
		if status >= http.StatusInternalServerError {
			body.Suggestions = []string{"Conserve el X-Request-ID de la respuesta para diagnóstico."}
			body.Action = "Reintente más tarde o contacte a soporte con el X-Request-ID."
		}
	}
	if originalAction != "" {
		body.Action = originalAction
	}
	if body.InvoiceID != "" && (status >= 500 || body.Code == CodeSiatUnavailable) {
		body.Action = "Consulte el estado de la factura existente por invoiceId antes de reintentar; no cree otra factura para la misma operación."
	}
	return body
}

func inferErrorField(message string) string {
	message = strings.ToLower(message)
	fields := []struct {
		field string
		terms []string
	}{
		{"X-API-Key", []string{"x-api-key", "api key"}},
		{"posId", []string{"posId", "point_of_sale", "punto de venta"}},
		{"customer.documentNumber", []string{"documentNumber", "document_number", "número de documento", "documento del cliente"}},
		{"customer.name", []string{"customer.name", "clientName", "nombre del cliente"}},
		{"referenceInvoiceId", []string{"referenceInvoiceId", "reference_invoice_id", "referenciaFacturaId", "factura referenciada", "factura original"}},
		{"layout", []string{"layout"}},
		{"payment", []string{"payment"}},
		{"items[].data", []string{"datos_sector_detalle"}},
		{"data", []string{"datosSector", "datos_sector", "data."}},
		{"items[].sku", []string{"sku", "producto del ítem"}},
		{"items[].quantity", []string{"quantity", "cantidad"}},
		{"items[].price", []string{"price", "precio"}},
		{"items[].discount", []string{"discount", "descuento"}},
		{"invoiceType", []string{"invoiceType", "invoice_type", "tipo de factura"}},
		{"sector", []string{"documento sector", "sector"}},
		{"nit", []string{"nit"}},
	}
	for _, candidate := range fields {
		for _, term := range candidate.terms {
			if strings.Contains(message, strings.ToLower(term)) {
				return candidate.field
			}
		}
	}
	return ""
}

// isConflict reconoce los errores centinela de dominio (conflictos de
// unicidad y dependencias al eliminar) además de ConflictError tipado.
func isConflict(err error) bool {
	var conflict *domain.ConflictError
	if errors.As(err, &conflict) {
		return true
	}
	for _, sentinel := range []error{domain.ErrCompanyNitConflict, domain.ErrCompanyHasDependencies, domain.ErrBranchSucursalConflict, domain.ErrPointOfSaleCodeConflict, domain.ErrPointOfSaleHasDependencies} {
		if errors.Is(err, sentinel) {
			return true
		}
	}

	return false
}

// respondError es la salida uniforme de errores HTTP: clasifica el error,
// registra diagnósticos seguros server-side y escribe el envelope estándar.
func RespondError(w http.ResponseWriter, err error) {
	status, body := classifyError(err)
	logError(w, status, body, err)
	writeErrorBody(w, status, body)
}

// respondErrorWithInvoiceID es igual a respondError pero anexa el invoice_id
// en el cuerpo cuando la operación ya creó/identificó una factura (p.ej. emisión
// rechazada por el SIAT). El invoiceID puede estar vacío; en ese caso delega a
// respondError sin modificar el envelope.
func RespondErrorWithInvoiceID(w http.ResponseWriter, err error, invoiceID string) {
	if invoiceID == "" {
		RespondError(w, err)
		return
	}
	status, body := classifyError(err)
	body.InvoiceID = invoiceID
	if body.Operation == "" {
		body.Operation = "invoice.operation"
	}
	logError(w, status, body, err)
	writeErrorBody(w, status, body)
}

// respondValidation responde 400 VALIDATION_ERROR con un mensaje público
// (payload ilegible, parámetro faltante, etc.).
func RespondValidation(w http.ResponseWriter, message string) {
	writeErrorBody(w, http.StatusBadRequest, errorBody{Code: CodeValidation, Message: message})
}

// respondNotFound responde 404 NOT_FOUND con un mensaje público.
func RespondNotFound(w http.ResponseWriter, message string) {
	writeErrorBody(w, http.StatusNotFound, errorBody{Code: CodeNotFound, Message: message})
}

// writeErrorBody serializa el envelope de error.
func writeErrorBody(w http.ResponseWriter, status int, body errorBody) {
	body.RequestID = w.Header().Get("X-Request-ID")
	WriteJSON(w, status, errorEnvelope{Error: enrichError(status, body)})
}

// WriteErrorBody escribe un envelope de error con código y mensaje explícitos.
// Útil para módulos autónomos que necesitan devolver un error interno concreto
// sin pasar por la clasificación automática.
func WriteErrorBody(w http.ResponseWriter, status int, code, message string) {
	writeErrorBody(w, status, errorBody{Code: code, Message: message})
}

// listResponse es el envelope estándar de listados. limit/offset solo
// aparecen en los listados paginados.
type listResponse struct {
	Items  any `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

// RespondList escribe un listado con envelope. Para listados sin paginación,
// pasar limit=offset=0 (los campos se omiten del JSON). Un slice nil se
// serializa como items: [] en lugar de null.
func RespondList(w http.ResponseWriter, items any, total, limit, offset int) {
	if items == nil {
		items = []any{}
	} else if rv := reflect.ValueOf(items); rv.Kind() == reflect.Slice && rv.IsNil() {
		items = reflect.MakeSlice(rv.Type(), 0, 0).Interface()
	}
	WriteJSON(w, http.StatusOK, listResponse{Items: items, Total: total, Limit: limit, Offset: offset})
}

// writeJSON serializa un payload con el status indicado.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// DescribeError applies the same contract to failed operations within a partial
// result. The legacy error string remains available to older integrations.
func DescribeError(w http.ResponseWriter, err error) errorBody {
	status, body := classifyError(err)
	body.RequestID = w.Header().Get("X-Request-ID")
	logError(w, status, body, err)
	return enrichError(status, body)
}

func logError(w http.ResponseWriter, status int, body errorBody, err error) {
	body = enrichError(status, body)
	// Never log SQL, tokens, XML or arbitrary cause messages. Preserve safe
	// structural diagnostics which survive the log redactor.
	types := []string{}
	current := err
	for i := 0; current != nil && i < 12; i++ {
		types = append(types, fmt.Sprintf("%T", current))
		current = errors.Unwrap(current)
	}
	attrs := []any{"request_id", w.Header().Get("X-Request-ID"), "status", status, "error_code", body.Code, "reason", body.Reason, "operation", body.Operation, "cause_types", strings.Join(types, " -> "), "failure_fingerprint", fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(err))))}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		attrs = append(attrs, "sql_state", pg.Code)
	}
	if status >= 500 {
		slog.Error("request fallido", attrs...)
	} else {
		slog.Warn("request rechazado", attrs...)
	}
}

// siatUpstreamBody describe un rechazo del SIAT con el motivo que el propio
// SIAT devolvió (mensajes con código o faultstring), en lugar de un genérico:
// sin él no se distingue un token inválido de un CUIS rechazado.
func siatUpstreamBody(siatErr *goSiat.SiatError) errorBody {
	body := errorBody{Code: CodeSiatUnavailable, Message: "el servicio SIAT no respondió correctamente"}
	for _, m := range siatErr.Mensajes {
		body.Details = append(body.Details, errorDetail{Code: m.Codigo, Message: m.Descripcion})
	}
	fault, _ := siatErr.Details["faultstring"].(string)
	fault = strings.TrimSpace(fault)
	switch {
	case siatErr.Code == "AUTH_FAILED":
		body.Reason = "SIAT_AUTH_REJECTED"
		body.Field = "tokenDelegado"
		body.Message = "El SIAT rechazó el token delegado de la empresa"
		if fault != "" {
			body.Message += ": " + fault
		}
		body.Action = "Verifique que el token delegado, el código de sistema, el NIT y el ambiente correspondan al mismo sistema registrado en el SIN."
	case len(body.Details) > 0:
		body.Code = CodeSiatRejected
		body.Message = "El SIAT rechazó la operación"
		if siatErr.SiatCode != 0 {
			body.Message = fmt.Sprintf("El SIAT rechazó la operación (código %d)", siatErr.SiatCode)
		}
	case fault != "":
		body.Message = "El SIAT devolvió un error: " + fault
	}
	return body
}
