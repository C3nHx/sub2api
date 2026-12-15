package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type teamQuotaRepository struct {
	db *sql.DB
}

// NewTeamQuotaRepository 创建车队额度 PostgreSQL 仓储实现。
func NewTeamQuotaRepository(db *sql.DB) service.TeamQuotaRepository {
	return &teamQuotaRepository{db: db}
}

func (r *teamQuotaRepository) InsertSample(ctx context.Context, sample *service.TeamQuotaSample) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("team quota repository db is nil")
	}
	if sample == nil {
		return fmt.Errorf("nil sample")
	}
	if sample.ObservedAt.IsZero() {
		sample.ObservedAt = time.Now().UTC()
	}

	const stmt = `
INSERT INTO team_quota_samples (
    account_id, epoch_id, cycle_key, reset_at, used_percent, window_minutes, plan_type, observed_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id`

	return r.db.QueryRowContext(
		ctx,
		stmt,
		sample.AccountID,
		sample.EpochID,
		sample.CycleKey,
		sample.ResetAt.UTC(),
		sample.UsedPercent,
		sample.WindowMinutes,
		strings.TrimSpace(sample.PlanType),
		sample.ObservedAt.UTC(),
	).Scan(&sample.ID)
}

func (r *teamQuotaRepository) GetLatestSample(ctx context.Context, accountID, epochID int64) (*service.TeamQuotaSample, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}

	const query = `
SELECT id, account_id, epoch_id, cycle_key, reset_at, used_percent, window_minutes, plan_type, observed_at
FROM team_quota_samples
WHERE account_id = $1 AND epoch_id = $2
ORDER BY observed_at DESC, id DESC
LIMIT 1`

	var s service.TeamQuotaSample
	err := r.db.QueryRowContext(ctx, query, accountID, epochID).Scan(
		&s.ID,
		&s.AccountID,
		&s.EpochID,
		&s.CycleKey,
		&s.ResetAt,
		&s.UsedPercent,
		&s.WindowMinutes,
		&s.PlanType,
		&s.ObservedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *teamQuotaRepository) ListSamplesByEpoch(ctx context.Context, accountID, epochID int64, limit int) ([]service.TeamQuotaSample, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}
	if limit <= 0 {
		limit = 2000
	}

	const query = `
SELECT id, account_id, epoch_id, cycle_key, reset_at, used_percent, window_minutes, plan_type, observed_at
FROM team_quota_samples
WHERE account_id = $1 AND epoch_id = $2
ORDER BY observed_at DESC, id DESC
LIMIT $3`

	rows, err := r.db.QueryContext(ctx, query, accountID, epochID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.TeamQuotaSample, 0, 128)
	for rows.Next() {
		var s service.TeamQuotaSample
		if err := rows.Scan(
			&s.ID,
			&s.AccountID,
			&s.EpochID,
			&s.CycleKey,
			&s.ResetAt,
			&s.UsedPercent,
			&s.WindowMinutes,
			&s.PlanType,
			&s.ObservedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 翻转为时间升序，方便拟合引擎消费
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

func (r *teamQuotaRepository) ListDistinctCycleKeysBefore(ctx context.Context, accountID, epochID int64, currentCycleKey string, limit int) ([]string, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}
	if limit <= 0 {
		limit = 3
	}

	const query = `
SELECT cycle_key
FROM team_quota_samples
WHERE account_id = $1 AND epoch_id = $2 AND cycle_key <> $3 AND cycle_key < $3
GROUP BY cycle_key
ORDER BY MAX(reset_at) DESC
LIMIT $4`

	rows, err := r.db.QueryContext(ctx, query, accountID, epochID, currentCycleKey, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]string, 0, limit)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		out = append(out, key)
	}
	return out, rows.Err()
}

