-- +goose Up

-- Links are recreated with the instance admin who made them, since a link only works while its creator is still one
-- The links from before are dropped, as they expire within a day and nobody knows who made them
DROP TABLE sign_in_links;
CREATE TABLE sign_in_links (
  token_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL
);
CREATE INDEX sign_in_links_user ON sign_in_links (user_id);

-- +goose Down

ALTER TABLE sign_in_links DROP COLUMN created_by;
