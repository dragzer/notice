-- Adopt the legacy notice publish job and make sure the plugin_id column it
-- relies on exists.
--
-- Scheduled jobs declared by a plugin carry its ID so the runner and admin API
-- can filter on "current binary has this plugin compiled and enabled" without
-- parsing the handler string. Core jobs keep the empty default.
--
-- The core baseline (migrations/001_system_init.sql) still seeds the notice
-- publish job with plugin_id = '', and the plugin job seed keeps an existing
-- row untouched. Ownership transfer therefore happens here on enable. The
-- statements are idempotent: upgraded hosts may already have the column,
-- index and stamped row from the former core migration.
ALTER TABLE sys_scheduled_job
  ADD COLUMN IF NOT EXISTS plugin_id VARCHAR(16) NOT NULL DEFAULT '';

UPDATE sys_scheduled_job
SET plugin_id = 'notice'
WHERE handler = 'notice.publish_due' AND plugin_id = '' AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_scheduled_job_plugin_id ON sys_scheduled_job (plugin_id);
