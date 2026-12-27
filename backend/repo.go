package notice

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/sqlc-dev/pqtype"

	"dragz-admin/backend/internal/app"
	"dragz-admin/backend/internal/pkg/ctxkey"
	"dragz-admin/backend/internal/store"
	storesqlc "dragz-admin/backend/plugins/notice/sqlc"
)

// Repository is the notice plugin's own persistence layer. Queries are
// generated into the plugin's sqlc package (queries/*.sql against the plugin
// migrations plus the read-only core-schema snapshot) and bound at call time
// through the host's frozen store.DBTX contract, so the request transaction and
// its RLS session variables apply exactly as they do for core repositories.
//
// The plugin owns announcements, their audience and the per-user inbox
// (sys_notice, sys_notice_read, sys_notification). Tables were seeded by the
// core baseline migration and stay there physically; core paths only touch them
// through dragz_* guards. The cross-core table reads the audience picker needs
// (sys_user, sys_department, sys_role) live in the plugin's own queries against
// the core-schema snapshot.
type Repository struct {
	app *app.Context
	db  *store.DB
}

func NewRepository(appCtx *app.Context, db *store.DB) *Repository {
	return &Repository{app: appCtx, db: db}
}

// noticeRepo returns the repository bound to the request's application pool.
func noticeRepo(appCtx *app.Context) *Repository {
	if appCtx == nil {
		return &Repository{}
	}
	return NewRepository(appCtx, appCtx.DB)
}

func (r *Repository) platformHandle() *store.DB {
	if r == nil {
		return nil
	}
	if r.app != nil && r.app.PlatformDB != nil {
		return r.app.PlatformDB
	}
	return r.db
}

func (r *Repository) q(ctx context.Context) *storesqlc.Queries {
	return storesqlc.New(store.DBTX(ctx, r.db))
}

