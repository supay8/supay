CREATE UNIQUE INDEX uq_api_keys_tenant_id ON api_keys(tenant_id,id);
CREATE TABLE api_requests (
 id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
 api_key_id uuid NOT NULL,
 request_id varchar(128) NOT NULL,
 method varchar(16) NOT NULL,
 route varchar(256) NOT NULL,
 status integer NOT NULL CHECK(status BETWEEN 100 AND 599),
 duration_ms double precision NOT NULL CHECK(duration_ms >= 0),
 response_bytes bigint NOT NULL CHECK(response_bytes >= 0),
 resource_type varchar(32) NOT NULL DEFAULT '',
 resource_id uuid,
 requested_at timestamptz NOT NULL,
 FOREIGN KEY (tenant_id,api_key_id) REFERENCES api_keys(tenant_id,id) ON DELETE RESTRICT
);
CREATE INDEX idx_api_requests_tenant_time ON api_requests(tenant_id,requested_at DESC,id DESC);
CREATE INDEX idx_api_requests_key_time ON api_requests(tenant_id,api_key_id,requested_at DESC,id DESC);
CREATE INDEX idx_api_requests_request_id ON api_requests(tenant_id,request_id);
