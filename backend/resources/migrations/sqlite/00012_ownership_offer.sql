-- +goose Up

-- Set while the owner offers this member the ownership, since runs and limits count for the owner and nobody should get them without agreeing
ALTER TABLE workspace_members ADD COLUMN ownership_offered BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down

ALTER TABLE workspace_members DROP COLUMN ownership_offered;
