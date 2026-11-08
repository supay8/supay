package ports

import "context"

type SandboxRecord struct {
	State   int      `json:"state"`
	Receipt string   `json:"receipt"`
	Count   int      `json:"count"`
	Cufs    []string `json:"cufs,omitempty"`
}

// SandboxStore keeps simulated external state durable across API replicas.
type SandboxStore interface {
	PutSandboxRecord(context.Context, string, string, string, SandboxRecord) error
	GetSandboxRecord(context.Context, string, string, string) (SandboxRecord, error)
	TransitionSandboxRecord(context.Context, string, string, string, int, int) (SandboxRecord, error)
}
