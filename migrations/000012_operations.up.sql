CREATE TABLE lmsapp.organization_limits (
 organization_id UUID PRIMARY KEY REFERENCES lmsapp.organizations(id) ON DELETE CASCADE,
 plan_name VARCHAR(80) NOT NULL DEFAULT 'Пилот',
 max_users INTEGER NOT NULL DEFAULT 1000 CHECK(max_users BETWEEN 1 AND 100000),
 max_storage_bytes BIGINT NOT NULL DEFAULT 5368709120 CHECK(max_storage_bytes BETWEEN 1048576 AND 1099511627776),
 max_upload_bytes BIGINT NOT NULL DEFAULT 26214400 CHECK(max_upload_bytes BETWEEN 65536 AND 1073741824),
 service_until TIMESTAMPTZ,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 CHECK(max_upload_bytes<=max_storage_bytes)
);
INSERT INTO lmsapp.organization_limits(organization_id) SELECT id FROM lmsapp.organizations;
CREATE FUNCTION lmsapp.initialize_organization_limits() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN INSERT INTO lmsapp.organization_limits(organization_id) VALUES(NEW.id); RETURN NEW; END $$;
CREATE TRIGGER trg_initialize_organization_limits AFTER INSERT ON lmsapp.organizations FOR EACH ROW EXECUTE FUNCTION lmsapp.initialize_organization_limits();

-- The organization row is the common first lock for capacity changes. Checks
-- apply to imports, restores and direct SQL as well as individual API creation.
CREATE FUNCTION lmsapp.enforce_user_capacity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE capacity INTEGER; occupied BIGINT;
BEGIN
 IF NEW.role='super_admin' OR NEW.archived_at IS NOT NULL OR NEW.status='archived' THEN RETURN NEW; END IF;
 PERFORM 1 FROM lmsapp.organizations WHERE id=NEW.organization_id FOR UPDATE;
 SELECT max_users INTO capacity FROM lmsapp.organization_limits WHERE organization_id=NEW.organization_id;
 SELECT count(*) INTO occupied FROM lmsapp.users WHERE organization_id=NEW.organization_id AND role<>'super_admin' AND archived_at IS NULL AND status<>'archived' AND id<>NEW.id;
 IF occupied>=capacity THEN RAISE EXCEPTION 'organization user limit reached' USING ERRCODE='23514',CONSTRAINT='organization_users_quota'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER trg_enforce_user_capacity BEFORE INSERT OR UPDATE OF organization_id,role,status,archived_at ON lmsapp.users FOR EACH ROW EXECUTE FUNCTION lmsapp.enforce_user_capacity();

CREATE FUNCTION lmsapp.enforce_storage_capacity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE capacity BIGINT; single_file BIGINT; occupied BIGINT;
BEGIN
 PERFORM 1 FROM lmsapp.organizations WHERE id=NEW.organization_id FOR UPDATE;
 SELECT max_storage_bytes,max_upload_bytes INTO capacity,single_file FROM lmsapp.organization_limits WHERE organization_id=NEW.organization_id;
 SELECT COALESCE(sum(size_bytes),0) INTO occupied FROM lmsapp.media_assets WHERE organization_id=NEW.organization_id AND id<>NEW.id;
 IF COALESCE(NEW.size_bytes,0)>single_file OR occupied+COALESCE(NEW.size_bytes,0)>capacity THEN
  RAISE EXCEPTION 'organization storage limit reached' USING ERRCODE='23514',CONSTRAINT='organization_storage_quota';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER trg_enforce_storage_capacity BEFORE INSERT OR UPDATE OF organization_id,size_bytes ON lmsapp.media_assets FOR EACH ROW EXECUTE FUNCTION lmsapp.enforce_storage_capacity();

CREATE TABLE lmsapp.audit_events (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 organization_id UUID REFERENCES lmsapp.organizations(id) ON DELETE SET NULL,
 actor_id UUID NOT NULL,
 effective_user_id UUID NOT NULL,
 request_id UUID NOT NULL,
 event_type VARCHAR(16) NOT NULL CHECK(event_type IN('started','finished')),
 action VARCHAR(80) NOT NULL,
 method VARCHAR(8) NOT NULL,
 route VARCHAR(300) NOT NULL,
 status_code INTEGER CHECK(status_code BETWEEN 100 AND 599),
 changed_fields JSONB NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(changed_fields)='array'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_events_org_created ON lmsapp.audit_events(organization_id,created_at DESC,id);
CREATE INDEX idx_audit_events_actor_created ON lmsapp.audit_events(actor_id,created_at DESC);
CREATE FUNCTION lmsapp.keep_audit_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF current_setting('lmsapp.data_purge',true)='true' THEN
  IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
 END IF;
 RAISE EXCEPTION 'audit events are append-only' USING ERRCODE='42501';
END $$;
CREATE TRIGGER trg_audit_append_only BEFORE UPDATE OR DELETE ON lmsapp.audit_events FOR EACH ROW EXECUTE FUNCTION lmsapp.keep_audit_append_only();

CREATE TABLE lmsapp.organization_deletion_requests (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 organization_id UUID NOT NULL REFERENCES lmsapp.organizations(id) ON DELETE CASCADE,
 requested_by UUID NOT NULL,
 reason VARCHAR(1000) NOT NULL,
 requested_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 eligible_at TIMESTAMPTZ NOT NULL DEFAULT NOW()+interval '30 days',
 status VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK(status IN('pending','cancelled','completed')),
 decided_by UUID,
 decided_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_organization_pending_deletion ON lmsapp.organization_deletion_requests(organization_id) WHERE status='pending';

CREATE TABLE lmsapp.operations_alerts (
 fingerprint VARCHAR(100) PRIMARY KEY,
 status VARCHAR(16) NOT NULL CHECK(status IN('firing','resolved')),
 labels JSONB NOT NULL CHECK(jsonb_typeof(labels)='object'),
 annotations JSONB NOT NULL CHECK(jsonb_typeof(annotations)='object'),
 started_at TIMESTAMPTZ NOT NULL,
 ended_at TIMESTAMPTZ,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
