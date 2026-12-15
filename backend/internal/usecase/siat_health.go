package usecase

import (
	"sync"
	"time"
)

// SiatHealth decide, sin tocar la red, si una venta debe intentar el SIN o ir
// directo a contingencia. Es un circuit breaker por empresa:
//
//   - Fail abre el circuito durante cooldown: las ventas siguientes de
//     cualquier punto de venta de la empresa salen offline al instante.
//   - Una emisión en curso que supera slowAfter también lo abre para las
//     demás cajas: nadie hace fila detrás de un SIN que no responde.
//   - Succeed lo cierra (una emisión aceptada o una regularización exitosa).
//
// El estado vive en memoria del proceso. La señal durable entre réplicas es la
// contingencia abierta por punto de venta, que siempre se respeta primero.
type SiatHealth struct {
	mu        sync.Mutex
	now       func() time.Time
	cooldown  time.Duration
	slowAfter time.Duration
	seq       uint64
	companies map[string]*siatHealthState
}

type siatHealthState struct {
	openUntil time.Time
	reason    string
	inflight  map[uint64]time.Time
}

const (
	defaultSiatOutageCooldown = time.Minute
	defaultSiatSlowThreshold  = 3 * time.Second
)

func NewSiatHealth(cooldown, slowAfter time.Duration) *SiatHealth {
	if cooldown <= 0 {
		cooldown = defaultSiatOutageCooldown
	}
	if slowAfter <= 0 {
		slowAfter = defaultSiatSlowThreshold
	}
	return &SiatHealth{now: time.Now, cooldown: cooldown, slowAfter: slowAfter, companies: map[string]*siatHealthState{}}
}

func (h *SiatHealth) state(companyID string) *siatHealthState {
	s := h.companies[companyID]
	if s == nil {
		s = &siatHealthState{inflight: map[uint64]time.Time{}}
		h.companies[companyID] = s
	}
	return s
}

// Degraded informa si la empresa debe emitir en contingencia sin consultar al SIN.
func (h *SiatHealth) Degraded(companyID string) (bool, string) {
	if h == nil {
		return false, ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.companies[companyID]
	if s == nil {
		return false, ""
	}
	now := h.now()
	if now.Before(s.openUntil) {
		return true, s.reason
	}
	for _, started := range s.inflight {
		if now.Sub(started) >= h.slowAfter {
			return true, "el SIN no respondió a una emisión en curso"
		}
	}
	return false, ""
}

// Begin registra una llamada al SIN en curso; la función devuelta la retira.
func (h *SiatHealth) Begin(companyID string) func() {
	if h == nil {
		return func() {}
	}
	h.mu.Lock()
	h.seq++
	id := h.seq
	h.state(companyID).inflight[id] = h.now()
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		if s := h.companies[companyID]; s != nil {
			delete(s.inflight, id)
		}
		h.mu.Unlock()
	}
}

// Fail abre el circuito de la empresa durante el cooldown.
func (h *SiatHealth) Fail(companyID, reason string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.state(companyID)
	s.openUntil = h.now().Add(h.cooldown)
	s.reason = reason
}

// Succeed cierra el circuito: el SIN respondió.
func (h *SiatHealth) Succeed(companyID string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.companies[companyID]; s != nil {
		s.openUntil = time.Time{}
		s.reason = ""
		if len(s.inflight) == 0 {
			delete(h.companies, companyID)
		}
	}
}
