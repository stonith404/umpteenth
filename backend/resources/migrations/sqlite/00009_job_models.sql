-- +goose Up

-- A job can pick its own model for each role, and each model's reasoning effort level goes with it
-- No level leaves it to the workspace's default for the role, or to the provider on a model of the job's own
ALTER TABLE jobs ADD COLUMN effort TEXT;
ALTER TABLE jobs ADD COLUMN utility_model_id TEXT REFERENCES models(id) ON DELETE SET NULL;
ALTER TABLE jobs ADD COLUMN utility_effort TEXT;
ALTER TABLE jobs ADD COLUMN reflection_model_id TEXT REFERENCES models(id) ON DELETE SET NULL;
ALTER TABLE jobs ADD COLUMN reflection_effort TEXT;

-- +goose Down

ALTER TABLE jobs DROP COLUMN reflection_effort;
ALTER TABLE jobs DROP COLUMN reflection_model_id;
ALTER TABLE jobs DROP COLUMN utility_effort;
ALTER TABLE jobs DROP COLUMN utility_model_id;
ALTER TABLE jobs DROP COLUMN effort;
