ALTER TRIGGER trg_organizations_updated_at ON lmsapp.organizations RENAME TO trg_restaurants_updated_at;

DO $$
DECLARE item record;
BEGIN
    FOR item IN
        SELECT con.conname, cls.relname AS table_name
        FROM pg_constraint con
        JOIN pg_class cls ON cls.oid = con.conrelid
        JOIN pg_namespace ns ON ns.oid = cls.relnamespace
        WHERE ns.nspname = 'lmsapp' AND con.conname LIKE '%organization%'
          AND cls.relname <> 'organization_settings'
    LOOP
        EXECUTE format('ALTER TABLE lmsapp.%I RENAME CONSTRAINT %I TO %I', item.table_name, item.conname, replace(item.conname, 'organization', 'restaurant'));
    END LOOP;
    FOR item IN
        SELECT indexname FROM pg_indexes
        WHERE schemaname = 'lmsapp' AND indexname LIKE '%organization%'
          AND tablename <> 'organization_settings'
          AND indexname <> 'uq_course_assignments_course_organization_active'
    LOOP
        EXECUTE format('ALTER INDEX lmsapp.%I RENAME TO %I', item.indexname, replace(item.indexname, 'organization', 'restaurant'));
    END LOOP;
END $$;

DO $$
DECLARE item record;
BEGIN
    FOR item IN
        SELECT table_name FROM information_schema.columns
        WHERE table_schema = 'lmsapp' AND column_name = 'organization_id'
          AND table_name <> 'organization_settings'
    LOOP
        EXECUTE format('ALTER TABLE lmsapp.%I RENAME COLUMN organization_id TO restaurant_id', item.table_name);
    END LOOP;
END $$;

ALTER TABLE lmsapp.organizations RENAME TO restaurants;
