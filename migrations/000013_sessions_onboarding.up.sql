ALTER TABLE lmsapp.users ADD COLUMN security_revision bigint NOT NULL DEFAULT 1;
ALTER TABLE lmsapp.auth_details ADD COLUMN must_change_password boolean NOT NULL DEFAULT false;

CREATE TABLE lmsapp.user_sessions (
 id uuid PRIMARY KEY,
 user_id uuid NOT NULL REFERENCES lmsapp.users(id) ON DELETE CASCADE,
 token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash)=32),
 security_revision bigint NOT NULL,
 actor_session_id uuid REFERENCES lmsapp.user_sessions(id) ON DELETE CASCADE,
 device_label varchar(160) NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 last_seen_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz,
 CHECK(expires_at > created_at)
);
CREATE INDEX user_sessions_active ON lmsapp.user_sessions(user_id,expires_at) WHERE revoked_at IS NULL;
CREATE INDEX user_sessions_actor ON lmsapp.user_sessions(actor_session_id) WHERE actor_session_id IS NOT NULL;

CREATE FUNCTION lmsapp.bump_user_security_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (OLD.role,OLD.status,OLD.organization_id,OLD.subdivision_id,OLD.archived_at)
 IS DISTINCT FROM (NEW.role,NEW.status,NEW.organization_id,NEW.subdivision_id,NEW.archived_at) THEN
  NEW.security_revision := OLD.security_revision+1;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER users_security_revision BEFORE UPDATE ON lmsapp.users FOR EACH ROW EXECUTE FUNCTION lmsapp.bump_user_security_revision();
CREATE FUNCTION lmsapp.revoke_user_sessions() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.security_revision IS DISTINCT FROM NEW.security_revision THEN
  UPDATE lmsapp.user_sessions SET revoked_at=COALESCE(revoked_at,now()) WHERE user_id=NEW.id;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER users_revoke_sessions AFTER UPDATE ON lmsapp.users FOR EACH ROW EXECUTE FUNCTION lmsapp.revoke_user_sessions();
CREATE FUNCTION lmsapp.credentials_security_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE lmsapp.users SET security_revision=security_revision+1 WHERE id=OLD.user_id;
  RETURN OLD;
 END IF;
 IF (OLD.login,OLD.password_hash,OLD.must_change_password) IS DISTINCT FROM (NEW.login,NEW.password_hash,NEW.must_change_password) THEN
  UPDATE lmsapp.users SET security_revision=security_revision+1 WHERE id=NEW.user_id;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER credentials_security_revision AFTER UPDATE OR DELETE ON lmsapp.auth_details FOR EACH ROW EXECUTE FUNCTION lmsapp.credentials_security_revision();
CREATE FUNCTION lmsapp.scope_security_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE lmsapp.users SET security_revision=security_revision+1 WHERE id=OLD.user_id;
  RETURN OLD;
 END IF;
 IF TG_OP='UPDATE' AND OLD.user_id IS DISTINCT FROM NEW.user_id THEN
  UPDATE lmsapp.users SET security_revision=security_revision+1 WHERE id=OLD.user_id;
 END IF;
 UPDATE lmsapp.users SET security_revision=security_revision+1 WHERE id=NEW.user_id;
 RETURN NEW;
END $$;
CREATE TRIGGER scope_security_revision AFTER INSERT OR UPDATE OR DELETE ON lmsapp.admin_subdivisions FOR EACH ROW EXECUTE FUNCTION lmsapp.scope_security_revision();

CREATE TABLE lmsapp.user_invitations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 organization_id uuid NOT NULL REFERENCES lmsapp.organizations(id),
 user_id uuid NOT NULL REFERENCES lmsapp.users(id),
 created_by uuid NOT NULL REFERENCES lmsapp.users(id),
 user_revision bigint NOT NULL,
 token_hash bytea NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 accepted_at timestamptz,
 revoked_at timestamptz,
 CHECK(expires_at > created_at)
);
CREATE UNIQUE INDEX user_invitations_pending ON lmsapp.user_invitations(user_id) WHERE accepted_at IS NULL AND revoked_at IS NULL;
CREATE INDEX user_invitations_org ON lmsapp.user_invitations(organization_id,created_at DESC);
