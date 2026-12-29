# Notices and Messages

**English** | [中文](../../zh/docs/feature.md)

> This article is excerpted from the feature manual of the `dragzer/system` docs site; in-site links starting with `/` (such as `/plugin/communication`) refer to <https://github.com/dragzer/system/tree/main/docs/developer>.

Notices and announcements (the `notice` plugin) together with in-app messages (the shared core WebSocket Hub) provide tenant-internal notification capabilities. There are two layers:

- **Announcement (Notice)**: stored in `sys_notice`, authored, published, scheduled or revoked by administrators; the user side has a "My Announcements" list and read receipts (`sys_notice_read`).
- **Inbox Notification / My Messages**: stored in `sys_notification`, shown in the top bell dropdown and the "My Messages" center (`/messages/mine`), supporting unread counts, mark-one-read, mark-all-read and real-time WebSocket push.

## 1. Plugin enable/disable prerequisites

`notice` is a plugin with `Order = 100` and `DependsOn = ["system"]`, **disabled by default** (off at factory settings).

1. Log in as a platform super-admin and go to "Platform Administration → Plugin Management" (`/platform/plugins`).
2. Find `notice` and click "Install / Enable". Enabling runs the plugin's single migration `plugins/notice/migrations/001_init.sql`, creating the three notice/inbox tables and their menu, job and config seeds, claims `plugin_id` for the legacy menu `system_notice` and the scheduled job `notice.publish_due`, and syncs menus and button permissions.
3. Once enabled, "Notices" (`/settings/notices`, component `/system/notice/index`) appears under "Tenant Center" in the sidebar.
4. **Effect of disabling the plugin**: all `notice` plugin routes such as `/api/system/notices` and `/api/system/my-notifications` return **404** (byte-for-byte identical to non-existent routes), and the menu is removed from the sidebar; the background due-announcement publish loop stops delivering (it ticks every 30 seconds and checks the plugin-enabled snapshot), while **all published table data is retained**.

:::note Why aren't notice's three tables dropped on uninstall?
`sys_notice`, `sys_notice_read` and `sys_notification` are now created by `plugins/notice/migrations/001_init.sql` and owned by the `notice` plugin. The core baseline `001_system_init.sql` keeps only the `dragz_*` guard functions so core paths degrade to no-ops when the plugin is absent; core infrastructure such as WebSocket reaches these tables only through those guards. Therefore:
- `plugins/notice/migrations/001_init.sql` idempotently creates the three tables with their indexes, constraints, RLS policies and triggers, seeds `notice.revokeWindowMinutes`, the `system_notice` menu and its role grant, and the `notice.publish_due` job, and ensures the `sys_scheduled_job.plugin_id` column and index exist; legacy rows with `plugin_id = ''` are adopted with `UPDATE`.
- `notice`'s `Meta.DropTables` is **intentionally empty**; uninstalling the plugin never drops these tables or destroys published notices and inbox history (this differs from the legacy old README — the source code is authoritative).
:::

## 2. Announcement types, audiences and field rules

### 2.1 Announcement type (`noticeType`)

`normalizeNoticeType` accepts only two canonical values (`announcement` and its alias `notice` both normalize to `announcement`):

| Value | Meaning | Audience rule |
| --- | --- | --- |
| `announcement` | Announcement (broadcast to everyone) | **Mandatory all-user broadcast**: `targetType` is forced to `"all"` and `targetIDs` is cleared to `[]` |
| `notification` | Targeted notification | Supports specifying recipients; default `targetType` is `"all"` |

### 2.2 Audience type (`targetType`) and validation

Strict audience validation runs only when `noticeType == "notification"` and `targetType != "all"`:

- Valid values: `"user"` (by user ID), `"department"` (by department ID), `"role"` (by role ID).
- `targetIDs` must be a valid non-empty JSON array such as `[1,2,3]` with integer elements greater than 0; empty arrays, `null`, or invalid JSON return `400 / 40001` (`errors.notice_targets_required`).
- The backend calls `ValidateNoticeTargets` to verify each target actually exists and is valid in the current tenant — preventing API callers from bypassing the frontend selector and saving stale audiences (failure returns `errors.notice_targets_invalid`).
- Invalid `targetType` returns `errors.notice_scope_invalid`; invalid `noticeType` fails field validation.

### 2.3 Content and length limits

