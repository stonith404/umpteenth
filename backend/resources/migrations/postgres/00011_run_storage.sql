-- +goose Up

-- How many bytes the files and events of a finished run take up, measured only while runs.max_storage_mb_per_owner is set
ALTER TABLE runs ADD COLUMN stored_bytes BIGINT NOT NULL DEFAULT 0;
-- Every trigger adds these up, while pruned runs, which stay forever, are left out
CREATE INDEX runs_ws_stored ON runs (workspace_id, stored_bytes) WHERE stored_bytes > 0;

-- +goose Down

DROP INDEX runs_ws_stored;
ALTER TABLE runs DROP COLUMN stored_bytes;
