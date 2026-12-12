package usecase

import (
	"github.com/brandsrx/supay/internal/domain"
	"testing"
	"time"
)

func TestAPIUsageFilterBoundsAndValidation(t *testing.T) {
	now := time.Date(2026, 10, 19, 22, 0, 0, 0, time.FixedZone("Bolivia", -4*3600))
	f, err := NormalizeAPIUsageFilter(domain.APIUsageFilter{Range: "7d", Method: " get ", Limit: 1000000}, now)
	if err != nil || f.Limit != 100 || f.Method != "GET" || !f.To.Equal(now) || f.To.Sub(f.From) != 7*24*time.Hour {
		t.Fatalf("filter=%+v err=%v", f, err)
	}
	for _, bad := range []domain.APIUsageFilter{{Range: "1y"}, {APIKeyID: "not-an-id"}, {Status: "500 OR true"}, {Method: "TRACE"}, {Offset: -1}} {
		if _, err := NormalizeAPIUsageFilter(bad, now); err == nil {
			t.Fatalf("invalid filter accepted: %+v", bad)
		}
	}
}

func TestAPIUsageCustomDateRange(t *testing.T) {
	location := time.FixedZone("America/La_Paz", -4*3600)
	now := time.Date(2026, 10, 19, 22, 0, 0, 0, location)
	from := time.Date(2026, 10, 10, 0, 0, 0, 0, location)
	to := time.Date(2026, 10, 13, 0, 0, 0, 0, location)

	f, err := NormalizeAPIUsageFilter(domain.APIUsageFilter{
		From: from, To: to, CustomRange: true,
	}, now)
	if err != nil || !f.From.Equal(from) || !f.To.Equal(to) || f.Range != "" {
		t.Fatalf("custom filter=%+v err=%v", f, err)
	}

	for _, invalid := range []domain.APIUsageFilter{
		{From: from, CustomRange: true},
		{From: to, To: from, CustomRange: true},
	} {
		if _, err := NormalizeAPIUsageFilter(invalid, now); err == nil {
			t.Fatalf("invalid custom filter accepted: %+v", invalid)
		}
	}

	for _, start := range []time.Time{
		now.Add(-80 * 24 * time.Hour),
		now.AddDate(-1, 0, 0),
	} {
		f, err := NormalizeAPIUsageFilter(domain.APIUsageFilter{
			From: start, To: now, CustomRange: true,
		}, now)
		if err != nil || !f.From.Equal(start) || !f.To.Equal(now.UTC()) {
			t.Fatalf("long custom filter=%+v err=%v", f, err)
		}
	}

	f, err = NormalizeAPIUsageFilter(domain.APIUsageFilter{
		From: now.Add(-time.Hour), To: now.Add(12 * time.Hour), CustomRange: true,
	}, now)
	if err != nil || !f.To.Equal(now.UTC()) {
		t.Fatalf("future end was not capped: filter=%+v err=%v", f, err)
	}
}