// withSession runs fn on a transaction that carries the tenant session from ctx.
func (r *Repository) withSession(ctx context.Context, fn func(context.Context, *storesqlc.Queries) error) error {
	if r == nil || r.db == nil {
		return sql.ErrConnDone
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(ctx, storesqlc.New(tx.Tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// withPlatformInbox runs fn on the platform identity so a user's personal
// notifications are visible regardless of which tenant session is open.
// Invite notices are written into the invitee's existing memberships (or the
// invite tenant when they have none); listing must not be clipped by RLS.
func (r *Repository) withPlatformInbox(ctx context.Context, fn func(context.Context, *storesqlc.Queries) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	db := r.platformHandle()
	if db == nil {
		return store.ErrNotFound
	}
	ctx = ctxkey.WithRLSBypass(ctxkey.WithoutTx(ctx), true)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(ctx, storesqlc.New(tx.Tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Notices
// ---------------------------------------------------------------------------

// Notice is one announcement as the admin list shows it. Content is omitted from list responses.
type Notice struct {
	ID            uint64          `json:"id"`
	TenantID      uint64          `json:"tenantId,omitempty"`
	Title         string          `json:"title"`
	NoticeType    string          `json:"noticeType"`
	Priority      string          `json:"priority"`
	Content       string          `json:"content,omitempty"`
	TargetType    string          `json:"targetType"`
	TargetIDs     json.RawMessage `json:"targetIds"`
	Status        string          `json:"status"`
	IsPinned      bool            `json:"isPinned"`
	PublishAt     *time.Time      `json:"publishAt"`
	PublishedBy   *uint64         `json:"publishedBy"`
	PublisherName string          `json:"publisherName"`
	// PublisherAvatarFileID is resolved to a URL by the HTTP layer; it is only
	// JSON-encoded (as a relative content path) for realtime pushes.
	PublisherAvatarFileID uint64     `json:"-"`
	PublisherAvatar       string     `json:"publisherAvatar,omitempty"`
	NotifiedAt            *time.Time `json:"notifiedAt,omitempty"`
	RevokedAt             *time.Time `json:"revokedAt,omitempty"`
	RevokedBy             *uint64    `json:"revokedBy,omitempty"`
	RevokerName           string     `json:"revokerName,omitempty"`
	UpdatedBy             uint64     `json:"updatedBy,omitempty"`
	UpdaterName           string     `json:"updaterName,omitempty"`
	CreatedBy             uint64     `json:"createdBy"`
	CreatorName           string     `json:"creatorName"`
	Read                  bool       `json:"read"`
	ReadAt                *time.Time `json:"readAt,omitempty"`
	ReadCount             int64      `json:"readCount"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
}

// SaveNoticeInput is the payload shared by create and update.
type SaveNoticeInput struct {
	Title      string
	NoticeType string
	Priority   string
	Content    string
	TargetType string
	TargetIDs  json.RawMessage
	IsPinned   bool
	PublishAt  *time.Time
}

// ListNoticesInput carries the admin list filters. Empty strings and nil times
// are ignored.
type ListNoticesInput struct {
	Keyword     string
	Status      string
	NoticeType  string
	Priority    string
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	Page        int
	PageSize    int
}

// ListNotices returns one page of announcements plus the total count.
func (r *Repository) ListNotices(ctx context.Context, input ListNoticesInput) ([]Notice, int64, error) {
	page, pageSize := normalizePage(input.Page, input.PageSize)
	pattern := optionalPattern(input.Keyword)
	status := input.Status
	// "scheduled" is not a stored state: a future publish_at on a published
	// notice is what the UI calls scheduled. Keep the filter values mutually
	// exclusive so "published" means already visible to users.
	var scheduled sql.NullBool
	switch status {
	case "scheduled":
		status = ""
		scheduled = sql.NullBool{Bool: true, Valid: true}
	case store.NoticeStatusPublished:
		scheduled = sql.NullBool{Bool: false, Valid: true}
	}
	st := optionalString(status)
	noticeType := optionalString(input.NoticeType)
	priority := optionalString(input.Priority)
	createdFrom := nullTimeFromPtr(input.CreatedFrom)
	createdTo := nullTimeFromPtr(input.CreatedTo)
	q := r.q(ctx)
	total, err := q.CountNoticesFiltered(ctx, storesqlc.CountNoticesFilteredParams{
		KeywordPattern: pattern, Status: st, Scheduled: scheduled, NoticeType: noticeType,
		Priority: priority, CreatedFrom: createdFrom, CreatedTo: createdTo,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.ListNoticesFiltered(ctx, storesqlc.ListNoticesFilteredParams{
		Limit: int32(pageSize), Offset: int32((page - 1) * pageSize),
		KeywordPattern: pattern, Status: st, Scheduled: scheduled, NoticeType: noticeType,
		Priority: priority, CreatedFrom: createdFrom, CreatedTo: createdTo,
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]Notice, 0, len(rows))
	for _, row := range rows {
		items = append(items, Notice{
			ID: uint64(row.ID), Title: row.Title, NoticeType: row.NoticeType, Priority: row.Priority,
			TargetType: row.TargetType, TargetIDs: nullRawArray(row.TargetIds), Status: row.Status,
			IsPinned: row.IsPinned, PublishAt: nullTimePtr(row.PublishAt),
			PublishedBy: nullInt64Ptr(row.PublishedBy), CreatedBy: row.CreatedBy, CreatorName: row.CreatorName,
			PublisherName: row.PublisherName,
			ReadCount:     row.ReadCount, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
	}
	return items, total, nil
}

// NoticeDetail loads one announcement and whether the given reader has already read it.
func (r *Repository) NoticeDetail(ctx context.Context, noticeID, readerID uint64) (Notice, error) {
	row, err := r.q(ctx).GetNoticeDetail(ctx, storesqlc.GetNoticeDetailParams{
		UserID: readerID, ID: int64(noticeID),
	})
	if err != nil {
		return Notice{}, err
	}
	return Notice{
		ID: uint64(row.ID), Title: row.Title, NoticeType: row.NoticeType, Priority: row.Priority,
		Content: row.Content, TargetType: row.TargetType, TargetIDs: nullRawArray(row.TargetIds),
		Status: row.Status, IsPinned: row.IsPinned, PublishAt: nullTimePtr(row.PublishAt),
		PublishedBy: nullInt64Ptr(row.PublishedBy), PublisherName: row.PublisherName,
		NotifiedAt: nullTimePtr(row.NotifiedAt), RevokedAt: nullTimePtr(row.RevokedAt),
		RevokedBy: revokedByPtr(row.RevokedBy), RevokerName: row.RevokerName,
		UpdatedBy: row.UpdatedBy, UpdaterName: row.UpdaterName,
		CreatedBy: row.CreatedBy, CreatorName: row.CreatorName,
		Read: row.IsRead, ReadCount: row.ReadCount, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

// Audience validation SQL. Mirrors the core queries; the explicit tenant
// predicate is defence in depth on top of RLS, matching the picker's own query.
const (
	validateNoticeTargetsUserSQL = `SELECT COUNT(*)
FROM sys_user u
JOIN sys_tenant_member m
  ON m.user_id = u.id AND m.enabled = TRUE
 AND ($1::bigint IS NULL OR m.tenant_id = $1::bigint)
WHERE u.id = ANY($2::bigint[])
  AND u.deleted_at IS NULL AND u.enabled = TRUE`

	validateNoticeTargetsDepartmentSQL = `SELECT COUNT(*)
FROM sys_department d
WHERE d.id = ANY($2::bigint[])
  AND d.deleted_at IS NULL AND d.enabled = TRUE
  AND ($1::bigint IS NULL OR d.tenant_id = $1::bigint)`

	validateNoticeTargetsRoleSQL = `SELECT COUNT(*)
FROM sys_role r
WHERE r.id = ANY($2::bigint[])
  AND r.deleted_at IS NULL AND r.enabled = TRUE
  AND ($1::bigint IS NULL OR r.tenant_id = $1::bigint)`
)

// ValidateNoticeTargets refuses audience ids that the picker would never have
// offered: soft-deleted, disabled, or outside the current tenant. The delivery
// job already filters live users, so a stale id would silently shrink the
// audience after the author thought the notice was addressed to them.
func (r *Repository) ValidateNoticeTargets(ctx context.Context, targetType string, targetIDs []uint64) error {
	ids := distinctIDs(targetIDs)
	if len(ids) == 0 {
		return nil
	}
	var query string
	switch targetType {
	case "user":
		// A user is valid only while it is an active member of this tenant.
		query = validateNoticeTargetsUserSQL
	case "department":
		query = validateNoticeTargetsDepartmentSQL
	case "role":
		query = validateNoticeTargetsRoleSQL
	default:
		return nil
	}
	var valid int
	// Go through DBTX so the check runs on the request transaction, where
	// app.tenant_id / app.rls_bypass are set. A bare pooled connection has no
	// tenant session; under FORCE RLS the department/role tables then return
	// zero rows and every valid audience is rejected as missing or foreign.
	if err := store.DBTX(ctx, r.db).QueryRowContext(ctx, query, tenantFilter(ctx), pq.Array(ids)).Scan(&valid); err != nil {
		return err
	}
	if valid != len(ids) {
		return store.ErrNoticeTargetInvalid
	}
	return nil
}

// CreateNotice inserts a draft; publishing is a separate step.
func (r *Repository) CreateNotice(ctx context.Context, input SaveNoticeInput, creatorID uint64) (uint64, error) {
	id, err := r.q(ctx).CreateNotice(ctx, storesqlc.CreateNoticeParams{
		Title: input.Title, NoticeType: input.NoticeType, Priority: input.Priority, Content: input.Content,
		TargetType: input.TargetType, TargetIds: jsonNullRaw(input.TargetIDs), IsPinned: input.IsPinned,
		PublishAt: nullTimeFromPtr(input.PublishAt), CreatedBy: creatorID,
	})
	return uint64(id), err
}

// UpdateNotice edits a draft. A published notice is refused with ErrNotEditable, so the author has to revoke it first.
func (r *Repository) UpdateNotice(ctx context.Context, noticeID uint64, input SaveNoticeInput) error {
	affected, err := r.q(ctx).UpdateNoticeDraft(ctx, storesqlc.UpdateNoticeDraftParams{
		Title: input.Title, NoticeType: input.NoticeType, Priority: input.Priority, Content: input.Content,
		TargetType: input.TargetType, TargetIds: jsonNullRaw(input.TargetIDs), IsPinned: input.IsPinned,
		PublishAt: nullTimeFromPtr(input.PublishAt), UpdatedBy: actorID(ctx), ID: int64(noticeID),
	})
	if err != nil {
		return err
	}
	if affected != 1 {
		return store.ErrNotEditable
	}
	return nil
}

// PublishNotice publishes a draft immediately and records who did it.
func (r *Repository) PublishNotice(ctx context.Context, noticeID, publisherID uint64) error {
	affected, err := r.q(ctx).PublishNotice(ctx, storesqlc.PublishNoticeParams{
		PublishedBy: sql.NullInt64{Int64: int64(publisherID), Valid: true}, ID: int64(noticeID),
	})
	if err != nil {
		return err
	}
	if affected != 1 {
		return store.ErrCannotPublish
	}
	return nil
}

// ListDueNoticesForNotify returns published notices whose publish_at has arrived
// but have not been pushed to their audience yet. Callers that scan every
// tenant (the scheduled notifier) must pass ctxkey.WithRLSBypass.
func (r *Repository) ListDueNoticesForNotify(ctx context.Context, limit int) ([]Notice, error) {
	if limit <= 0 {
		limit = 50
	}
	var items []Notice
	err := r.withSession(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		rows, err := q.ListDueNoticesForNotify(ctx, int32(limit))
		if err != nil {
			return err
		}
		items = make([]Notice, 0, len(rows))
		for _, row := range rows {
			items = append(items, Notice{
				ID: uint64(row.ID), TenantID: row.TenantID,
				Title: row.Title, NoticeType: row.NoticeType, Priority: row.Priority,
				Content: row.Content, TargetType: row.TargetType, PublishAt: nullTimePtr(row.PublishAt),
				PublishedBy: nullInt64Ptr(row.PublishedBy), Status: store.NoticeStatusPublished,
				PublisherName: row.PublisherName, PublisherAvatarFileID: row.PublisherAvatarFileID,
			})
		}
		return nil
	})
	return items, err
}

// MarkNoticeNotified records that realtime delivery has been attempted for a notice.
// The caller must carry the notice's tenant (or RLS bypass) in ctx.
func (r *Repository) MarkNoticeNotified(ctx context.Context, noticeID uint64) (bool, error) {
	var affected int64
	err := r.withSession(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		n, err := q.MarkNoticeNotified(ctx, int64(noticeID))
		affected = n
		return err
	})
	return affected == 1, err
}

// BackfillLegacyNoticeNotified marks older already-visible published notices as
// notified without pushing, so enabling scheduled delivery does not re-blast them.
func (r *Repository) BackfillLegacyNoticeNotified(ctx context.Context) error {
	return r.withSession(ctxkey.WithRLSBypass(ctx, true), func(ctx context.Context, q *storesqlc.Queries) error {
		_, err := q.BackfillLegacyNoticeNotified(ctx)
		return err
	})
}

// RevokeNotice moves a published notice to revoked.
func (r *Repository) RevokeNotice(ctx context.Context, noticeID uint64) error {
	affected, err := r.q(ctx).RevokeNotice(ctx, storesqlc.RevokeNoticeParams{
		ID: int64(noticeID), RevokedBy: actorID(ctx),
	})
	if err != nil {
		return err
	}
	if affected != 1 {
		return store.ErrCannotRevoke
	}
	return nil
}

// DeleteNotice soft deletes a notice. A notice that is still published is refused with ErrCannotRevoke.
func (r *Repository) DeleteNotice(ctx context.Context, noticeID uint64) error {
	affected, err := r.q(ctx).SoftDeleteNotice(ctx, storesqlc.SoftDeleteNoticeParams{
		ID: int64(noticeID), UpdatedBy: actorID(ctx),
	})
	if err != nil {
		return err
	}
	if affected != 1 {
		return store.ErrCannotRevoke
	}
	return nil
}

// ListMyNotices returns the announcements targeted at one user, optionally only the unread ones.
func (r *Repository) ListMyNotices(ctx context.Context, userID uint64, unreadOnly bool, page, pageSize int) ([]Notice, int64, error) {
	page, pageSize = normalizePage(page, pageSize)
	q := r.q(ctx)
	total, err := q.CountMyNotices(ctx, storesqlc.CountMyNoticesParams{
		UserID: userID, UnreadOnly: unreadOnly,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.ListMyNotices(ctx, storesqlc.ListMyNoticesParams{
		Limit: int32(pageSize), Offset: int32((page - 1) * pageSize),
		UserID: userID, UnreadOnly: unreadOnly,
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]Notice, 0, len(rows))
	for _, row := range rows {
		items = append(items, Notice{
			ID: uint64(row.ID), Title: row.Title, NoticeType: row.NoticeType, Priority: row.Priority,
			Content: row.Content, TargetType: row.TargetType, TargetIDs: nullRawArray(row.TargetIds), Status: row.Status,
			IsPinned: row.IsPinned, PublishAt: nullTimePtr(row.PublishAt),
			PublishedBy: nullInt64Ptr(row.PublishedBy), PublisherName: row.PublisherName,
			PublisherAvatarFileID: row.PublisherAvatarFileID,
			CreatedBy:             row.CreatedBy, CreatorName: row.CreatorName,
			Read: row.IsRead, ReadAt: nullTimePtr(row.ReadAt), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
	}
	return items, total, nil
}

// MarkNoticeRead records that a user has read a notice. Marking twice is a no-op.
func (r *Repository) MarkNoticeRead(ctx context.Context, noticeID, userID uint64) error {
	return r.q(ctx).MarkNoticeRead(ctx, storesqlc.MarkNoticeReadParams{NoticeID: noticeID, UserID: userID})
}

// MyNoticeDetail returns a notice only when it is targeted at the user; otherwise it behaves like a missing row.
func (r *Repository) MyNoticeDetail(ctx context.Context, noticeID, userID uint64) (Notice, error) {
	allowed, err := r.q(ctx).NoticeAllowedForUser(ctx, storesqlc.NoticeAllowedForUserParams{
		NoticeID: int64(noticeID), UserID: userID,
	})
	if err != nil {
		return Notice{}, err
	}
	if !allowed {
		return Notice{}, sql.ErrNoRows
	}
	return r.NoticeDetail(ctx, noticeID, userID)
}

// NoticeRevokeWindowMinutes reads the post-publish revoke window in minutes for
// the request tenant (tenant override merged); 0 (including a missing key)
// means revoking is never time-limited.
func (r *Repository) NoticeRevokeWindowMinutes(ctx context.Context) (int, error) {
	return store.EffectiveConfigIntValue(ctx, r.db, "notice.revokeWindowMinutes")
}

// ---------------------------------------------------------------------------
// Audience picker
// ---------------------------------------------------------------------------

// NoticeTargetUser is the minimal row the notice audience picker needs.
type NoticeTargetUser struct {
	ID       uint64
	Username string
	Nickname string
}

// NoticeDepartment is the minimal department row the audience picker needs.
type NoticeDepartment struct {
	ID       uint64
	ParentID uint64
	Code     string
	Name     string
	Enabled  bool
}

// NoticeRole is the minimal role row the audience picker needs.
type NoticeRole struct {
	ID   uint64
	Code string
	Name string
}

// ListNoticeTargetUsers returns every account of the current tenant for the
// notice audience picker. It skips the user list's paging and data scope on
// purpose: the picker must offer all colleagues — the tenant's super
// administrator included — and it is gated by the notice permission alone.
func (r *Repository) ListNoticeTargetUsers(ctx context.Context, keyword string) ([]NoticeTargetUser, error) {
	rows, err := r.q(ctx).ListNoticeTargetUsers(ctx, storesqlc.ListNoticeTargetUsersParams{
		TenantID:       tenantFilter(ctx),
		KeywordPattern: optionalPattern(keyword),
	})
	if err != nil {
		return nil, err
	}
	items := make([]NoticeTargetUser, 0, len(rows))
	for _, row := range rows {
		items = append(items, NoticeTargetUser{
			ID:       uint64(row.ID),
			Username: row.Username,
			Nickname: row.Nickname,
		})
	}
	return items, nil
}

// ListDepartments returns every department of the tenant for the audience
// picker. Handlers filter the enabled ones and re-parent orphans.
func (r *Repository) ListDepartments(ctx context.Context, keyword string, enabled *bool) ([]NoticeDepartment, error) {
	rows, err := r.q(ctx).ListDepartmentsFiltered(ctx, storesqlc.ListDepartmentsFilteredParams{
		KeywordPattern: optionalPattern(keyword), Enabled: optionalBool(enabled),
	})
	if err != nil {
		return nil, err
	}
	items := make([]NoticeDepartment, 0, len(rows))
	for _, row := range rows {
		items = append(items, NoticeDepartment{
			ID: uint64(row.ID), ParentID: row.ParentID, Code: row.Code, Name: row.Name, Enabled: row.Enabled,
		})
	}
	return items, nil
}

// ListRoles returns every role of the tenant filtered by keyword and status for
// the audience picker. A nil status means "any status".
func (r *Repository) ListRoles(ctx context.Context, keyword string, enabled *bool) ([]NoticeRole, error) {
	rows, err := r.q(ctx).ListRolesFiltered(ctx, storesqlc.ListRolesFilteredParams{
		KeywordPattern: optionalPattern(keyword), Enabled: optionalBool(enabled),
	})
	if err != nil {
		return nil, err
	}
	items := make([]NoticeRole, 0, len(rows))
	for _, row := range rows {
		items = append(items, NoticeRole{ID: uint64(row.ID), Code: row.Code, Name: row.Name})
	}
	return items, nil
}

// ---------------------------------------------------------------------------
// Inbox notifications
// ---------------------------------------------------------------------------

// Notification is one row in a user's in-app inbox.
type Notification struct {
	ID        uint64     `json:"id"`
	UserID    uint64     `json:"userId"`
	Channel   string     `json:"channel"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	BizType   string     `json:"bizType"`
	BizID     string     `json:"bizId"`
	Read      bool       `json:"read"`
	ReadAt    *time.Time `json:"readAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

// SaveNotificationInput is the payload for one user-targeted notification.
type SaveNotificationInput struct {
	UserID  uint64
	Channel string
	Title   string
	Content string
	BizType string
	BizID   string
}

// UnreadMessageCounts is the badge split between announcements and the inbox.
type UnreadMessageCounts struct {
	Notices       int64 `json:"notices"`
	Notifications int64 `json:"notifications"`
	Total         int64 `json:"total"`
}

// CreateUserNotification inserts a notification for the user. Preferences were
// removed from the product surface, so delivery is no longer gated by channel.
func (r *Repository) CreateUserNotification(ctx context.Context, input SaveNotificationInput) (Notification, bool, error) {
	row, err := r.q(ctx).CreateNotification(ctx, storesqlc.CreateNotificationParams{
		UserID: input.UserID, Channel: input.Channel, Title: input.Title,
		Content: input.Content, BizType: input.BizType, BizID: input.BizID,
	})
	if err != nil {
		return Notification{}, false, err
	}
	return notificationFromRow(row.ID, row.UserID, row.Channel, row.Title, row.Content, row.BizType, row.BizID, row.ReadAt, row.CreatedAt), true, nil
}

// ListMyNotifications returns one page of a user's inbox.
func (r *Repository) ListMyNotifications(ctx context.Context, userID uint64, unreadOnly bool, channel string, page, pageSize int) ([]Notification, int64, error) {
	page, pageSize = normalizePage(page, pageSize)
	filter := storesqlc.CountMyNotificationsParams{
		UserID: userID, UnreadOnly: unreadOnly, Channel: optionalString(channel),
	}
	var (
		total int64
		items []Notification
	)
	err := r.withPlatformInbox(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		var err error
		total, err = q.CountMyNotifications(ctx, filter)
		if err != nil {
			return err
		}
		rows, err := q.ListMyNotifications(ctx, storesqlc.ListMyNotificationsParams{
			UserID: userID, UnreadOnly: unreadOnly, Channel: filter.Channel,
			RowLimit: int32(pageSize), RowOffset: int32((page - 1) * pageSize),
		})
		if err != nil {
			return err
		}
		items = make([]Notification, 0, len(rows))
		for _, row := range rows {
			items = append(items, notificationFromRow(row.ID, row.UserID, row.Channel, row.Title, row.Content, row.BizType, row.BizID, row.ReadAt, row.CreatedAt))
		}
		return nil
	})
	return items, total, err
}

// GetNotificationForUser loads one inbox row owned by the user.
func (r *Repository) GetNotificationForUser(ctx context.Context, id, userID uint64) (Notification, error) {
	var item Notification
	err := r.withPlatformInbox(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		row, err := q.GetNotificationForUser(ctx, storesqlc.GetNotificationForUserParams{
			ID: int64(id), UserID: userID,
		})
		if err != nil {
			return err
		}
		item = notificationFromRow(row.ID, row.UserID, row.Channel, row.Title, row.Content, row.BizType, row.BizID, row.ReadAt, row.CreatedAt)
		return nil
	})
	return item, err
}

// MarkNotificationRead stamps read_at. Marking an already-read row is a no-op;
// a row the user does not own is sql.ErrNoRows.
func (r *Repository) MarkNotificationRead(ctx context.Context, id, userID uint64) error {
	return r.withPlatformInbox(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		affected, err := q.MarkNotificationRead(ctx, storesqlc.MarkNotificationReadParams{
			ID: int64(id), UserID: userID,
		})
		if err != nil {
			return err
		}
		if affected > 0 {
			return nil
		}
		_, err = q.GetNotificationForUser(ctx, storesqlc.GetNotificationForUserParams{
			ID: int64(id), UserID: userID,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return err
	})
}

// MarkAllNotificationsRead stamps every unread row for the user.
// An empty channel marks every channel.
func (r *Repository) MarkAllNotificationsRead(ctx context.Context, userID uint64, channel string) error {
	return r.withPlatformInbox(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		_, err := q.MarkAllNotificationsRead(ctx, storesqlc.MarkAllNotificationsReadParams{
			UserID: userID, Channel: optionalString(channel),
		})
		return err
	})
}

// UnreadMessageCounts adds the user's unread announcements to the unread inbox.
func (r *Repository) UnreadMessageCounts(ctx context.Context, userID uint64) (UnreadMessageCounts, error) {
	notices, err := r.q(ctx).CountMyNotices(ctx, storesqlc.CountMyNoticesParams{
		UserID: userID, UnreadOnly: true,
	})
	if err != nil {
		return UnreadMessageCounts{}, err
	}
	var notifications int64
	err = r.withPlatformInbox(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		var err error
		notifications, err = q.CountUnreadNotifications(ctx, userID)
		return err
	})
	if err != nil {
		return UnreadMessageCounts{}, err
	}
	return UnreadMessageCounts{
		Notices: notices, Notifications: notifications, Total: notices + notifications,
	}, nil
}

// ListNoticeAudienceUserIDs returns the active users a published notice targets.
func (r *Repository) ListNoticeAudienceUserIDs(ctx context.Context, noticeID uint64) ([]uint64, error) {
	var ids []uint64
	err := r.withSession(ctx, func(ctx context.Context, q *storesqlc.Queries) error {
		rows, err := q.ListNoticeAudienceUserIDs(ctx, int64(noticeID))
		if err != nil {
			return err
		}
		ids = make([]uint64, 0, len(rows))
		for _, id := range rows {
			if id > 0 {
				ids = append(ids, uint64(id))
			}
		}
		return nil
	})
	return ids, err
}

func notificationFromRow(id int64, userID uint64, channel, title, content, bizType, bizID string, readAt sql.NullTime, createdAt time.Time) Notification {
	return Notification{
		ID: uint64(id), UserID: userID, Channel: channel, Title: title,
		Content: content, BizType: bizType, BizID: bizID,
		Read: readAt.Valid, ReadAt: nullTimePtr(readAt), CreatedAt: createdAt,
	}
}

// ---------------------------------------------------------------------------
// Helpers (plugin-local copies of the core store conventions)
// ---------------------------------------------------------------------------

// tenantFilter renders the request tenant as a nullable SQL parameter. A zero
// tenant is the platform view: the query's tenant clause is skipped.
func tenantFilter(ctx context.Context) sql.NullInt64 {
	tenantID, _ := ctxkey.TenantIDFrom(ctx)
	if tenantID == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(tenantID), Valid: true}
}

// actorID is the single read point for "who is performing this write".
func actorID(ctx context.Context) uint64 {
	if id, ok := ctxkey.UserIDFrom(ctx); ok {
		return id
	}
	return store.ActorUnknown
}

func nullInt64Ptr(v sql.NullInt64) *uint64 {
	if !v.Valid {
		return nil
	}
	x := uint64(v.Int64)
	return &x
}

func nullTimePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

// revokedByPtr maps the revoked_by sentinel 0 (nobody revoked) to nil.
func revokedByPtr(v uint64) *uint64 {
	if v == 0 {
		return nil
	}
	return &v
}

func optionalPattern(keyword string) sql.NullString {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return sql.NullString{}
	}
	// Escape LIKE wildcards so a keyword like "50%" or "a_b" searches for the
	// literal text. PostgreSQL LIKE treats backslash as the default escape
	// character.
	return sql.NullString{String: "%" + escapeLikePattern(keyword) + "%", Valid: true}
}

func optionalString(s string) sql.NullString {
	s = strings.TrimSpace(s)
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func optionalBool(v *bool) sql.NullBool {
	if v == nil {
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: *v, Valid: true}
}

func escapeLikePattern(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

func jsonNullRaw(value json.RawMessage) pqtype.NullRawMessage {
	if len(value) == 0 || string(value) == "null" {
		return pqtype.NullRawMessage{}
	}
	return pqtype.NullRawMessage{RawMessage: value, Valid: true}
}

func nullTimeFromPtr(v *time.Time) sql.NullTime {
	if v == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *v, Valid: true}
}

// nullRawArray decodes a nullable JSON column that holds an array, returning an
// empty array when the column is NULL. It is used for the notice target list.
func nullRawArray(v pqtype.NullRawMessage) json.RawMessage {
	if !v.Valid {
		return json.RawMessage(`[]`)
	}
	return json.RawMessage(v.RawMessage)
}

func distinctIDs(values []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(values))
	result := make([]uint64, 0, len(values))
	for _, value := range values {
		if value == 0 {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}