func (r *teamQuotaRepository) ListActiveUsers(ctx context.Context) ([]service.TeamQuotaMemberUser, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}

	const query = `
SELECT id, COALESCE(email, ''), COALESCE(username, ''), COALESCE(role, 'user'), COALESCE(status, 'active')
FROM users
WHERE deleted_at IS NULL AND status = 'active'
ORDER BY id ASC`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.TeamQuotaMemberUser, 0, 16)
	for rows.Next() {
		var u service.TeamQuotaMemberUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Username, &u.Role, &u.Status); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *teamQuotaRepository) QueryUserModelUsage(ctx context.Context, accountID int64, from, to time.Time) ([]service.TeamQuotaUserModelUsage, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}

	const query = `
SELECT
    ul.user_id,
    LOWER(COALESCE(NULLIF(ul.requested_model, ''), ul.model)) AS model_name,
    COUNT(*) AS req_count,
    COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) AS total_tokens,
    COALESCE(SUM(ul.total_cost), 0) AS sum_total_cost,
    COALESCE(SUM(ul.actual_cost), 0) AS sum_actual_cost
FROM usage_logs ul
WHERE ul.account_id = $1
  AND ul.created_at >= $2
  AND ul.created_at < $3
  AND (ul.total_cost > 0 OR ul.actual_cost > 0)
GROUP BY ul.user_id, model_name`

	rows, err := r.db.QueryContext(ctx, query, accountID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.TeamQuotaUserModelUsage, 0, 64)
	for rows.Next() {
		var row service.TeamQuotaUserModelUsage
		if err := rows.Scan(
			&row.UserID,
			&row.Model,
			&row.Requests,
			&row.Tokens,
			&row.TotalCost,
			&row.ActualCost,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *teamQuotaRepository) QueryUserTrendBuckets(ctx context.Context, accountID int64, from, to time.Time, granularity string) ([]service.TeamQuotaTrendBucketRow, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}
	unit := "hour"
	if granularity == "day" {
		unit = "day"
	}

	query := fmt.Sprintf(`
SELECT
    date_trunc('%s', ul.created_at AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai' AS bucket_ts,
    ul.user_id,
    COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) AS total_tokens,
    COALESCE(SUM(ul.total_cost), 0) AS sum_total_cost
FROM usage_logs ul
WHERE ul.account_id = $1
  AND ul.created_at >= $2
  AND ul.created_at < $3
  AND (ul.total_cost > 0 OR ul.actual_cost > 0)
GROUP BY bucket_ts, ul.user_id
ORDER BY bucket_ts ASC, ul.user_id ASC`, unit)

	rows, err := r.db.QueryContext(ctx, query, accountID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.TeamQuotaTrendBucketRow, 0, 128)
	for rows.Next() {
		var row service.TeamQuotaTrendBucketRow
		if err := rows.Scan(&row.Bucket, &row.UserID, &row.Tokens, &row.TotalCost); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *teamQuotaRepository) QueryIntervalModelSpend(ctx context.Context, accountID int64, from, to time.Time) ([]service.TeamQuotaIntervalModelSpend, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}

	const query = `
SELECT
    LOWER(COALESCE(NULLIF(ul.requested_model, ''), ul.model)) AS model_name,
    COALESCE(SUM(ul.total_cost), 0) AS sum_total_cost,
    COUNT(*) AS req_count
FROM usage_logs ul
WHERE ul.account_id = $1
  AND ul.created_at >= $2
  AND ul.created_at < $3
  AND (ul.total_cost > 0 OR ul.actual_cost > 0)
GROUP BY model_name`

	rows, err := r.db.QueryContext(ctx, query, accountID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.TeamQuotaIntervalModelSpend, 0, 16)
	for rows.Next() {
		var row service.TeamQuotaIntervalModelSpend
		if err := rows.Scan(&row.Model, &row.TotalCost, &row.Requests); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *teamQuotaRepository) ListTransfersByCycles(ctx context.Context, cycleKeys []string) ([]service.TeamQuotaTransfer, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}
	if len(cycleKeys) == 0 {
		return []service.TeamQuotaTransfer{}, nil
	}

	const query = `
SELECT id, cycle_key, from_user_id, to_user_id, amount_pct, kind, status, initiated_by,
       repay_cycle_key, note, created_at, updated_at, responded_at
FROM team_quota_transfers
WHERE cycle_key = ANY($1)
ORDER BY created_at DESC, id DESC`

	rows, err := r.db.QueryContext(ctx, query, pq.Array(cycleKeys))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return scanTeamQuotaTransfers(rows)
}

func (r *teamQuotaRepository) ListPendingIncomingTransfers(ctx context.Context, userID int64, cycleKey string) ([]service.TeamQuotaTransfer, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}

	const query = `
SELECT id, cycle_key, from_user_id, to_user_id, amount_pct, kind, status, initiated_by,
       repay_cycle_key, note, created_at, updated_at, responded_at
FROM team_quota_transfers
WHERE cycle_key = $1 AND from_user_id = $2 AND status = 'pending'
ORDER BY created_at DESC, id DESC`

	rows, err := r.db.QueryContext(ctx, query, cycleKey, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return scanTeamQuotaTransfers(rows)
}

func (r *teamQuotaRepository) ListLoansToRepay(ctx context.Context, prevCycleKey string) ([]service.TeamQuotaTransfer, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}
	if strings.TrimSpace(prevCycleKey) == "" {
		return []service.TeamQuotaTransfer{}, nil
	}

	const query = `
SELECT id, cycle_key, from_user_id, to_user_id, amount_pct, kind, status, initiated_by,
       repay_cycle_key, note, created_at, updated_at, responded_at
FROM team_quota_transfers
WHERE kind = 'loan'
  AND status = 'accepted'
  AND (cycle_key = $1 OR repay_cycle_key = $1)
ORDER BY id ASC`

	rows, err := r.db.QueryContext(ctx, query, prevCycleKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return scanTeamQuotaTransfers(rows)
}

