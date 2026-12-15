package apiusage

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestFilterCustomDateRangeUsesBoliviaCalendarDays(t *testing.T) {
	location := time.FixedZone("America/La_Paz", -4*60*60)
	now := time.Now().In(location)
	fromDate := time.Date(now.Year(), now.Month(), now.Day()-3, 0, 0, 0, 0, location)
	toDate := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, location)
	request := httptest.NewRequest(
		"GET",
		"/api/usage?from="+fromDate.Format("2006-01-02")+"&to="+toDate.Format("2006-01-02"),
		nil,
	)
	filter, err := filter(request)
	wantTo := toDate.AddDate(0, 0, 1)
	if err != nil || !filter.CustomRange || !filter.From.Equal(fromDate) || !filter.To.Equal(wantTo) {
		t.Fatalf("filter=%+v err=%v", filter, err)
	}
}

func TestFilterRejectsIncompleteCustomDateRange(t *testing.T) {
	request := httptest.NewRequest("GET", "/api/usage?from=2026-10-10", nil)
	if _, err := filter(request); err == nil {
		t.Fatal("incomplete custom date range accepted")
	}
}
