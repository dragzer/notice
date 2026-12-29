-- Notice plugin schema and legacy ownership adoption.
--
-- sys_notice / sys_notice_read / sys_notification used to be created by the core
-- baseline (migrations/001_system_init.sql). They are now owned by this plugin:
-- the baseline keeps only the dragz_* guard functions so core paths degrade to
-- no-ops when the plugin is not installed, and this migration creates the three
-- tables, their RLS/triggers/indexes, the plugin's menu and scheduled job, and
-- the revoke-window config.
--
-- Every statement is idempotent: freshly installed databases have none of these
-- objects, while upgraded databases may already have the tables (and their
-- columns/indexes) from the former core baseline or bootstrap repair.
--
-- Meta.DropTables stays empty deliberately: uninstalling the plugin must never
-- drop these tables or destroy published notices and inbox history.

-- ---------------------------------------------------------------------------
-- Scheduled jobs: ensure the core table has the column/index this plugin needs.
-- ---------------------------------------------------------------------------
ALTER TABLE sys_scheduled_job
  ADD COLUMN IF NOT EXISTS plugin_id VARCHAR(16) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_scheduled_job_plugin_id ON sys_scheduled_job (plugin_id);

-- ---------------------------------------------------------------------------
-- Tables
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS sys_notice (
  id BIGSERIAL,
  tenant_id BIGINT NOT NULL,
  title VARCHAR(255) NOT NULL,
  notice_type VARCHAR(32) NOT NULL DEFAULT 'notice',
  priority VARCHAR(16) NOT NULL DEFAULT 'normal',
  content TEXT NOT NULL,
  target_type VARCHAR(32) NOT NULL DEFAULT 'all',
  target_ids JSONB NULL,
  status VARCHAR(32) NOT NULL DEFAULT 'draft'
    CONSTRAINT ck_sys_notice_status CHECK (status IN ('draft', 'published', 'revoked')),
  is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
  publish_at TIMESTAMPTZ NULL,
  notified_at TIMESTAMPTZ NULL,
  published_by BIGINT NULL,
  revoked_at TIMESTAMPTZ NULL,
  revoked_by BIGINT NOT NULL DEFAULT 0,
  created_by BIGINT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by BIGINT NOT NULL DEFAULT 0,
  deleted_at TIMESTAMPTZ NULL,
  PRIMARY KEY (id),
  CONSTRAINT ck_sys_notice_target
    CHECK (notice_type <> 'notification' OR target_type <> 'all')
);

CREATE TABLE IF NOT EXISTS sys_notice_read (
  tenant_id BIGINT NOT NULL,
  notice_id BIGINT NOT NULL,
  user_id BIGINT NOT NULL,
  read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (notice_id, user_id)
);

CREATE TABLE IF NOT EXISTS sys_notification (
  id BIGSERIAL,
  tenant_id BIGINT NOT NULL,
  user_id BIGINT NOT NULL,
  channel VARCHAR(32) NOT NULL,
  title VARCHAR(255) NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  biz_type VARCHAR(64) NOT NULL DEFAULT '',
  biz_id VARCHAR(64) NOT NULL DEFAULT '',
  read_at TIMESTAMPTZ NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (id)
);

-- Columns added incrementally in older core baselines.
ALTER TABLE sys_notice
  ADD COLUMN IF NOT EXISTS notified_at TIMESTAMPTZ NULL,
  ADD COLUMN IF NOT EXISTS updated_by BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS revoked_by BIGINT NOT NULL DEFAULT 0;

ALTER TABLE sys_notification
  ADD COLUMN IF NOT EXISTS created_by BIGINT NOT NULL DEFAULT 0;

UPDATE sys_notice SET updated_by = created_by WHERE updated_by = 0 AND created_by > 0;

-- ---------------------------------------------------------------------------
-- Constraints and indexes
-- ---------------------------------------------------------------------------
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'ck_sys_notice_status' AND conrelid = 'public.sys_notice'::regclass
  ) THEN
    ALTER TABLE sys_notice ADD CONSTRAINT ck_sys_notice_status
      CHECK (status IN ('draft', 'published', 'revoked')) NOT VALID;
  END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uk_notice_tenant_id ON sys_notice (tenant_id, id);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'fk_notice_read_notice_tenant' AND conrelid = 'public.sys_notice_read'::regclass
  ) THEN
    ALTER TABLE sys_notice_read ADD CONSTRAINT fk_notice_read_notice_tenant
      FOREIGN KEY (tenant_id, notice_id) REFERENCES sys_notice (tenant_id, id) ON DELETE CASCADE;
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_notice_tenant_status
  ON sys_notice (tenant_id, status, publish_at);
CREATE INDEX IF NOT EXISTS idx_notice_status_publish
  ON sys_notice (status, publish_at);
CREATE INDEX IF NOT EXISTS idx_notice_due_notify
  ON sys_notice (publish_at)
  WHERE deleted_at IS NULL AND status = 'published' AND notified_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_notice_read_user
  ON sys_notice_read (user_id, read_at);
CREATE INDEX IF NOT EXISTS idx_notification_tenant_user
  ON sys_notification (tenant_id, user_id, created_at DESC);
