-- A downgrade must not invent departments or silently change ownership records.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM lmsapp.users WHERE subdivision_id IS NULL) THEN
  RAISE EXCEPTION 'Assign primary subdivisions before downgrading owner nullability';
 END IF;
END $$;
ALTER TABLE lmsapp.users DROP CONSTRAINT users_operational_primary_subdivision;
ALTER TABLE lmsapp.users ALTER COLUMN subdivision_id SET NOT NULL;
