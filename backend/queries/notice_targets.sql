-- Audience-picker queries. They read the core tables (sys_user,
-- sys_department, sys_role) through the core-schema snapshot; the notice
-- audience picker is gated by the notice permission alone, so it deliberately
-- skips the admin user list's paging/data-scope and only offers enabled rows.

-- name: ListNoticeTargetUsers :many
-- Every account of the current tenant, for the notice audience picker. It is
-- deliberately not a page of the admin user list: a tenant with more users than
-- one page must still be able to pick any colleague, and the oldest account —
-- usually the tenant's super administrator — is the first to fall off the end
-- of a newest-first page. Data scope is not applied either: the picker is gated
-- by the notice permission alone, so an author with a narrow scope can still
-- address the whole tenant.
SELECT u.id, u.username, u.nickname
FROM sys_user u
LEFT JOIN sys_tenant_member m
  ON m.user_id = u.id AND m.tenant_id = sqlc.narg('tenant_id')::bigint AND m.enabled = TRUE
WHERE u.deleted_at IS NULL
  AND u.enabled = TRUE
  AND (sqlc.narg('tenant_id')::bigint IS NULL OR m.user_id IS NOT NULL)
  AND (sqlc.narg('keyword_pattern')::text IS NULL OR (
    u.username LIKE sqlc.narg('keyword_pattern')
    OR u.nickname LIKE sqlc.narg('keyword_pattern')
    OR u.mobile LIKE sqlc.narg('keyword_pattern')))
ORDER BY u.id;

-- name: ListDepartmentsFiltered :many
SELECT d.id, d.parent_id, d.ancestors, d.code, d.name, d.remark,
  d.leader_user_id, COALESCE(u.nickname, '') AS leader_name, d.sort, d.enabled, d.created_at
FROM sys_department d
LEFT JOIN sys_user u ON u.id = d.leader_user_id AND u.deleted_at IS NULL
WHERE d.deleted_at IS NULL
  AND (sqlc.narg('keyword_pattern')::text IS NULL OR (d.name LIKE sqlc.narg('keyword_pattern') OR d.code LIKE sqlc.narg('keyword_pattern')))
  AND (sqlc.narg('enabled')::boolean IS NULL OR d.enabled = sqlc.narg('enabled'))
ORDER BY d.ancestors, d.sort, d.id;

-- name: ListRolesFiltered :many
SELECT r.id, r.code, r.name, r.data_scope, r.sort,
  r.enabled, r.is_system, r.remark,
  (SELECT COUNT(*) FROM sys_user_role ur INNER JOIN sys_user u ON u.id = ur.user_id
   WHERE ur.role_id = r.id AND u.deleted_at IS NULL) AS user_count,
  r.created_at
FROM sys_role r
WHERE r.deleted_at IS NULL
  AND (sqlc.narg('keyword_pattern')::text IS NULL OR (r.name LIKE sqlc.narg('keyword_pattern') OR r.code LIKE sqlc.narg('keyword_pattern')))
  AND (sqlc.narg('enabled')::boolean IS NULL OR r.enabled = sqlc.narg('enabled'))
ORDER BY r.sort, r.id;
