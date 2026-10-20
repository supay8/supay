CREATE TABLE sent_package_checks (
 id bigserial PRIMARY KEY,
 tenant_id uuid NOT NULL,
 sent_package_id uuid NOT NULL,
 checked_at timestamptz NOT NULL,
 siat_code integer NOT NULL,
 transaccion boolean NOT NULL,
 messages jsonb NOT NULL DEFAULT '[]',
 FOREIGN KEY (tenant_id, sent_package_id) REFERENCES sent_packages(tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX idx_batch_checks_history ON sent_package_checks(tenant_id, sent_package_id, checked_at DESC, id DESC);
CREATE TRIGGER trg_preserve_package_checks BEFORE UPDATE OR DELETE ON sent_package_checks
 FOR EACH ROW EXECUTE FUNCTION prevent_hard_delete();
