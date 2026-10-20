package http

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The recorder runs with a bounded timeout after the application response. A
// telemetry failure must never turn a successful invoice into a failed request.
func serveAPIRequest(w http.ResponseWriter, r *http.Request, next http.Handler, company, keyID string, recorders []ports.APIUsageRecorder) {
	ctx := WithCompanyID(r.Context(), company)
	ctx = WithAPIKeyID(ctx, keyID)
	r = r.WithContext(ctx)
	if len(recorders) == 0 || recorders[0] == nil {
		next.ServeHTTP(w, r)
		return
	}
	started, ok := r.Context().Value(requestStartedKey).(time.Time)
	if !ok {
		started = time.Now()
	}
	ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
	completed := false
	defer func() {
		status := ww.Status()
		if !completed {
			status = 500
		} else if status == 0 {
			status = 200
		}
		route := "unmatched"
		if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
			route = rc.RoutePattern()
		}
		requestID := middleware.GetReqID(r.Context())
		if len(requestID) > 128 {
			requestID = requestID[:128]
		}
		entry := &domain.APIRequest{ID: uuid.NewString(), CompanyID: company, APIKeyID: keyID, RequestID: requestID, Method: r.Method, Route: route, Status: status, DurationMS: float64(time.Since(started).Microseconds()) / 1000, ResponseBytes: int64(ww.BytesWritten()), RequestedAt: started.UTC()}
		// Only UUIDs from known resource routes; never persist concrete paths.
		for _, resource := range []struct{ path, kind, param string }{{"/invoices/{id}", "invoice", "id"}, {"/pos/{id}", "pos", "id"}, {"/branches/{id}", "branch", "id"}} {
			if strings.Contains(route, resource.path) {
				id := chi.URLParam(r, resource.param)
				if _, err := uuid.Parse(id); err == nil {
					entry.ResourceType = resource.kind
					entry.ResourceID = &id
				}
				break
			}
		}
		if location, err := url.Parse(ww.Header().Get("Location")); err == nil && entry.ResourceID == nil {
			parts := strings.Split(strings.Trim(location.Path, "/"), "/")
			if len(parts) == 3 && parts[0] == "v1" {
				kind := map[string]string{"invoices": "invoice", "pos": "pos", "branches": "branch"}[parts[1]]
				if _, err := uuid.Parse(parts[2]); err == nil && kind != "" {
					id := parts[2]
					entry.ResourceID = &id
					entry.ResourceType = kind
				}
			}
		}
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 500*time.Millisecond)
		defer cancel()
		if err := recorders[0].RecordAPIRequest(writeCtx, entry); err != nil {
			slog.Error("API usage metadata could not be recorded", "request_id", requestID, "error", err)
		}
	}()
	next.ServeHTTP(ww, r)
	completed = true
}

func RequestIDHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", middleware.GetReqID(r.Context()))
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestStartedKey, time.Now())))
	})
}
