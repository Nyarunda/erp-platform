-- Row security limits every query to the tenant of the transaction.

-- name: AddNotifications :exec
INSERT INTO notifications (tenant_id, user_id, subject, title, detail, link)
SELECT current_tenant_id(), unnest(@user_ids::int[]), @subject, @title, @detail, @link;

-- name: ClearSubject :exec
UPDATE notifications SET read_at = now() WHERE subject = @subject AND read_at IS NULL;

-- name: CountUnread :one
SELECT count(*) FROM notifications WHERE user_id = @user_id AND read_at IS NULL;

-- name: ListNotifications :many
SELECT notification_id, created_at, title, detail, link, (read_at IS NOT NULL)::boolean AS is_read
FROM notifications
WHERE user_id = @user_id AND (sqlc.narg(before)::bigint IS NULL OR notification_id < sqlc.narg(before))
ORDER BY notification_id DESC LIMIT @max_rows;

-- name: MarkRead :exec
-- One notification, or all of the user's up to it.
UPDATE notifications SET read_at = now()
WHERE user_id = @user_id AND read_at IS NULL
  AND (notification_id = @notification_id OR (@and_older::boolean AND notification_id < @notification_id));

-- name: DeleteOld :exec
DELETE FROM notifications WHERE read_at < now() - interval '180 days';
