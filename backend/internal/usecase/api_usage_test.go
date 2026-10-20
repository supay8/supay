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
