-- +goose Up
-- AI access becomes per account and per feature, on unless an admin turns it off.
-- ai_search_enabled stays the master flag (any feature allowed) so indexing queries still work.
ALTER TABLE "user" ALTER COLUMN ai_search_enabled SET DEFAULT true;
ALTER TABLE "user" ADD COLUMN ai_denied text[] NOT NULL DEFAULT '{}'
  CHECK (ai_denied <@ ARRAY['search','people','devices','trips']);

-- Installs that used AI keep what they had: the old server-wide "off" switches become
-- per-account denials on existing accounts.
UPDATE "user" SET ai_denied =
    CASE WHEN s.desired->>'search_enabled'='false' THEN ARRAY['search'] ELSE '{}' END
 || CASE WHEN s.desired->>'people_enabled'='true' THEN '{}' ELSE ARRAY['people'] END
 || CASE WHEN s.desired->>'smart_tag_enabled'='true' THEN '{}' ELSE ARRAY['devices','trips'] END
FROM ai_control_state s WHERE s.name='global' AND (
    s.desired->>'ai_initialized'='true' OR s.desired->>'enabled'='true'
    OR s.desired->>'loaded_profile_id' IS NOT NULL OR s.desired->>'search_profile_id' IS NOT NULL);
UPDATE smart_preference p SET enabled=false, devices_enabled=false, trips_enabled=false
FROM "user" u WHERE u.user_id=p.user_id AND 'devices'=ANY(u.ai_denied);

-- Installs that never turned AI on have no deliberate opt-outs: switch everyone on.
UPDATE "user" SET ai_search_enabled=true WHERE NOT EXISTS (
  SELECT 1 FROM ai_control_state s WHERE s.name='global' AND (
    s.desired->>'ai_initialized'='true' OR s.desired->>'enabled'='true'
    OR s.desired->>'loaded_profile_id' IS NOT NULL OR s.desired->>'search_profile_id' IS NOT NULL));

UPDATE ai_control_state SET desired=desired-'search_enabled'-'new_user_default'-'smart_tag_enabled'-'people_enabled'
WHERE name='global';
-- +goose Down
ALTER TABLE "user" DROP COLUMN ai_denied;
ALTER TABLE "user" ALTER COLUMN ai_search_enabled SET DEFAULT false;