func (r *teamQuotaRepository) GetTransferByID(ctx context.Context, id int64) (*service.TeamQuotaTransfer, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}

	const query = `
SELECT id, cycle_key, from_user_id, to_user_id, amount_pct, kind, status, initiated_by,
       repay_cycle_key, note, created_at, updated_at, responded_at
FROM team_quota_transfers
WHERE id = $1`

	var (
		t           service.TeamQuotaTransfer
		kind        string
		status      string
		respondedAt sql.NullTime
	)
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&t.ID,
		&t.CycleKey,
		&t.FromUserID,
		&t.ToUserID,
		&t.AmountPct,
		&kind,
		&status,
		&t.InitiatedBy,
		&t.RepayCycleKey,
		&t.Note,
		&t.CreatedAt,
		&t.UpdatedAt,
		&respondedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrTeamQuotaTransferNotFound
		}
		return nil, err
	}
	t.Kind = service.TeamQuotaTransferKind(kind)
	t.Status = service.TeamQuotaTransferStatus(status)
	if respondedAt.Valid {
		ts := respondedAt.Time.UTC()
		t.RespondedAt = &ts
	}
	return &t, nil
}

func (r *teamQuotaRepository) CreateTransfer(ctx context.Context, transfer *service.TeamQuotaTransfer) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("team quota repository db is nil")
	}
	if transfer == nil {
		return fmt.Errorf("nil transfer")
	}

	now := time.Now().UTC()
	var respondedAt any
	if transfer.RespondedAt != nil {
		respondedAt = transfer.RespondedAt.UTC()
	}

	const stmt = `
INSERT INTO team_quota_transfers (
    cycle_key, from_user_id, to_user_id, amount_pct, kind, status, initiated_by,
    repay_cycle_key, note, created_at, updated_at, responded_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10, $11)
RETURNING id`

	err := r.db.QueryRowContext(
		ctx,
		stmt,
		transfer.CycleKey,
		transfer.FromUserID,
		transfer.ToUserID,
		transfer.AmountPct,
		string(transfer.Kind),
		string(transfer.Status),
		transfer.InitiatedBy,
		transfer.RepayCycleKey,
		strings.TrimSpace(transfer.Note),
		now,
		respondedAt,
	).Scan(&transfer.ID)
	if err != nil {
		return err
	}
	transfer.CreatedAt = now
	transfer.UpdatedAt = now
	return nil
}

func (r *teamQuotaRepository) UpdateTransferStatus(
	ctx context.Context,
	id int64,
	expectedStatus, nextStatus service.TeamQuotaTransferStatus,
	respondedAt time.Time,
) (bool, error) {
	if r == nil || r.db == nil {
		return false, fmt.Errorf("team quota repository db is nil")
	}

	const stmt = `
UPDATE team_quota_transfers
SET status = $1, updated_at = $2, responded_at = $2
WHERE id = $3 AND status = $4`

	res, err := r.db.ExecContext(ctx, stmt, string(nextStatus), respondedAt.UTC(), id, string(expectedStatus))
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *teamQuotaRepository) ListMemberPrefs(ctx context.Context) (map[int64]service.TeamQuotaMemberPref, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("team quota repository db is nil")
	}

	const query = `
SELECT user_id, share_idle_enabled, reserve_pct, updated_at
FROM team_quota_member_prefs`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make(map[int64]service.TeamQuotaMemberPref, 16)
	for rows.Next() {
		var p service.TeamQuotaMemberPref
		if err := rows.Scan(&p.UserID, &p.ShareIdleEnabled, &p.ReservePct, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out[p.UserID] = p
	}
	return out, rows.Err()
}

func (r *teamQuotaRepository) UpsertMemberPref(ctx context.Context, pref service.TeamQuotaMemberPref) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("team quota repository db is nil")
	}

	now := time.Now().UTC()
	const stmt = `
INSERT INTO team_quota_member_prefs (user_id, share_idle_enabled, reserve_pct, updated_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE SET
    share_idle_enabled = EXCLUDED.share_idle_enabled,
    reserve_pct = EXCLUDED.reserve_pct,
    updated_at = EXCLUDED.updated_at`

	_, err := r.db.ExecContext(ctx, stmt, pref.UserID, pref.ShareIdleEnabled, pref.ReservePct, now)
	return err
}

func scanTeamQuotaTransfers(rows *sql.Rows) ([]service.TeamQuotaTransfer, error) {
	out := make([]service.TeamQuotaTransfer, 0, 32)
	for rows.Next() {
		var (
			t           service.TeamQuotaTransfer
			kind        string
			status      string
			respondedAt sql.NullTime
		)
		if err := rows.Scan(
			&t.ID,
			&t.CycleKey,
			&t.FromUserID,
			&t.ToUserID,
			&t.AmountPct,
			&kind,
			&status,
			&t.InitiatedBy,
			&t.RepayCycleKey,
			&t.Note,
			&t.CreatedAt,
			&t.UpdatedAt,
			&respondedAt,
		); err != nil {
			return nil, err
		}
		t.Kind = service.TeamQuotaTransferKind(kind)
		t.Status = service.TeamQuotaTransferStatus(status)
		if respondedAt.Valid {
			ts := respondedAt.Time.UTC()
			t.RespondedAt = &ts
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
