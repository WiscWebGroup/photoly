-- +goose Up
-- NULL distinguishes legacy metadata from a file inspected without a Live Photo ID.
ALTER TABLE photo_media ADD COLUMN content_identifier text;

-- +goose Down
ALTER TABLE photo_media DROP COLUMN content_identifier;
