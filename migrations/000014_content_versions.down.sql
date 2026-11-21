DROP TABLE lmsapp.standard_acknowledgments;
DROP TABLE lmsapp.collection_versions;
ALTER TABLE lmsapp.layouts DROP COLUMN published_version;
ALTER TABLE lmsapp.courses DROP COLUMN previous_version_id,DROP COLUMN published_by,DROP COLUMN family_id,DROP COLUMN version,DROP COLUMN published_at,DROP COLUMN version_notes;
