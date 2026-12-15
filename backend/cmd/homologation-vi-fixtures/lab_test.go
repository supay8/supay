package main

import (
	"github.com/brandsrx/supay/internal/domain"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLabKeepsNoCAFCTestsAndPinsAuthority(t *testing.T) {
	for _, reason := range []int{5, 6, 7} {
		called := false
		h := labHandler("http://127.0.0.1:8081", func(req request) (result, error) {
			called = true
			if req.Reason != reason || req.Cafc != "" || req.CompanyID != "pilot" || req.AccessToken != "session" || req.BaseURL != "http://127.0.0.1:8081" {
				t.Fatalf("bad request: reason=%d", req.Reason)
			}
			return result{InvoiceIDs: []string{"offline-invoice"}}, nil
		})
		body := strings.NewReader(`{"action":"seed-local","reason":` + string(rune('0'+reason)) + `,"baseUrl":"https://untrusted.invalid","companyId":"other","accessToken":"other"}`)
		req := httptest.NewRequest("POST", "/fixtures", body)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer session")
		req.Header.Set("X-Company-ID", "pilot")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if !called || w.Code != 200 {
			t.Fatalf("no-CAFC case blocked: %d", w.Code)
		}
	}
}
func TestLabRejectsBrowserAndMissingAuthorization(t *testing.T) {
	for _, origin := range []string{"", "https://website.invalid"} {
		h := labHandler("http://127.0.0.1:8081", func(request) (result, error) { t.Fatal("unexpected execution"); return result{}, nil })
		req := httptest.NewRequest("POST", "/fixtures", strings.NewReader(`{"action":"seed-local"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 401 && w.Code != 403 {
			t.Fatalf("status=%d", w.Code)
		}
	}
}
func TestLocalWindowEndsBeforeRegistrationAndNeverOverlaps(t *testing.T) {
	now := time.Now()
	start, end, err := localEventWindow(now, now.Add(-time.Hour), now.Add(time.Hour), nil)
	if err != nil || end.Sub(start) != 2*time.Second || !end.Before(now) {
		t.Fatalf("invalid interval: %v", err)
	}
	if _, _, err := localEventWindow(now, now.Add(-time.Second), now.Add(time.Hour), nil); err == nil {
		t.Fatal("accepted outside CUFD")
	}
	if _, _, err := localEventWindow(now, now.Add(-time.Hour), now.Add(time.Hour), &domain.ContingencyEvent{EndDate: &end}); err == nil {
		t.Fatal("accepted overlap")
	}
}
