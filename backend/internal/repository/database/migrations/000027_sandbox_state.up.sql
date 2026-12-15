CREATE TABLE sandbox_records (
 tenant_id uuid NOT NULL REFERENCES tenants(id),
 kind text NOT NULL CHECK (kind IN ('document','package','bulk')),
 key text NOT NULL,
 data jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, kind, key)
);
CREATE FUNCTION require_sandbox_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM tenants WHERE id = NEW.tenant_id AND sandbox) THEN
  RAISE EXCEPTION 'simulation state requires a sandbox workspace' USING ERRCODE = '23000';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER trg_sandbox_record BEFORE INSERT OR UPDATE ON sandbox_records FOR EACH ROW EXECUTE FUNCTION require_sandbox_record();
