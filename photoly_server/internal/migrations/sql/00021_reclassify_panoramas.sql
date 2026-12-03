-- +goose Up
-- Panorama rule now accepts 2.3:1 wide images; re-run classification.
UPDATE media_classification SET state='pending',attempts=0,next_attempt=now(),lease_token=NULL,error=NULL WHERE rule_version<3;

-- +goose Down
SELECT 1;
