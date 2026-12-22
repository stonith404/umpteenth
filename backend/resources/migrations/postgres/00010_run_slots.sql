-- +goose Up

-- While runs.max_concurrent_per_owner is set, a run that may start is 'waiting' until its workspace's owner has a free slot, and 'granted' once it was handed to the task pool
-- It stays empty while the run waits for its own job, and on instances without that limit
ALTER TABLE runs ADD COLUMN slot_state TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE runs DROP COLUMN slot_state;
