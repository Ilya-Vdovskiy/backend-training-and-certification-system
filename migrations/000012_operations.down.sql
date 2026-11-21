DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM lmsapp.organization_deletion_requests WHERE status='pending') THEN
  RAISE EXCEPTION 'Resolve pending organization deletion requests before downgrade';
 END IF;
END $$;
DROP TABLE lmsapp.organization_deletion_requests;
DROP TABLE lmsapp.operations_alerts;
DROP TABLE lmsapp.audit_events;
DROP FUNCTION lmsapp.keep_audit_append_only();
DROP TRIGGER trg_enforce_storage_capacity ON lmsapp.media_assets;
DROP FUNCTION lmsapp.enforce_storage_capacity();
DROP TRIGGER trg_enforce_user_capacity ON lmsapp.users;
DROP FUNCTION lmsapp.enforce_user_capacity();
DROP TRIGGER trg_initialize_organization_limits ON lmsapp.organizations;
DROP FUNCTION lmsapp.initialize_organization_limits();
DROP TABLE lmsapp.organization_limits;
