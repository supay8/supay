package app

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestCloudShutdownForcesActiveHTTPConnectionsWithinSharedBudget(t *testing.T) {
	signal, cancelSignal := context.WithCancel(context.Background())
	defer cancelSignal()
	shutdown, cancelShutdown := NewShutdownContext(signal, 50*time.Millisecond)
	defer cancelShutdown()
	address := make(chan string, 1)
	started := make(chan struct{})
	finished := make(chan struct{})
	srv := &http.Server{Addr: "127.0.0.1:0", BaseContext: func(listener net.Listener) context.Context {
		address <- listener.Addr().String()
		return context.Background()
	}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done(); close(finished) })}
	result := make(chan error, 1)
	go func() { result <- RunServerWithShutdownContext(signal, srv, shutdown) }()
	var addr string
	select {
	case addr = <-address:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not start")
	}
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		resp, err := http.Get("http://" + addr)
		if err == nil {
			resp.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	cancelSignal()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("expected bounded forced shutdown")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown exceeded shared budget")
	}
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("active handler was not cancelled")
	}
	select {
	case <-clientDone:
	case <-time.After(time.Second):
		t.Fatal("client connection remains open")
	}
}
