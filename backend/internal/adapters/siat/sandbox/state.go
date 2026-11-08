package sandbox

import (
	"context"
	"errors"
	"sync"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type memoryStore struct {
	mu      sync.Mutex
	records map[string]ports.SandboxRecord
}

func (m *memoryStore) PutSandboxRecord(ctx context.Context, t, k, id string, r ports.SandboxRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := t + "/" + k + "/" + id
	if _, ok := m.records[key]; !ok {
		m.records[key] = r
	}
	return nil
}
func (m *memoryStore) GetSandboxRecord(ctx context.Context, t, k, id string) (ports.SandboxRecord, error) {
	if err := ctx.Err(); err != nil {
		return ports.SandboxRecord{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.records[t+"/"+k+"/"+id]
	if !ok {
		return r, domain.ErrNotFound
	}
	return r, nil
}
func (m *memoryStore) TransitionSandboxRecord(ctx context.Context, t, k, id string, from, to int) (ports.SandboxRecord, error) {
	if err := ctx.Err(); err != nil {
		return ports.SandboxRecord{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := t + "/" + k + "/" + id
	r, ok := m.records[key]
	if !ok || r.State != from {
		return r, domain.NewConflictError("transición sandbox inválida o documento inexistente")
	}
	r.State = to
	m.records[key] = r
	return r, nil
}

func NewWorkspaceService(owner string, store ports.SandboxStore, serializer ports.DocumentSerializer, scenario string) *FiscalService {
	if store == nil {
		store = &memoryStore{records: make(map[string]ports.SandboxRecord)}
	}
	return &FiscalService{owner: owner, store: store, serializer: serializer, scenario: scenario}
}
func documentResult(record ports.SandboxRecord, code int) ports.FiscalDocumentResult {
	if code == 0 {
		code = record.State
	}
	return ports.FiscalDocumentResult{Transaccion: code != 902, CodigoEstado: code, CodigoRecepcion: record.Receipt, Mensajes: []ports.FiscalMessage{{Codigo: code, Descripcion: "Resultado simulado del sandbox"}}}
}
func (s *FiscalService) transition(ctx context.Context, q ports.FiscalDocumentQuery, from, to, response int) (ports.FiscalDocumentResult, error) {
	record, err := s.store.TransitionSandboxRecord(ctx, s.owner, "document", q.Cuf, from, to)
	if err != nil {
		var conflict *domain.ConflictError
		if errors.As(err, &conflict) {
			return documentResult(ports.SandboxRecord{}, 902), nil
		}
		return ports.FiscalDocumentResult{}, err
	}
	return documentResult(record, response), nil
}
