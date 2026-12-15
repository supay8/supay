package usecase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
)

func TestSiatHealthOpensOnFailureAndClosesOnSuccess(t *testing.T) {
	now := time.Unix(1_000, 0)
	h := NewSiatHealth(time.Minute, 3*time.Second)
	h.now = func() time.Time { return now }

	if down, _ := h.Degraded("A"); down {
		t.Fatal("una empresa sin historial no está degradada")
	}
	h.Fail("A", "timeout")
	if down, reason := h.Degraded("A"); !down || reason != "timeout" {
		t.Fatalf("tras una falla la empresa debe ir a contingencia: %v %q", down, reason)
	}
	if down, _ := h.Degraded("B"); down {
		t.Fatal("la falla de una empresa no degrada a otra")
	}
	now = now.Add(time.Minute)
	if down, _ := h.Degraded("A"); down {
		t.Fatal("pasado el cooldown se vuelve a intentar en línea")
	}
	h.Fail("A", "timeout")
	h.Succeed("A")
	if down, _ := h.Degraded("A"); down {
		t.Fatal("una respuesta del SIN cierra el circuito")
	}
}

func TestSiatHealthSlowInflightDegradesOtherSales(t *testing.T) {
	now := time.Unix(1_000, 0)
	h := NewSiatHealth(time.Minute, 3*time.Second)
	h.now = func() time.Time { return now }

	done := h.Begin("A")
	now = now.Add(2 * time.Second)
	if down, _ := h.Degraded("A"); down {
		t.Fatal("una emisión en curso dentro del umbral no degrada")
	}
	now = now.Add(time.Second)
	if down, _ := h.Degraded("A"); !down {
		t.Fatal("una emisión colgada más que el umbral debe sacar a las demás ventas a contingencia")
	}
	done()
	if down, _ := h.Degraded("A"); down {
		t.Fatal("al terminar la emisión lenta deja de degradar por sí sola")
	}
}

func TestSiatHealthNilIsClosed(t *testing.T) {
	var h *SiatHealth
	h.Fail("A", "x")
	h.Succeed("A")
	h.Begin("A")()
	if down, _ := h.Degraded("A"); down {
		t.Fatal("sin detector configurado nunca se degrada")
	}
}

func TestRequestNeverSentOnlyForConnectionSetupFailures(t *testing.T) {
	dial := &url.Error{Op: "Post", URL: "https://siat", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}
	dns := &url.Error{Op: "Post", URL: "https://siat", Err: &net.DNSError{Err: "no such host", Name: "siat"}}
	read := &url.Error{Op: "Post", URL: "https://siat", Err: &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset by peer")}}
	timeout := &url.Error{Op: "Post", URL: "https://siat", Err: context.DeadlineExceeded}
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"dial":       {fmt.Errorf("siat emision: %w", &emissionDispatchError{dial}), true},
		"dns":        {&emissionDispatchError{dns}, true},
		"read reset": {&emissionDispatchError{read}, false},
		"timeout":    {&emissionDispatchError{timeout}, false},
		"eof":        {&emissionDispatchError{io.EOF}, false},
	} {
		if got := requestNeverSent(tc.err); got != tc.want {
			t.Errorf("%s: requestNeverSent=%v, se esperaba %v", name, got, tc.want)
		}
		if !isSIATOutage(tc.err) {
			t.Errorf("%s: debe reconocerse como caída del SIN", name)
		}
	}
}

func TestSIATOutageRecognizesUnavailableRejectionButNotFiscalRejection(t *testing.T) {
	unavailable := &domain.OperationError{Cause: &domain.SiatRejectionError{Operation: "cufd", Messages: []domain.SiatRejectionMessage{{Code: 995, Message: "servicio no disponible"}}}}
	if !isSIATOutage(unavailable) {
		t.Fatal("un código de indisponibilidad del SIN es una caída")
	}
	fiscal := &domain.SiatRejectionError{Operation: "cufd", Messages: []domain.SiatRejectionMessage{{Code: 1001, Message: "NIT inválido"}}}
	if isSIATOutage(fiscal) {
		t.Fatal("un rechazo fiscal nunca abre contingencia")
	}
	if isSIATOutage(context.Canceled) {
		t.Fatal("el cliente que cancela no es una caída del SIN")
	}
}
