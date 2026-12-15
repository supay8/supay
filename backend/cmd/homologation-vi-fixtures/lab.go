package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// This is a separate loopback-only test process, never mounted in the API.
// It creates PILOTO fixtures; event registration and sending remain manual.
func labHandler(baseURL string, execute func(request) (result, error)) http.Handler {
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"mode": "PILOTO_FIXTURES_ONLY", "apiBaseUrl": baseURL})
	})
	mux.HandleFunc("POST /fixtures", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Origin") != "" {
			http.Error(w, `{"error":"use Postman Desktop, no navegador"}`, http.StatusForbidden)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, `{"error":"Content-Type application/json requerido"}`, http.StatusUnsupportedMediaType)
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" || token == r.Header.Get("Authorization") || r.Header.Get("X-Company-ID") == "" {
			http.Error(w, `{"error":"requiere Bearer y X-Company-ID"}`, http.StatusUnauthorized)
			return
		}
		var req request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, `{"error":"JSON inválido"}`, http.StatusBadRequest)
			return
		}
		if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			http.Error(w, `{"error":"solo un JSON"}`, http.StatusBadRequest)
			return
		}
		if req.Action != "seed-local" && req.Action != "release" {
			http.Error(w, `{"error":"action debe ser seed-local o release"}`, http.StatusBadRequest)
			return
		}
		req.BaseURL, req.AccessToken, req.CompanyID = baseURL, token, r.Header.Get("X-Company-ID")
		mu.Lock()
		defer mu.Unlock()
		out, err := execute(req)
		if err != nil {
			out.Error = err.Error()
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}
func serveLab() {
	if os.Getenv("SIAT_HOMOLOGATION_LIVE") != "1" {
		fmt.Fprintln(os.Stderr, "requiere SIAT_HOMOLOGATION_LIVE=1")
		os.Exit(1)
	}
	baseURL := strings.TrimRight(os.Getenv("CAFC_LAB_API_URL"), "/")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8081"
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		fmt.Fprintln(os.Stderr, "CAFC_LAB_API_URL debe apuntar a la API HTTP local")
		os.Exit(1)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:8099")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Laboratorio Postman: http://127.0.0.1:8099; API:", baseURL)
	fmt.Println("Use RUN_MODE=web en la API y detenga los workers de recuperación durante la prueba manual.")
	server := &http.Server{Handler: labHandler(baseURL, run), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 9 * time.Minute, IdleTimeout: 30 * time.Second}
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
