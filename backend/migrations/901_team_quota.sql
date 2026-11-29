-- 车队额度（Team Quota）：原位内生替代外挂额度看板、额度拟合、配额控制与 P2P 借调。
-- 采用 901_ 高号段编号，避免与上游 001_..899_ 递增迁移冲突。

-- 1. 7d 周额度采样表（按账号 + 纪元隔离，仅记录有效 7d 窗口样本，免疫 24h 图片窗口污染）
CREATE TABLE IF NOT EXISTS team_quota_samples (
    id              BIGSERIAL PRIMARY KEY,
    account_id      BIGINT NOT NULL,
    epoch_id        BIGINT NOT NULL DEFAULT 1,
    cycle_key       VARCHAR(64) NOT NULL,
    reset_at        TIMESTAMPTZ NOT NULL,
    used_percent    DOUBLE PRECISION NOT NULL,
    window_minutes  INT NOT NULL DEFAULT 10080,
    plan_type       VARCHAR(64) NOT NULL DEFAULT '',
    observed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_team_quota_samples_acct_epoch_obs
    ON team_quota_samples(account_id, epoch_id, observed_at DESC);
CREATE INDEX IF NOT EXISTS idx_team_quota_samples_cycle_obs
    ON team_quota_samples(cycle_key, observed_at DESC);

-- 2. 车队成员点对点额度赠送 / 借调流水表（支持下周期自动归还）
CREATE TABLE IF NOT EXISTS team_quota_transfers (
    id              BIGSERIAL PRIMARY KEY,
    cycle_key       VARCHAR(64) NOT NULL,
    from_user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    to_user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    amount_pct      DOUBLE PRECISION NOT NULL CHECK (amount_pct > 0 AND amount_pct <= 100),
    kind            VARCHAR(16) NOT NULL CHECK (kind IN ('gift', 'loan')),
    status          VARCHAR(16) NOT NULL CHECK (status IN ('pending', 'accepted', 'rejected', 'cancelled')),
    initiated_by    BIGINT NOT NULL,
    repay_cycle_key VARCHAR(64) NOT NULL DEFAULT '',
    note            VARCHAR(255) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    responded_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_team_quota_transfers_cycle_status
    ON team_quota_transfers(cycle_key, status);
CREATE INDEX IF NOT EXISTS idx_team_quota_transfers_repay_cycle
    ON team_quota_transfers(repay_cycle_key, status)
    WHERE repay_cycle_key <> '';
CREATE INDEX IF NOT EXISTS idx_team_quota_transfers_from_user
    ON team_quota_transfers(from_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_team_quota_transfers_to_user
    ON team_quota_transfers(to_user_id, created_at DESC);

-- 3. 成员闲置额度共享偏好表
CREATE TABLE IF NOT EXISTS team_quota_member_prefs (
    user_id            BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    share_idle_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    reserve_pct        DOUBLE PRECISION NOT NULL DEFAULT 5.0 CHECK (reserve_pct >= 0 AND reserve_pct <= 100),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
