package domain

import "fmt"

type SiatRejectionMessage struct {
	Code    int
	Message string
}

// SiatRejectionError contains only messages returned by the fiscal service.
type SiatRejectionError struct {
	Operation string
	Messages  []SiatRejectionMessage
}

func (e *SiatRejectionError) Error() string {
	return fmt.Sprintf("%s rechazada por el SIAT: %v", e.Operation, e.Messages)
}
