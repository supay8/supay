ALTER TABLE invoices ADD COLUMN fiscal_request jsonb;
CREATE TABLE siat_recovery_tasks (
 tenant_id uuid NOT NULL,
 point_of_sale_id uuid NOT NULL,
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 locked_until timestamptz,
 owner text,
 attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
 last_error text NOT NULL DEFAULT '',
 PRIMARY KEY (tenant_id, point_of_sale_id),
 FOREIGN KEY (tenant_id, point_of_sale_id) REFERENCES points_of_sale(tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX idx_siat_recovery_due ON siat_recovery_tasks(next_attempt_at);
CREATE INDEX idx_invoices_uncertain_sending ON invoices(updated_at, point_of_sale_id)
 WHERE status = 'SENDING' AND cuf IS NOT NULL AND archivo <> '';

-- Recover the historical CUFD for existing local events when invoices prove it.
-- Events without that evidence remain visible for assisted reconciliation.
UPDATE contingency_events e SET cufd_id = (
 SELECT i.cufd_id FROM invoices i
 WHERE i.tenant_id=e.tenant_id AND i.contingency_event_id=e.id
 ORDER BY i.issue_date, i.id LIMIT 1
) WHERE e.cufd_id IS NULL AND EXISTS (
 SELECT 1 FROM invoices i WHERE i.tenant_id=e.tenant_id AND i.contingency_event_id=e.id
);
