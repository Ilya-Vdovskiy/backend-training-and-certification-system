-- Organization and platform owners exist before the organization has departments.
-- Existing references are preserved; operational staff still need a primary unit.
ALTER TABLE lmsapp.users ALTER COLUMN subdivision_id DROP NOT NULL;
ALTER TABLE lmsapp.users ADD CONSTRAINT users_operational_primary_subdivision
 CHECK (role NOT IN ('employee','admin') OR subdivision_id IS NOT NULL);
