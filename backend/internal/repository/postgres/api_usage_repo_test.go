package postgres

import (
	"context"
	"encoding/json"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/google/uuid"
	"strings"
	"testing"
	"time"
)

func TestAPIUsageIsolatedByTenantAndKeyAndPreservesRevokedHistory(t *testing.T) {
	db := newTestDB(t)
	fixture := seedFixture(t, db)
	other := seedFixture(t, db)
	ctx := context.Background()
	repo := NewPostgresAPIUsageRepository(db)
	keys := NewPostgresApiKeyRepository(db)
	makeKey := func(company, name string) *domain.ApiKey {
		key := &domain.ApiKey{CompanyId: company, Name: name, KeyPrefix: "sup_test_" + name, KeyHash: uuid.NewString(), IsActive: true, Scopes: []string{"read", "write"}}
		if err := keys.Create(key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	key := makeKey(fixture.companyID, "primary")
	unused := makeKey(fixture.companyID, "unused")
	foreign := makeKey(other.companyID, "foreign")
	end := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	start := end.Add(-24 * time.Hour)
	for i, code := range []int{200, 201, 422, 500} {
		e := &domain.APIRequest{ID: uuid.NewString(), CompanyID: fixture.companyID, APIKeyID: key.ID, RequestID: "req-" + string(rune('a'+i)), Method: "POST", Route: "/v1/invoices/emit", Status: code, DurationMS: float64(10 + i*10), ResponseBytes: 100, RequestedAt: start.Add(time.Duration(i+1) * time.Hour)}
		if err := repo.RecordAPIRequest(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range []*domain.APIRequest{
		{ID: uuid.NewString(), CompanyID: other.companyID, APIKeyID: foreign.ID, RequestID: "FOREIGN", Method: "GET", Route: "/v1/pos", Status: 500, DurationMS: 9999, RequestedAt: start.Add(time.Hour)},
		{ID: uuid.NewString(), CompanyID: fixture.companyID, APIKeyID: key.ID, RequestID: "outside", Method: "GET", Route: "/v1/pos", Status: 200, RequestedAt: start.Add(-time.Second)},
	} {
		if err := repo.RecordAPIRequest(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := keys.Deactivate(key.ID, fixture.companyID); err != nil {
		t.Fatal(err)
	}
	for i, status := range []domain.InvoiceStatus{domain.InvoiceAccepted, domain.InvoiceRejected} {
		invoice := nuevaFacturaPendiente(fixture)
		invoice.InvoiceNumber = i + 1
		invoice.Status = status
		if err := NewPostgresInvoiceRepository(db).Create(invoice); err != nil {
			t.Fatal(err)
		}
	}
	foreignInvoice := nuevaFacturaPendiente(other)
	foreignInvoice.Status, foreignInvoice.EmissionType = domain.InvoiceOffline, "OFFLINE"
	if err := NewPostgresInvoiceRepository(db).Create(foreignInvoice); err != nil {
		t.Fatal(err)
	}
	f := domain.APIUsageFilter{From: start, To: end, Range: "24h", Limit: 2}
	got, err := repo.GetAPIUsage(ctx, fixture.companyID, f)
	if err != nil {
		t.Fatal(err)
	}
	if got.Totals.Requests != 4 || got.Totals.Successes != 2 || got.Totals.ClientErrors != 1 || got.Totals.ServerErrors != 1 || got.Totals.P95MS == nil || *got.Totals.P95MS != 38.5 || got.Totals.ResponseBytes != 400 || len(got.Keys) != 2 {
		t.Fatalf("overview=%+v", got)
	}
	if got.Keys[0].Active || got.Keys[0].Requests != 4 || got.Keys[1].ID != unused.ID || got.Keys[1].Requests != 0 {
		t.Fatalf("keys=%+v", got.Keys)
	}
	if len(got.Series) != 4 || !got.Series[0].At.Equal(start.Add(time.Hour)) || len(got.Endpoints) != 1 {
		t.Fatalf("series=%+v endpoints=%+v", got.Series, got.Endpoints)
	}
	if got.Series[0].P50MS == nil || *got.Series[0].P50MS != 10 || got.Series[0].P95MS == nil || *got.Series[0].P95MS != 10 || got.Series[0].Successes != 1 || got.Series[2].ClientErrors != 1 || got.Series[3].ServerErrors != 1 {
		t.Fatalf("incorrect latency/status buckets: %+v", got.Series)
	}
	if len(got.InvoiceStatuses) != 2 {
		t.Fatalf("fiscal snapshot leaked a tenant or omitted data: %+v", got.InvoiceStatuses)
	}
	for _, status := range got.InvoiceStatuses {
		if status.Count != 1 || status.Status == domain.InvoiceOffline {
			t.Fatalf("invalid invoice status count: %+v", status)
		}
	}
	items, total, err := repo.ListAPIRequests(ctx, fixture.companyID, f)
	if err != nil || total != 4 || len(items) != 2 || items[0].Status != 500 || items[0].KeyName != "primary" {
		t.Fatalf("items=%+v total=%d err=%v", items, total, err)
	}
	f.Offset = 2
	items, total, err = repo.ListAPIRequests(ctx, fixture.companyID, f)
	if err != nil || total != 4 || len(items) != 2 || items[0].Status != 201 {
		t.Fatalf("page=%+v total=%d err=%v", items, total, err)
	}
	f.Offset = 0
	f.Status = "4xx"
	f.Query = "invoices"
	items, total, err = repo.ListAPIRequests(ctx, fixture.companyID, f)
	if err != nil || total != 1 || len(items) != 1 || items[0].Status != 422 {
		t.Fatalf("filtered=%+v total=%d err=%v", items, total, err)
	}
	f.APIKeyID = foreign.ID
	got, err = repo.GetAPIUsage(ctx, fixture.companyID, f)
	if err != nil || got.Totals.Requests != 0 || got.Totals.P95MS != nil || len(got.Keys) != 0 {
		t.Fatalf("foreign data visible: %+v %v", got, err)
	}
	// API filters never redefine the all-company fiscal snapshot.
	if len(got.InvoiceStatuses) != 2 {
		t.Fatalf("API key filter changed fiscal snapshot: %+v", got.InvoiceStatuses)
	}
	// Multiple samples in one bucket must be aggregated, not averaged percentiles.
	second := &domain.APIRequest{ID: uuid.NewString(), CompanyID: fixture.companyID, APIKeyID: key.ID, RequestID: "same-hour", Method: "POST", Route: "/v1/invoices/emit", Status: 200, DurationMS: 90, RequestedAt: start.Add(time.Hour + time.Minute)}
	if err := repo.RecordAPIRequest(ctx, second); err != nil {
		t.Fatal(err)
	}
	f.APIKeyID = key.ID
	combined, err := repo.GetAPIUsage(ctx, fixture.companyID, f)
	if err != nil || combined.Series[0].Requests != 2 || *combined.Series[0].P50MS != 50 || *combined.Series[0].P95MS != 86 {
		t.Fatalf("bucket percentiles: %+v, %v", combined, err)
	}
	bad := &domain.APIRequest{ID: uuid.NewString(), CompanyID: fixture.companyID, APIKeyID: foreign.ID, Method: "GET", Route: "/v1/pos", Status: 200, RequestedAt: start}
	if err := repo.RecordAPIRequest(ctx, bad); err == nil {
		t.Fatal("database accepted a foreign tenant key")
	}
	encoded, _ := json.Marshal(items)
	if strings.Contains(string(encoded), "key_hash") || strings.Contains(string(encoded), "KeyHash") {
		t.Fatal("key hash exposed")
	}
}