- Title `title` must be non-empty and at most **255** characters.
- Rich-text body `content` must be non-empty, with a server-side hard cap of **`maxRichTextContentBytes = 1 MiB` (1,048,576 bytes)**. The frontend rich-text editor (Tiptap + DOMPurify sanitization) has its own input constraints, but direct API calls are likewise protected by this 1 MiB hard limit.
- A dedicated audience-selector endpoint `GET /api/system/notice-targets` returns only IDs and labels under the `system:notice:targets` permission, so announcement administrators can pick recipients without holding sensitive permissions such as "User Management" or "Department Management".

### 2.4 Revoke window configuration

`notice.revokeWindowMinutes` controls the window after publishing during which an announcement may be revoked:

- Default `5` minutes, allowed range `0` to `525600` (minutes in a year); `0` means **no time limit**.
- Measured from publish time; revoking after the window is rejected.
- This is a `tenant_overridable = true` setting: tenant admins can change their tenant's window under "Tenant Center → Tenant Settings"; syncing is managed by the `notice` plugin's `Meta.TenantSettings`, showing/hiding with plugin enable/disable.

## 3. Scheduled publishing and background jobs

- Announcements can be saved as drafts with a scheduled publish time, or published immediately.
- Automatic publishing of due announcements has two execution paths:
  1. **In-plugin Dispatcher**: the `notice` plugin's `Start` launches a 30-second periodic loop when `ctx.WS != nil`, delivering according to the enabled state.
  2. **Scheduled job handler**: `jobs-runner` includes the built-in handler `notice.publish_due` (seed job "Auto-publish due announcements", ID `7`, Cron `* * * * *` every minute) — it likewise checks whether `notice` is enabled in `sys_plugin` before running, skipping otherwise.

This ensures due announcements are published reliably via the minute-level scheduler even when WebSocket is off or after a restart.

## 4. Endpoint inventory

### 4.1 Admin announcement endpoints (mounted under the `system_notice` page)

| Operation | Method | Path | Permission code |
| --- | --- | --- | --- |
| Paginated announcement list | GET | `/api/system/notices` | `system:notice:query` |
| Audience dropdown candidates | GET | `/api/system/notice-targets` | `system:notice:targets` |
| Announcement detail | GET | `/api/system/notices/:id` | `system:notice:detail` |
| Create announcement | POST | `/api/system/notices` | `system:notice:manage` |
| Update announcement | PUT | `/api/system/notices/:id` | `system:notice:update` |
| Publish announcement | POST | `/api/system/notices/:id/publish` | `system:notice:publish` (audit action `publish`) |
| Revoke announcement | POST | `/api/system/notices/:id/revoke` | `system:notice:revoke` (audit action `revoke`) |
| Delete announcement | DELETE | `/api/system/notices/:id` | `system:notice:delete` |
| Send test inbox notification | POST | `/api/system/notifications/test` | `system:notification:test` (button "Send Test Notification", audit module `system.notice` / action `execute`) |

### 4.2 User-side endpoints (any logged-in user, no permission code required)

Once the plugin is enabled, any authenticated user can access the following endpoints:

| Function | Method | Path |
| --- | --- | --- |
| My announcements list | GET | `/api/system/my-notices` |
| My announcement detail | GET | `/api/system/my-notices/:id` |
| Mark announcement as read | POST | `/api/system/my-notices/:id/read` |
| My inbox messages list | GET | `/api/system/my-notifications` |
| Mark all as read | POST | `/api/system/my-notifications/read-all` |
| Mark one as read | POST | `/api/system/my-notifications/:id/read` |

### 4.3 WebSocket real-time channel (provided by core)

- Connection URL: `GET /api/ws?token=<AccessToken>` (route declared `Public: true` because browser WebSocket handshakes cannot set a custom `Authorization` header; `wsHandler` parses and validates the `?token=` parameter itself).
- The WebSocket Hub belongs to the core shared transport layer (`ctx.WS`) and does not disappear when the `notice` plugin is uninstalled; the plugin's frontend widget `notification` decides whether to mount the bell and open a session based on the enabled list from `GET /api/auth/plugins`.
- The frontend `PluginUI` `onSessionStart` / `onSessionStop` hooks automatically establish or close sessions when the plugin is enabled/disabled; see [Plugin frontend extension mechanism](/admin/plugin-ui).

## 5. Data tables

| Table | Ownership | Description |
| --- | --- | --- |
| `sys_notice` | Core baseline | Main announcement table (title, type, content, audience JSON, priority, publish/revoke status and timestamps) |
| `sys_notice_read` | Core baseline | User read receipts |
| `sys_notification` | Core baseline | User inbox notification records (read flag, etc.) |
