-- A course UUID identifies one immutable published version. Existing UUIDs and history remain intact.
ALTER TABLE lmsapp.courses ADD COLUMN family_id uuid, ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK(version>0), ADD COLUMN previous_version_id uuid, ADD COLUMN published_at timestamptz, ADD COLUMN published_by uuid, ADD COLUMN version_notes text NOT NULL DEFAULT '';
UPDATE lmsapp.courses SET family_id=id,published_at=CASE WHEN status='published' THEN updated_at END;
ALTER TABLE lmsapp.courses ALTER COLUMN family_id SET NOT NULL, ALTER COLUMN family_id SET DEFAULT gen_random_uuid(), ADD CONSTRAINT courses_family_version_unique UNIQUE(organization_id,family_id,version), ADD CONSTRAINT courses_previous_version_fk FOREIGN KEY(previous_version_id,organization_id) REFERENCES lmsapp.courses(id,organization_id) ON DELETE RESTRICT, ADD CONSTRAINT courses_published_by_fk FOREIGN KEY(published_by,organization_id) REFERENCES lmsapp.users(id,organization_id) ON DELETE RESTRICT;
CREATE INDEX courses_family_history ON lmsapp.courses(organization_id,family_id,version DESC);

-- layouts/dishes are editable drafts. Employees read only immutable collection_versions snapshots.
ALTER TABLE lmsapp.layouts ADD COLUMN published_version integer NOT NULL DEFAULT 0 CHECK(published_version>=0);
CREATE TABLE lmsapp.collection_versions(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 organization_id uuid NOT NULL,
 collection_id uuid NOT NULL,
 version integer NOT NULL CHECK(version>0),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 published_at timestamptz NOT NULL DEFAULT now(),
 published_by uuid,
 notes text NOT NULL DEFAULT '',
 UNIQUE(id,organization_id), UNIQUE(organization_id,collection_id,version),
 FOREIGN KEY(collection_id,organization_id) REFERENCES lmsapp.layouts(id,organization_id) ON DELETE RESTRICT,
 FOREIGN KEY(published_by,organization_id) REFERENCES lmsapp.users(id,organization_id) ON DELETE RESTRICT
);
CREATE TABLE lmsapp.standard_acknowledgments(
 organization_id uuid NOT NULL,
 version_id uuid NOT NULL,
 user_id uuid NOT NULL,
 acknowledged_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,version_id,user_id),
 FOREIGN KEY(version_id,organization_id) REFERENCES lmsapp.collection_versions(id,organization_id) ON DELETE RESTRICT,
 FOREIGN KEY(user_id,organization_id) REFERENCES lmsapp.users(id,organization_id) ON DELETE RESTRICT
);
CREATE INDEX standard_acknowledgments_user ON lmsapp.standard_acknowledgments(organization_id,user_id,version_id);
INSERT INTO lmsapp.collection_versions(organization_id,collection_id,version,snapshot,notes)
SELECT l.organization_id,l.id,1,jsonb_build_object('id',l.id,'title',l.title,'subtitle',l.subtitle,'subdivision_ids',COALESCE((SELECT jsonb_agg(s.subdivision_id ORDER BY s.subdivision_id) FROM lmsapp.layout_subdivisions s WHERE s.organization_id=l.organization_id AND s.layout_id=l.id),'[]'::jsonb),'items',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',d.id,'collection_id',d.layout_id,'type',d.item_type,'name',d.name,'description',d.description,'instructions',d.cooking_method,'content',d.components,'position',d.position) ORDER BY d.position,d.id) FROM lmsapp.dishes d WHERE d.organization_id=l.organization_id AND d.layout_id=l.id),'[]'::jsonb)),'Initial published version migrated from existing collection'
FROM lmsapp.layouts l WHERE l.is_active AND l.archived_at IS NULL;
UPDATE lmsapp.layouts l SET published_version=1 WHERE EXISTS(SELECT 1 FROM lmsapp.collection_versions v WHERE v.organization_id=l.organization_id AND v.collection_id=l.id);
