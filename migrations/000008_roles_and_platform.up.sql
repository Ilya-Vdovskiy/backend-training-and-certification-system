-- Keep existing organization administrators as leaders and department managers as administrators.
ALTER TYPE lmsapp.user_role RENAME VALUE 'admin' TO 'owner';
ALTER TYPE lmsapp.user_role RENAME VALUE 'manager' TO 'admin';

-- Older installations may have multiple organization administrators. Preserve
-- every account, keeping the oldest leader and assigning the others to departments.
WITH ranked AS (
    SELECT id, row_number() OVER (PARTITION BY organization_id ORDER BY created_at, id) AS n
    FROM lmsapp.users WHERE role = 'owner' AND archived_at IS NULL
)
UPDATE lmsapp.users u SET role = 'admin' FROM ranked r WHERE u.id = r.id AND r.n > 1;
CREATE UNIQUE INDEX uq_organization_owner ON lmsapp.users (organization_id)
    WHERE role = 'owner' AND archived_at IS NULL;

CREATE TABLE lmsapp.admin_subdivisions (
    organization_id uuid NOT NULL REFERENCES lmsapp.organizations(id) ON DELETE CASCADE,
    user_id uuid NOT NULL,
    subdivision_id uuid NOT NULL,
    PRIMARY KEY (user_id, subdivision_id),
    FOREIGN KEY (user_id, organization_id) REFERENCES lmsapp.users(id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (subdivision_id, organization_id) REFERENCES lmsapp.subdivisions(id, organization_id) ON DELETE CASCADE
);
CREATE INDEX idx_admin_subdivisions_scope ON lmsapp.admin_subdivisions(organization_id, subdivision_id);
INSERT INTO lmsapp.admin_subdivisions(organization_id, user_id, subdivision_id)
    SELECT organization_id, id, subdivision_id FROM lmsapp.users WHERE role='admin' AND archived_at IS NULL;
ALTER TABLE lmsapp.users ADD COLUMN telegram varchar(255), ADD COLUMN whatsapp varchar(255), ADD COLUMN vk varchar(255);

CREATE TABLE lmsapp.platform_audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id uuid NOT NULL REFERENCES lmsapp.users(id),
    organization_id uuid NOT NULL REFERENCES lmsapp.organizations(id),
    target_user_id uuid REFERENCES lmsapp.users(id),
    action varchar(64) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_platform_audit_actor ON lmsapp.platform_audit_events(actor_id, created_at DESC);
