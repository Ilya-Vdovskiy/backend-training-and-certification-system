CREATE FUNCTION lmsapp.collection_draft_snapshot(org uuid, collection uuid)
RETURNS jsonb LANGUAGE sql STABLE AS $$
    SELECT jsonb_build_object(
        'id', l.id, 'title', l.title, 'subtitle', l.subtitle,
        'subdivision_ids', COALESCE((
            SELECT jsonb_agg(s.subdivision_id ORDER BY s.subdivision_id)
            FROM lmsapp.layout_subdivisions s
            WHERE s.organization_id = l.organization_id AND s.layout_id = l.id
        ), '[]'::jsonb),
        'items', COALESCE((
            SELECT jsonb_agg(jsonb_build_object(
                'id', d.id, 'collection_id', d.layout_id, 'type', d.item_type,
                'name', d.name, 'description', d.description, 'instructions', d.cooking_method,
                'content', d.components, 'position', d.position
            ) ORDER BY d.position, d.id)
            FROM lmsapp.dishes d
            WHERE d.organization_id = l.organization_id AND d.layout_id = l.id
        ), '[]'::jsonb)
    )
    FROM lmsapp.layouts l WHERE l.organization_id = org AND l.id = collection;
$$;

-- A published course from an older demo fixture may not have a publication
-- timestamp even though it is already visible to learners.
UPDATE lmsapp.courses SET published_at = updated_at
WHERE status = 'published' AND published_at IS NULL;

CREATE TABLE lmsapp.collection_version_media (
    organization_id uuid NOT NULL,
    version_id uuid NOT NULL,
    media_asset_id uuid NOT NULL,
    PRIMARY KEY (organization_id, version_id, media_asset_id),
    FOREIGN KEY (version_id, organization_id)
        REFERENCES lmsapp.collection_versions (id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (media_asset_id, organization_id)
        REFERENCES lmsapp.media_assets (id, organization_id) ON DELETE RESTRICT
);
CREATE INDEX collection_version_media_asset
    ON lmsapp.collection_version_media (organization_id, media_asset_id);

CREATE FUNCTION lmsapp.collection_snapshot_media_ids(snapshot jsonb)
RETURNS TABLE (media_asset_id uuid) LANGUAGE sql STABLE AS $$
    WITH items AS (
        SELECT item->'content' AS content
        FROM jsonb_array_elements(CASE WHEN jsonb_typeof(snapshot->'items') = 'array'
            THEN snapshot->'items' ELSE '[]'::jsonb END) item
    ), raw_ids AS (
        SELECT content->>'media_asset_id' AS asset_id FROM items
        UNION ALL
        SELECT attachment->>'media_asset_id'
        FROM items
        CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(content->'attachments') = 'array'
            THEN content->'attachments' ELSE '[]'::jsonb END) attachment
    ), ids AS (
        SELECT CASE WHEN pg_input_is_valid(asset_id, 'uuid') THEN asset_id::uuid END AS id
        FROM raw_ids
    )
    SELECT DISTINCT id FROM ids WHERE id IS NOT NULL;
$$;

-- Retain historical snapshots containing assets that were already absent.
-- Backfill only assets belonging to the snapshot's organization.
INSERT INTO lmsapp.collection_version_media (organization_id, version_id, media_asset_id)
SELECT v.organization_id, v.id, m.id
FROM lmsapp.collection_versions v
CROSS JOIN LATERAL lmsapp.collection_snapshot_media_ids(v.snapshot) a
JOIN lmsapp.media_assets m ON m.id = a.media_asset_id AND m.organization_id = v.organization_id;

CREATE FUNCTION lmsapp.sync_collection_version_media() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        DELETE FROM lmsapp.collection_version_media
        WHERE organization_id = OLD.organization_id AND version_id = OLD.id;
    END IF;
    INSERT INTO lmsapp.collection_version_media (organization_id, version_id, media_asset_id)
    SELECT NEW.organization_id, NEW.id, a.media_asset_id
    FROM lmsapp.collection_snapshot_media_ids(NEW.snapshot) a;
    RETURN NEW;
END;
$$;

CREATE TRIGGER sync_collection_version_media
AFTER INSERT OR UPDATE OF snapshot ON lmsapp.collection_versions
FOR EACH ROW EXECUTE FUNCTION lmsapp.sync_collection_version_media();

CREATE TABLE lmsapp.media_cleanup_jobs (
    storage_key uuid PRIMARY KEY,
    next_attempt_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX media_cleanup_jobs_next_attempt ON lmsapp.media_cleanup_jobs (next_attempt_at, storage_key);

-- Retain a retryable record when metadata is removed, even if the API stops
-- before unlinking the file. The job deliberately outlives tenant purges.
CREATE FUNCTION lmsapp.queue_media_cleanup() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE key uuid;
BEGIN
    IF pg_input_is_valid(OLD.storage_key, 'uuid') THEN
        key := OLD.storage_key::uuid;
    END IF;
    IF key <> '00000000-0000-0000-0000-000000000000' AND key::text = OLD.storage_key THEN
        INSERT INTO lmsapp.media_cleanup_jobs (storage_key)
        VALUES (key) ON CONFLICT DO NOTHING;
    END IF;
    RETURN OLD;
END;
$$;
CREATE TRIGGER queue_media_cleanup
AFTER DELETE ON lmsapp.media_assets
FOR EACH ROW EXECUTE FUNCTION lmsapp.queue_media_cleanup();
