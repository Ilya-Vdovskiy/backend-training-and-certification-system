DROP TABLE lmsapp.platform_audit_events;
ALTER TABLE lmsapp.users DROP COLUMN telegram, DROP COLUMN whatsapp, DROP COLUMN vk;
DROP TABLE lmsapp.admin_subdivisions;
DROP INDEX lmsapp.uq_organization_owner;
ALTER TYPE lmsapp.user_role RENAME VALUE 'admin' TO 'manager';
ALTER TYPE lmsapp.user_role RENAME VALUE 'owner' TO 'admin';
