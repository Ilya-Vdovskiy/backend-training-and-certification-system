-- Preserve existing data and foreign keys while adopting venue-neutral names.
ALTER TABLE lmsapp.restaurants RENAME TO organizations;

DO $$
DECLARE item record;
BEGIN
    FOR item IN
        SELECT table_name FROM information_schema.columns
        WHERE table_schema = 'lmsapp' AND column_name = 'restaurant_id'
    LOOP
        EXECUTE format('ALTER TABLE lmsapp.%I RENAME COLUMN restaurant_id TO organization_id', item.table_name);
    END LOOP;
END $$;

-- Keep database object names consistent with the renamed columns and table.
DO $$
DECLARE item record;
BEGIN
    FOR item IN
        SELECT schemaname, tablename, indexname FROM pg_indexes
        WHERE schemaname = 'lmsapp' AND indexname LIKE '%restaurant%'
    LOOP
        EXECUTE format('ALTER INDEX lmsapp.%I RENAME TO %I', item.indexname, replace(item.indexname, 'restaurant', 'organization'));
    END LOOP;
    FOR item IN
        SELECT con.conname, cls.relname AS table_name
        FROM pg_constraint con
        JOIN pg_class cls ON cls.oid = con.conrelid
        JOIN pg_namespace ns ON ns.oid = cls.relnamespace
        WHERE ns.nspname = 'lmsapp' AND con.conname LIKE '%restaurant%'
    LOOP
        EXECUTE format('ALTER TABLE lmsapp.%I RENAME CONSTRAINT %I TO %I', item.table_name, item.conname, replace(item.conname, 'restaurant', 'organization'));
    END LOOP;
END $$;

ALTER TRIGGER trg_restaurants_updated_at ON lmsapp.organizations RENAME TO trg_organizations_updated_at;
