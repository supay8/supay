DROP INDEX IF EXISTS idx_invoices_uncertain_sending;
DROP TABLE siat_recovery_tasks;

ALTER TABLE invoices DROP COLUMN fiscal_request;
