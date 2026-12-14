DROP TRIGGER sync_collection_version_media ON lmsapp.collection_versions;
DROP FUNCTION lmsapp.sync_collection_version_media();
DROP FUNCTION lmsapp.collection_snapshot_media_ids(jsonb);
DROP TABLE lmsapp.collection_version_media;
DROP FUNCTION lmsapp.collection_draft_snapshot(uuid,uuid);
DROP TRIGGER queue_media_cleanup ON lmsapp.media_assets;
DROP FUNCTION lmsapp.queue_media_cleanup();
DROP TABLE lmsapp.media_cleanup_jobs;