DROP INDEX IF EXISTS idx_notification_user_created;

-- ---------------------------------------------------------------------------
-- Tenant isolation and audit triggers
-- ---------------------------------------------------------------------------
DROP TRIGGER IF EXISTS trg_fill_tenant_id ON sys_notice;
CREATE TRIGGER trg_fill_tenant_id BEFORE INSERT ON sys_notice
  FOR EACH ROW EXECUTE FUNCTION app_fill_tenant_id();
DROP TRIGGER IF EXISTS trg_fill_tenant_id ON sys_notice_read;
CREATE TRIGGER trg_fill_tenant_id BEFORE INSERT ON sys_notice_read
  FOR EACH ROW EXECUTE FUNCTION app_fill_tenant_id();
DROP TRIGGER IF EXISTS trg_fill_tenant_id ON sys_notification;
CREATE TRIGGER trg_fill_tenant_id BEFORE INSERT ON sys_notification
  FOR EACH ROW EXECUTE FUNCTION app_fill_tenant_id();

DROP TRIGGER IF EXISTS trg_touch_updated_at ON sys_notice;
CREATE TRIGGER trg_touch_updated_at BEFORE UPDATE ON sys_notice
  FOR EACH ROW EXECUTE FUNCTION app_touch_updated_at();

ALTER TABLE sys_notice ENABLE ROW LEVEL SECURITY;
ALTER TABLE sys_notice FORCE ROW LEVEL SECURITY;
ALTER TABLE sys_notice_read ENABLE ROW LEVEL SECURITY;
ALTER TABLE sys_notice_read FORCE ROW LEVEL SECURITY;
ALTER TABLE sys_notification ENABLE ROW LEVEL SECURITY;
ALTER TABLE sys_notification FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON sys_notice;
CREATE POLICY tenant_isolation ON sys_notice
  USING (app_rls_bypass() OR tenant_id = app_current_tenant_id())
  WITH CHECK (app_rls_bypass() OR tenant_id = app_current_tenant_id());
DROP POLICY IF EXISTS tenant_isolation ON sys_notice_read;
CREATE POLICY tenant_isolation ON sys_notice_read
  USING (app_rls_bypass() OR tenant_id = app_current_tenant_id())
  WITH CHECK (app_rls_bypass() OR tenant_id = app_current_tenant_id());
DROP POLICY IF EXISTS tenant_isolation ON sys_notification;
CREATE POLICY tenant_isolation ON sys_notification
  USING (app_rls_bypass() OR tenant_id = app_current_tenant_id())
  WITH CHECK (app_rls_bypass() OR tenant_id = app_current_tenant_id());

-- ---------------------------------------------------------------------------
-- Seeds: config, page menu + its super-admin grant, and the publish job.
-- Explicit column lists keep these inserts valid against both the old baseline
-- column order and the current schema.
-- ---------------------------------------------------------------------------
INSERT INTO sys_config
  (id, config_group, config_key, name, value_type, config_value, default_value,
   is_secret, is_readonly, effect_mode, remark, created_at, updated_at,
   created_by, updated_by, tenant_overridable, owner_plugin, plugin_meta)
VALUES
  (10, 'notice', 'notice.revokeWindowMinutes', 'config.label.notice_revokeWindowMinutes',
   'number', '5', '5', false, false, 'immediate', 'config.desc.notice_revokeWindowMinutes',
   NOW(), NOW(), 0, 0, true, 'notice', '{}'::jsonb)
ON CONFLICT DO NOTHING;

INSERT INTO sys_menu
  (id, parent_id, type, name, code, route_path, component, redirect, icon, sort,
   enabled, created_at, updated_at, deleted_at, plugin_id, managed, updated_by,
   created_by, visible)
VALUES
  (31, 20, 'page', '通知公告', 'system_notice', '/settings/notices',
   '/system/notice/index', '', 'lucide:megaphone', 25, true, NOW(), NOW(), NULL,
   'notice', false, 0, 0, true)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
VALUES (1, 1, 31)
ON CONFLICT (role_id, menu_id) DO NOTHING;

INSERT INTO sys_scheduled_job
  (id, name, handler, plugin_id, cron_expression, payload, timeout_seconds,
   max_retries, enabled, created_at, updated_at, created_by, updated_by)
VALUES
  (7, '自动发布到期公告', 'notice.publish_due', 'notice', '* * * * *', '{}'::jsonb,
   60, 1, true, NOW(), NOW(), 0, 0)
ON CONFLICT (id) DO NOTHING;

-- Hand legacy core-owned rows over to this plugin. On a fresh install the
-- inserts above already carry plugin_id = 'notice' and these updates are no-ops;
-- on an upgraded host the old baseline rows still have plugin_id = ''.
UPDATE sys_menu
SET plugin_id = 'notice', updated_at = NOW()
WHERE code = 'system_notice' AND plugin_id = '' AND deleted_at IS NULL;

UPDATE sys_scheduled_job
SET plugin_id = 'notice'
WHERE handler = 'notice.publish_due' AND plugin_id = '' AND deleted_at IS NULL;
