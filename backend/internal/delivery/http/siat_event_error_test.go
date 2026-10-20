package http

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/brandsrx/supay/internal/domain"
)

func TestEventQueryRejectionIsActionable(t *testing.T) {
	err := fmt.Errorf("lookup: %w", &domain.SiatRejectionError{Operation: "consulta de eventos", Messages: []domain.SiatRejectionMessage{{Code: 914, Message: "CUFD INVALIDO"}}})
	status, body := classifyError(err)
	body = enrichError(status, body)
	if status != http.StatusUnprocessableEntity || body.Code != CodeSiatRejected || body.Field != "cufd" || !strings.Contains(body.Message, "914") {
		t.Fatalf("status=%d body=%+v", status, body)
	}
	if len(body.Details) != 1 || body.Details[0].Code != 914 || !strings.Contains(body.Action, "evento") {
		t.Fatalf("body=%+v", body)
	}
}
