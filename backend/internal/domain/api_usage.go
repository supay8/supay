package domain

import "time"

// APIRequest contains operational metadata only: never credentials, bodies,
// query strings, taxpayer information, or client IP addresses.
type APIRequest struct {
	ID            string    `json:"id" gorm:"type:uuid;primaryKey"`
	CompanyID     string    `json:"-" gorm:"column:tenant_id"`
	APIKeyID      string    `json:"apiKeyId" gorm:"column:api_key_id"`
	KeyName       string    `json:"keyName" gorm:"->;-:migration"`
	KeyPrefix     string    `json:"keyPrefix" gorm:"->;-:migration"`
	RequestID     string    `json:"requestId"`
	Method        string    `json:"method"`
	Route         string    `json:"route"`
	Status        int       `json:"status"`
	DurationMS    float64   `json:"durationMs" gorm:"column:duration_ms"`
	ResponseBytes int64     `json:"responseBytes"`
	ResourceType  string    `json:"resourceType"`
	ResourceID    *string   `json:"resourceId" gorm:"type:uuid"`
	RequestedAt   time.Time `json:"requestedAt"`
}

func (APIRequest) TableName() string { return "api_requests" }

type APIUsageFilter struct {
	From, To                               time.Time
	CustomRange                            bool
	Range, APIKeyID, Status, Method, Query string
	Limit, Offset                          int
}
type APIUsageTotals struct {
	Requests      int64    `json:"requests"`
	Successes     int64    `json:"successes"`
	ClientErrors  int64    `json:"clientErrors"`
	ServerErrors  int64    `json:"serverErrors"`
	P50MS         *float64 `json:"p50Ms" gorm:"column:p50_ms"`
	P95MS         *float64 `json:"p95Ms" gorm:"column:p95_ms"`
	ResponseBytes int64    `json:"responseBytes"`
}
type APIUsageBucket struct {
	At           time.Time `json:"at"`
	Requests     int64     `json:"requests"`
	Errors       int64     `json:"errors"`
	Successes    int64     `json:"successes"`
	ClientErrors int64     `json:"clientErrors"`
	ServerErrors int64     `json:"serverErrors"`
	P50MS        *float64  `json:"p50Ms" gorm:"column:p50_ms"`
	P95MS        *float64  `json:"p95Ms" gorm:"column:p95_ms"`
}
type APIKeyUsage struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Active     bool       `json:"active"`
	Requests   int64      `json:"requests"`
	Errors     int64      `json:"errors"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}
type APIEndpointUsage struct {
	Method   string   `json:"method"`
	Route    string   `json:"route"`
	Requests int64    `json:"requests"`
	Errors   int64    `json:"errors"`
	P95MS    *float64 `json:"p95Ms" gorm:"column:p95_ms"`
}

// InvoiceStatusCount is a current company-wide snapshot, independent of API
// time/key filters. Fiscal acceptance is never inferred from an HTTP response.
type InvoiceStatusCount struct {
	Status InvoiceStatus `json:"status"`
	Count  int64         `json:"count"`
}

type APIUsageOverview struct {
	From            time.Time            `json:"from"`
	To              time.Time            `json:"to"`
	RecordedSince   *time.Time           `json:"recordedSince"`
	Totals          APIUsageTotals       `json:"totals"`
	Series          []APIUsageBucket     `json:"series"`
	Keys            []APIKeyUsage        `json:"keys"`
	Endpoints       []APIEndpointUsage   `json:"endpoints"`
	InvoiceStatuses []InvoiceStatusCount `json:"invoiceStatuses"`
}
