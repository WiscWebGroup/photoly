-- +goose Up
-- The user's own AI search switch, on until they turn it off. Admin permission still wins.
ALTER TABLE "user" ADD COLUMN ai_search_off boolean NOT NULL DEFAULT false;
-- +goose Down
ALTER TABLE "user" DROP COLUMN ai_search_off;
