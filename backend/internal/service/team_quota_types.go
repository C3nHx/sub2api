package service

import (
	"context"
	"math"
	"net/http"
	"path"
	"sort"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// TeamQuotaMode 车队额度控制模式。
type TeamQuotaMode string

const (
	// TeamQuotaModeObserve 纯观察模式：仅统计展示与系数拟合，不拦截任何请求。
	TeamQuotaModeObserve TeamQuotaMode = "observe"
	// TeamQuotaModeTailGuard 尾部防垄断模式：全站 7d 达到阈值后，仅对超均分线成员限制高耗模型。
	TeamQuotaModeTailGuard TeamQuotaMode = "tail_guard"
	// TeamQuotaModeEqual 均分借调模式：每人按份额配额，支持 P2P 赠送/借调与闲置共享池。
	TeamQuotaModeEqual TeamQuotaMode = "equal"
)

// TeamQuotaTransferKind 划转类型：本周期赠送或下周期自动归还借调。
type TeamQuotaTransferKind string

const (
	TeamQuotaTransferKindGift TeamQuotaTransferKind = "gift"
	TeamQuotaTransferKindLoan TeamQuotaTransferKind = "loan"
)

// TeamQuotaTransferStatus 划转状态。
type TeamQuotaTransferStatus string

const (
	TeamQuotaTransferStatusPending   TeamQuotaTransferStatus = "pending"
	TeamQuotaTransferStatusAccepted  TeamQuotaTransferStatus = "accepted"
	TeamQuotaTransferStatusRejected  TeamQuotaTransferStatus = "rejected"
	TeamQuotaTransferStatusCancelled TeamQuotaTransferStatus = "cancelled"
)

const (
	teamQuotaDefaultRollingCycles        = 6
	teamQuotaDefaultTailGuardThreshold   = 60.0
	teamQuotaDefaultTailReleaseHours     = 24
	teamQuotaDefaultMaxBorrowAdvancePct  = 15.0
	teamQuotaDefaultFallbackPctPerUSD    = 0.08
	teamQuotaDefaultNewModelAlertUSD     = 15.0
	teamQuotaDefaultReservePct           = 5.0
	teamQuotaWeeklyWindowMinutesMin      = 7200  // 5 天，过滤 1440m（24h 图片桥）等瞬态窗口
	teamQuotaWeeklyWindowMinutesMax      = 14400 // 10 天
	teamQuotaWeeklyWindowNominalMinutes  = 10080 // 标准 7 天
	teamQuotaCycleResetBucketSeconds     = 600   // 重置时间按 10 分钟分桶，避免上游 ±1 分钟抖动切碎周期
	teamQuotaCycleDuration               = 7 * 24 * time.Hour
	teamQuotaDecisionCacheTTL            = 10 * time.Second
	teamQuotaRefreshCooldown             = 20 * time.Second
	teamQuotaPollInterval                = 5 * time.Minute
	teamQuotaAutoProbeStaleThreshold     = 12 * time.Minute
	teamQuotaSampleMinElapsedWithoutDiff = 15 * time.Minute
)

var (
	// ErrTeamQuotaDisabled 车队额度模块已关闭。
	ErrTeamQuotaDisabled = infraerrors.New(http.StatusNotFound, "TEAM_QUOTA_DISABLED", "team quota feature is disabled")
	// ErrTeamQuotaNoAccount 未找到可用的 OpenAI OAuth 活跃账号。
	ErrTeamQuotaNoAccount = infraerrors.New(http.StatusNotFound, "TEAM_QUOTA_NO_ACCOUNT", "no active openai oauth account available")
	// ErrTeamQuotaInvalidTransfer 划转参数或可用额度不合法。
	ErrTeamQuotaInvalidTransfer = infraerrors.New(http.StatusBadRequest, "TEAM_QUOTA_INVALID_TRANSFER", "invalid quota transfer request")
	// ErrTeamQuotaTransferNotFound 未找到对应的划转记录。
	ErrTeamQuotaTransferNotFound = infraerrors.New(http.StatusNotFound, "TEAM_QUOTA_TRANSFER_NOT_FOUND", "quota transfer not found")
	// ErrTeamQuotaForbidden 无权操作该划转记录。
	ErrTeamQuotaForbidden = infraerrors.New(http.StatusForbidden, "TEAM_QUOTA_FORBIDDEN", "not allowed to perform this quota action")
)

// TeamQuotaConfig 存储在 settings["team_quota_config"] 中的车队额度全局配置。
type TeamQuotaConfig struct {
	Enabled                bool               `json:"enabled"`
	Mode                   TeamQuotaMode      `json:"mode"`
	AccountID              int64              `json:"account_id"` // 0 = 自动选取主活跃 OpenAI OAuth 账号
	CurrentEpoch           int64              `json:"current_epoch"`
	EpochLabel             string             `json:"epoch_label"`
	EpochStartedAt         *time.Time         `json:"epoch_started_at,omitempty"`
	LastPlanType           string             `json:"last_plan_type,omitempty"`
	RollingCycles          int                `json:"rolling_cycles"`
	TailGuardThresholdPct  float64            `json:"tail_guard_threshold_pct"`
	TailReleaseHours       int                `json:"tail_release_hours"`
	MaxBorrowAdvancePct    float64            `json:"max_borrow_advance_pct"`
	ProtectedModelPatterns []string           `json:"protected_model_patterns"`
	FallbackPctPerUSD      float64            `json:"fallback_pct_per_usd"`
	ModelWeightsOverride   map[string]float64 `json:"model_weights_override"`
	NewModelAlertUSD       float64            `json:"new_model_alert_usd"`
	MemberShares           map[int64]float64  `json:"member_shares"`
	ExcludedUserIDs        []int64            `json:"excluded_user_ids"`
	ShowMemberEmails       bool               `json:"show_member_emails"`
	HardBlockNoFallback    bool               `json:"hard_block_when_no_fallback"`
}

// DefaultTeamQuotaConfig 返回开箱即用的默认配置（默认纯观察模式，零业务打扰）。
func DefaultTeamQuotaConfig() TeamQuotaConfig {
	return TeamQuotaConfig{
		Enabled:                true,
		Mode:                   TeamQuotaModeObserve,
		AccountID:              0,
		CurrentEpoch:           1,
		EpochLabel:             "默认纪元",
		RollingCycles:          teamQuotaDefaultRollingCycles,
		TailGuardThresholdPct:  teamQuotaDefaultTailGuardThreshold,
		TailReleaseHours:       teamQuotaDefaultTailReleaseHours,
		MaxBorrowAdvancePct:    teamQuotaDefaultMaxBorrowAdvancePct,
		ProtectedModelPatterns: []string{"*-luna", "*-luna-*", "*-nano", "*-mini"},
		FallbackPctPerUSD:      teamQuotaDefaultFallbackPctPerUSD,
		ModelWeightsOverride:   map[string]float64{},
		NewModelAlertUSD:       teamQuotaDefaultNewModelAlertUSD,
		MemberShares:           map[int64]float64{},
		ExcludedUserIDs:        []int64{},
		ShowMemberEmails:       true,
		HardBlockNoFallback:    false,
	}
}

// Normalize 规范化并修补缺省值，保证配置始终处于安全有效区间。
func (c TeamQuotaConfig) Normalize() TeamQuotaConfig {
	out := c
	switch out.Mode {
	case TeamQuotaModeObserve, TeamQuotaModeTailGuard, TeamQuotaModeEqual:
	default:
		out.Mode = TeamQuotaModeObserve
	}
	if out.AccountID < 0 {
		out.AccountID = 0
	}
	if out.CurrentEpoch <= 0 {
		out.CurrentEpoch = 1
	}
	out.EpochLabel = strings.TrimSpace(out.EpochLabel)
	if out.EpochLabel == "" {
		out.EpochLabel = "默认纪元"
	}
	if out.RollingCycles <= 0 {
		out.RollingCycles = teamQuotaDefaultRollingCycles
	} else if out.RollingCycles > 24 {
		out.RollingCycles = 24
	}
	if math.IsNaN(out.TailGuardThresholdPct) || math.IsInf(out.TailGuardThresholdPct, 0) || out.TailGuardThresholdPct <= 0 {
		out.TailGuardThresholdPct = teamQuotaDefaultTailGuardThreshold
	} else if out.TailGuardThresholdPct > 100 {
		out.TailGuardThresholdPct = 100
	}
	if out.TailReleaseHours < 0 {
		out.TailReleaseHours = 0
	} else if out.TailReleaseHours > 168 {
		out.TailReleaseHours = 168
	}
	if math.IsNaN(out.MaxBorrowAdvancePct) || math.IsInf(out.MaxBorrowAdvancePct, 0) || out.MaxBorrowAdvancePct < 0 {
		out.MaxBorrowAdvancePct = teamQuotaDefaultMaxBorrowAdvancePct
	} else if out.MaxBorrowAdvancePct > 100 {
		out.MaxBorrowAdvancePct = 100
	}
	if math.IsNaN(out.FallbackPctPerUSD) || math.IsInf(out.FallbackPctPerUSD, 0) || out.FallbackPctPerUSD <= 0 {
		out.FallbackPctPerUSD = teamQuotaDefaultFallbackPctPerUSD
	}
	if math.IsNaN(out.NewModelAlertUSD) || math.IsInf(out.NewModelAlertUSD, 0) || out.NewModelAlertUSD <= 0 {
		out.NewModelAlertUSD = teamQuotaDefaultNewModelAlertUSD
	}

	cleanedPatterns := make([]string, 0, len(out.ProtectedModelPatterns))
	seenPat := make(map[string]struct{}, len(out.ProtectedModelPatterns))
	for _, raw := range out.ProtectedModelPatterns {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		if _, exists := seenPat[p]; exists {
			continue
		}
		seenPat[p] = struct{}{}
		cleanedPatterns = append(cleanedPatterns, p)
	}
	out.ProtectedModelPatterns = cleanedPatterns

	cleanedWeights := make(map[string]float64, len(out.ModelWeightsOverride))
	for k, v := range out.ModelWeightsOverride {
		mk := strings.ToLower(strings.TrimSpace(k))
		if mk == "" || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			continue
		}
		cleanedWeights[mk] = v
	}
	out.ModelWeightsOverride = cleanedWeights

	cleanedShares := make(map[int64]float64, len(out.MemberShares))
	for uid, share := range out.MemberShares {
		if uid <= 0 || math.IsNaN(share) || math.IsInf(share, 0) || share < 0 {
			continue
		}
		if share > 100 {
			share = 100
		}
		cleanedShares[uid] = share
	}
	out.MemberShares = cleanedShares

	seenEx := make(map[int64]struct{}, len(out.ExcludedUserIDs))
	cleanedEx := make([]int64, 0, len(out.ExcludedUserIDs))
	for _, uid := range out.ExcludedUserIDs {
		if uid <= 0 {
			continue
		}
		if _, ok := seenEx[uid]; ok {
			continue
		}
		seenEx[uid] = struct{}{}
		cleanedEx = append(cleanedEx, uid)
	}
	sort.Slice(cleanedEx, func(i, j int) bool { return cleanedEx[i] < cleanedEx[j] })
	out.ExcludedUserIDs = cleanedEx

	return out
}

// IsProtectedModel 判断模型名是否命中保底/免限额通配规则（不区分大小写）。
func (c TeamQuotaConfig) IsProtectedModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" || len(c.ProtectedModelPatterns) == 0 {
		return false
	}
	for _, pattern := range c.ProtectedModelPatterns {
		if teamQuotaMatchModelPattern(pattern, m) {
			return true
		}
	}
	return false
}

// teamQuotaMatchModelPattern 支持通配符（*、?）及精确匹配，不区分大小写。
func teamQuotaMatchModelPattern(pattern, target string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	t := strings.ToLower(strings.TrimSpace(target))
	if p == "" || t == "" {
		return false
	}
	if p == "*" || p == t {
		return true
	}
	if !strings.ContainsAny(p, "*?") {
		return p == t
	}
	matched, err := path.Match(p, t)
	if err == nil && matched {
		return true
	}
	// 处理多段通配（如 "*-luna-*" 或 "gpt-*-mini*"）
	return wildcardMatch(p, t)
}

func wildcardMatch(pattern, s string) bool {
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		switch {
		case pi < len(pattern) && (pattern[pi] == '?' || pattern[pi] == s[si]):
			pi++
			si++
		case pi < len(pattern) && pattern[pi] == '*':
			starIdx = pi
			matchIdx = si
			pi++
		case starIdx != -1:
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		default:
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

// TeamQuotaSample 单条 7d 周额度采样记录。
type TeamQuotaSample struct {
	ID            int64     `json:"id"`
	AccountID     int64     `json:"account_id"`
	EpochID       int64     `json:"epoch_id"`
	CycleKey      string    `json:"cycle_key"`
	ResetAt       time.Time `json:"reset_at"`
	UsedPercent   float64   `json:"used_percent"`
	WindowMinutes int       `json:"window_minutes"`
	PlanType      string    `json:"plan_type"`
	ObservedAt    time.Time `json:"observed_at"`
}

// TeamQuotaTransfer 点对点额度赠送/借调记录。
type TeamQuotaTransfer struct {
	ID            int64                   `json:"id"`
	CycleKey      string                  `json:"cycle_key"`
	FromUserID    int64                   `json:"from_user_id"`
	ToUserID      int64                   `json:"to_user_id"`
	FromLabel     string                  `json:"from_label,omitempty"`
	ToLabel       string                  `json:"to_label,omitempty"`
	AmountPct     float64                 `json:"amount_pct"`
	Kind          TeamQuotaTransferKind   `json:"kind"`
	Status        TeamQuotaTransferStatus `json:"status"`
	InitiatedBy   int64                   `json:"initiated_by"`
	RepayCycleKey string                  `json:"repay_cycle_key,omitempty"`
	Note          string                  `json:"note,omitempty"`
	CreatedAt     time.Time               `json:"created_at"`
	UpdatedAt     time.Time               `json:"updated_at"`
	RespondedAt   *time.Time              `json:"responded_at,omitempty"`
}

// TeamQuotaMemberPref 成员闲置共享偏好。
type TeamQuotaMemberPref struct {
	UserID           int64     `json:"user_id"`
	ShareIdleEnabled bool      `json:"share_idle_enabled"`
	ReservePct       float64   `json:"reserve_pct"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// TeamQuotaMemberUser 数据库中活跃成员摘要。
type TeamQuotaMemberUser struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Status   string `json:"status"`
}

// TeamQuotaUserModelUsage 指定时间窗内按用户 × 模型聚合的用量记录。
type TeamQuotaUserModelUsage struct {
	UserID     int64   `json:"user_id"`
	Model      string  `json:"model"`
	Requests   int64   `json:"requests"`
	Tokens     int64   `json:"tokens"`
	TotalCost  float64 `json:"total_cost"`
	ActualCost float64 `json:"actual_cost"`
}

// TeamQuotaIntervalModelSpend 用于拟合的区间内分模型美元消耗。
type TeamQuotaIntervalModelSpend struct {
	Model     string  `json:"model"`
	TotalCost float64 `json:"total_cost"`
	Requests  int64   `json:"requests"`
}

// TeamQuotaDecision 网关准入判定结果。
type TeamQuotaDecision struct {
	Allowed          bool          `json:"allowed"`
	Mode             TeamQuotaMode `json:"mode"`
	Reason           string        `json:"reason,omitempty"`
	UserUsedPct      float64       `json:"user_used_pct"`
	UserEffectivePct float64       `json:"user_effective_pct"`
	GlobalUsedPct    float64       `json:"global_used_pct"`
	FallbackPatterns []string      `json:"fallback_patterns,omitempty"`
}

// TeamQuotaModelBreakdown 成员模型消耗明细项。
type TeamQuotaModelBreakdown struct {
	Model        string  `json:"model"`
	Requests     int64   `json:"requests"`
	Tokens       int64   `json:"tokens"`
	TotalCost    float64 `json:"total_cost"`
	EstimatedPct float64 `json:"estimated_pct"`
	Protected    bool    `json:"protected"`
}

// TeamQuotaMemberRow 看板中的车队成员额度行。
type TeamQuotaMemberRow struct {
	UserID            int64                     `json:"user_id"`
	DisplayName       string                    `json:"display_name"`
	Email             string                    `json:"email,omitempty"`
	Role              string                    `json:"role"`
	IsMe              bool                      `json:"is_me"`
	Excluded          bool                      `json:"excluded"`
	BaseSharePct      float64                   `json:"base_share_pct"`
	NetTransferPct    float64                   `json:"net_transfer_pct"`
	LoanCarryoverPct  float64                   `json:"loan_carryover_pct"`
	EffectiveLimitPct float64                   `json:"effective_limit_pct"`
	CycleUsedPct      float64                   `json:"cycle_used_pct"`
	RemainingPct      float64                   `json:"remaining_pct"`
	CycleTotalCost    float64                   `json:"cycle_total_cost"`
	CycleRequests     int64                     `json:"cycle_requests"`
	CycleTokens       int64                     `json:"cycle_tokens"`
	TodayTotalCost    float64                   `json:"today_total_cost"`
	TodayRequests     int64                     `json:"today_requests"`
	TodayTokens       int64                     `json:"today_tokens"`
	ShareIdleEnabled  bool                      `json:"share_idle_enabled"`
	ReservePct        float64                   `json:"reserve_pct"`
	IdleContribution  float64                   `json:"idle_contribution_pct"`
	IsOverCap         bool                      `json:"is_over_cap"`
	IsRestrictedNow   bool                      `json:"is_restricted_now"`
	Models            []TeamQuotaModelBreakdown `json:"models"`
}

// TeamQuotaIdlePoolSummary 车队闲置共享池状态。
type TeamQuotaIdlePoolSummary struct {
	TailReleaseActive bool    `json:"tail_release_active"`
	TailReleaseHours  int     `json:"tail_release_hours"`
	SharingMembers    int     `json:"sharing_members"`
	TotalPoolPct      float64 `json:"total_pool_pct"`
	UsedPoolPct       float64 `json:"used_pool_pct"`
	RemainingPoolPct  float64 `json:"remaining_pool_pct"`
}

// TeamQuotaFitModelResult 单模型拟合结果。
type TeamQuotaFitModelResult struct {
	Model           string  `json:"model"`
	PctPerUSD       float64 `json:"pct_per_usd"`
	USDPer1Pct      float64 `json:"usd_per_1pct"`
	FittedPctPerUSD float64 `json:"fitted_pct_per_usd"`
	EffectiveSource string  `json:"effective_source"` // "override" | "fitted" | "fallback" | "protected"
	TotalSpendUSD   float64 `json:"total_spend_usd"`
	Intervals       int     `json:"intervals"`
	Confidence      string  `json:"confidence"` // "high" | "medium" | "low" | "protected"
	Protected       bool    `json:"protected"`
}

// TeamQuotaFitCycleSummary 单周期拟合精度与容量摘要。
type TeamQuotaFitCycleSummary struct {
	CycleKey        string    `json:"cycle_key"`
	EpochID         int64     `json:"epoch_id"`
	PlanType        string    `json:"plan_type"`
	StartAt         time.Time `json:"start_at"`
	ResetAt         time.Time `json:"reset_at"`
	SampleCount     int       `json:"sample_count"`
	StartPct        float64   `json:"start_pct"`
	EndPct          float64   `json:"end_pct"`
	DeltaPct        float64   `json:"delta_pct"`
	TotalSpendUSD   float64   `json:"total_spend_usd"`
	EstFullCycleUSD float64   `json:"est_full_cycle_usd"`
	R2              *float64  `json:"r2,omitempty"`
	UsedInFit       bool      `json:"used_in_fit"`
}

// TeamQuotaUncalibratedModel 未标定高消耗新模型告警。
type TeamQuotaUncalibratedModel struct {
	Model             string  `json:"model"`
	CycleSpendUSD     float64 `json:"cycle_spend_usd"`
	FallbackPctPerUSD float64 `json:"fallback_pct_per_usd"`
}

// TeamQuotaFitReport 滚动纪元拟合完整报告。
type TeamQuotaFitReport struct {
	EpochID                    int64                        `json:"epoch_id"`
	EpochLabel                 string                       `json:"epoch_label"`
	RollingCycles              int                          `json:"rolling_cycles"`
	TotalCyclesInEpoch         int                          `json:"total_cycles_in_epoch"`
	UsedCycles                 int                          `json:"used_cycles"`
	IntervalCount              int                          `json:"interval_count"`
	GlobalR2                   *float64                     `json:"global_r2,omitempty"`
	EstimatedFullCycleUSD      float64                      `json:"estimated_full_cycle_usd"`
	Models                     []TeamQuotaFitModelResult    `json:"models"`
	Cycles                     []TeamQuotaFitCycleSummary   `json:"cycles"`
	UncalibratedModels         []TeamQuotaUncalibratedModel `json:"uncalibrated_models"`
	ProtectedModelDriftWarning string                       `json:"protected_model_drift_warning,omitempty"`
	ComputedAt                 time.Time                    `json:"computed_at"`
}

// TeamQuotaAccountView 看板顶部主账号实时状态。
type TeamQuotaAccountView struct {
	ID                 int64                        `json:"id"`
	Name               string                       `json:"name"`
	PlanType           string                       `json:"plan_type"`
	Status             string                       `json:"status"`
	Schedulable        bool                         `json:"schedulable"`
	Used7dPercent      float64                      `json:"used_7d_percent"`
	Remaining7dPercent float64                      `json:"remaining_7d_percent"`
	Reset7dAt          *time.Time                   `json:"reset_7d_at,omitempty"`
	Remaining7dSeconds int64                        `json:"remaining_7d_seconds"`
	Window7dMinutes    int                          `json:"window_7d_minutes"`
	Window7dValid      bool                         `json:"window_7d_valid"`
	FiveHourActive     bool                         `json:"five_hour_active"`
	Used5hPercent      float64                      `json:"used_5h_percent"`
	Remaining5hPercent float64                      `json:"remaining_5h_percent"`
	Reset5hAt          *time.Time                   `json:"reset_5h_at,omitempty"`
	Remaining5hSeconds int64                        `json:"remaining_5h_seconds"`
	Window5hMinutes    int                          `json:"window_5h_minutes"`
	ResetCredits       *OpenAIRateLimitResetCredits `json:"reset_credits,omitempty"`
	Credits            *OpenAICredits               `json:"credits,omitempty"`
	UpdatedAt          *time.Time                   `json:"updated_at,omitempty"`
	CycleKey           string                       `json:"cycle_key"`
	CycleStartedAt     time.Time                    `json:"cycle_started_at"`
}

// TeamQuotaResetWishState 本周期祈愿重置计数器（仅表达重置意愿，不消耗重置卡）。
type TeamQuotaResetWishState struct {
	CycleKey  string     `json:"cycle_key"`
	Count     int        `json:"count"`
	MyWished  bool       `json:"my_wished"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// TeamQuotaUsageWindow 用量分析时间窗口枚举。
type TeamQuotaUsageWindow string

const (
	TeamQuotaUsageWindowReset TeamQuotaUsageWindow = "reset" // 当前 7d 重置周期
	TeamQuotaUsageWindow1d    TeamQuotaUsageWindow = "1d"    // 今日（北京时间 00:00 起）
	TeamQuotaUsageWindow24h   TeamQuotaUsageWindow = "24h"   // 近 24 小时
	TeamQuotaUsageWindow7d    TeamQuotaUsageWindow = "7d"    // 近 7 天
	TeamQuotaUsageWindow30d   TeamQuotaUsageWindow = "30d"   // 近 30 天
)

// TeamQuotaTrendBucketRow 数据库按时间桶 × 用户聚合的用量行。
type TeamQuotaTrendBucketRow struct {
	Bucket    time.Time
	UserID    int64
	Tokens    int64
	TotalCost float64
}

// TeamQuotaUsageSummary 选定时间窗口内的全局汇总指标。
type TeamQuotaUsageSummary struct {
	ActiveUsers          int     `json:"active_users"`
	TotalUsers           int     `json:"total_users"`
	Requests             int64   `json:"requests"`
	Tokens               int64   `json:"tokens"`
	StandardCost         float64 `json:"standard_cost"`
	ActualCost           float64 `json:"actual_cost"`
	CostPerMillionTokens float64 `json:"cost_per_million_tokens"`
}

// TeamQuotaTrendSeries 趋势图中单个成员的序列数据。
type TeamQuotaTrendSeries struct {
	UserID      int64     `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Tokens      []int64   `json:"tokens"`
	Cost        []float64 `json:"cost"`
}

// TeamQuotaTrendData Token / 费用用量趋势图载荷。
type TeamQuotaTrendData struct {
	Granularity string                 `json:"granularity"` // "hour" | "day"
	Buckets     []string               `json:"buckets"`
	Series      []TeamQuotaTrendSeries `json:"series"`
	TotalTokens []int64                `json:"total_tokens"`
	TotalCost   []float64              `json:"total_cost"`
}

// TeamQuotaWindowModelRow 时间窗口内单用户的分模型消耗明细。
type TeamQuotaWindowModelRow struct {
	Model                string  `json:"model"`
	Requests             int64   `json:"requests"`
	Tokens               int64   `json:"tokens"`
	StandardCost         float64 `json:"standard_cost"`
	ActualCost           float64 `json:"actual_cost"`
	CostPerMillionTokens float64 `json:"cost_per_million_tokens"`
	EstimatedPct         float64 `json:"estimated_pct"`
	Protected            bool    `json:"protected"`
}

// TeamQuotaWindowUserRow 时间窗口内单用户的用量与配额明细行。
type TeamQuotaWindowUserRow struct {
	UserID               int64                     `json:"user_id"`
	DisplayName          string                    `json:"display_name"`
	Email                string                    `json:"email,omitempty"`
	Role                 string                    `json:"role"`
	IsMe                 bool                      `json:"is_me"`
	Excluded             bool                      `json:"excluded"`
	Requests             int64                     `json:"requests"`
	Tokens               int64                     `json:"tokens"`
	StandardCost         float64                   `json:"standard_cost"`
	ActualCost           float64                   `json:"actual_cost"`
	CostPerMillionTokens float64                   `json:"cost_per_million_tokens"`
	BaseSharePct         float64                   `json:"base_share_pct"`
	NetTransferPct       float64                   `json:"net_transfer_pct"`
	LoanCarryoverPct     float64                   `json:"loan_carryover_pct"`
	EffectiveLimitPct    float64                   `json:"effective_limit_pct"`
	CycleUsedPct         float64                   `json:"cycle_used_pct"`
	ShareIdleEnabled     bool                      `json:"share_idle_enabled"`
	IsOverCap            bool                      `json:"is_over_cap"`
	IsRestrictedNow      bool                      `json:"is_restricted_now"`
	Models               []TeamQuotaWindowModelRow `json:"models"`
}

// TeamQuotaUsageWindowResponse /api/v1/user/team-quota/usage 响应结构。
type TeamQuotaUsageWindowResponse struct {
	Window              TeamQuotaUsageWindow     `json:"window"`
	StartAt             time.Time                `json:"start_at"`
	EndAt               time.Time                `json:"end_at"`
	Timezone            string                   `json:"timezone"`
	Summary             TeamQuotaUsageSummary    `json:"summary"`
	Trend               TeamQuotaTrendData       `json:"trend"`
	Users               []TeamQuotaWindowUserRow `json:"users"`
	ExcludedHiddenCount int                      `json:"excluded_hidden_count"`
	GeneratedAt         time.Time                `json:"generated_at"`
}

// TeamQuotaOverviewResponse 用户端 /api/v1/user/team-quota/overview 完整响应。
type TeamQuotaOverviewResponse struct {
	Enabled                bool                     `json:"enabled"`
	Mode                   TeamQuotaMode            `json:"mode"`
	TailGuardThresholdPct  float64                  `json:"tail_guard_threshold_pct"`
	TailGuardActive        bool                     `json:"tail_guard_active"`
	ProtectedModelPatterns []string                 `json:"protected_model_patterns"`
	MaxBorrowAdvancePct    float64                  `json:"max_borrow_advance_pct"`
	IsAdmin                bool                     `json:"is_admin"`
	Account                *TeamQuotaAccountView    `json:"account,omitempty"`
	ResetWish              TeamQuotaResetWishState  `json:"reset_wish"`
	Me                     *TeamQuotaMemberRow      `json:"me,omitempty"`
	Members                []TeamQuotaMemberRow     `json:"members"`
	ExcludedHiddenCount    int                      `json:"excluded_hidden_count"`
	IdlePool               TeamQuotaIdlePoolSummary `json:"idle_pool"`
	PendingIncoming        []TeamQuotaTransfer      `json:"pending_incoming"`
	Transfers              []TeamQuotaTransfer      `json:"transfers"`
	Fit                    *TeamQuotaFitReport      `json:"fit,omitempty"`
	GeneratedAt            time.Time                `json:"generated_at"`
}

// TeamQuotaAccountOption 管理端候选 OpenAI OAuth 账号选项。
type TeamQuotaAccountOption struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	PlanType    string `json:"plan_type"`
	Status      string `json:"status"`
	Schedulable bool   `json:"schedulable"`
}

// TeamQuotaAdminConfigResponse 管理端 /api/v1/admin/team-quota/config 响应。
type TeamQuotaAdminConfigResponse struct {
	Config            TeamQuotaConfig            `json:"config"`
	ResolvedAccountID int64                      `json:"resolved_account_id"`
	Accounts          []TeamQuotaAccountOption   `json:"accounts"`
	Users             []TeamQuotaMemberUser      `json:"users"`
	Overview          *TeamQuotaOverviewResponse `json:"overview,omitempty"`
}

// UpdateTeamQuotaConfigInput 管理端保存车队额度配置入参。
type UpdateTeamQuotaConfigInput struct {
	Enabled                *bool              `json:"enabled"`
	Mode                   *TeamQuotaMode     `json:"mode"`
	AccountID              *int64             `json:"account_id"`
	EpochLabel             *string            `json:"epoch_label"`
	RollingCycles          *int               `json:"rolling_cycles"`
	TailGuardThresholdPct  *float64           `json:"tail_guard_threshold_pct"`
	TailReleaseHours       *int               `json:"tail_release_hours"`
	MaxBorrowAdvancePct    *float64           `json:"max_borrow_advance_pct"`
	ProtectedModelPatterns []string           `json:"protected_model_patterns"`
	HasProtectedPatterns   bool               `json:"-"`
	FallbackPctPerUSD      *float64           `json:"fallback_pct_per_usd"`
	ModelWeightsOverride   map[string]float64 `json:"model_weights_override"`
	NewModelAlertUSD       *float64           `json:"new_model_alert_usd"`
	MemberShares           map[int64]float64  `json:"member_shares"`
	ExcludedUserIDs        []int64            `json:"excluded_user_ids"`
	ShowMemberEmails       *bool              `json:"show_member_emails"`
	HardBlockNoFallback    *bool              `json:"hard_block_when_no_fallback"`
}

// ResetTeamQuotaEpochInput 管理端开启新拟合纪元入参（如 Pro 200 降档至 Pro 100）。
type ResetTeamQuotaEpochInput struct {
	Label                string `json:"label"`
	ClearWeightOverrides bool   `json:"clear_weight_overrides"`
}

// CreateTeamQuotaTransferInput 成员发起赠送/借出或借调申请入参。
type CreateTeamQuotaTransferInput struct {
	// Direction: "send"（我主动送出/借出给 TargetUserID，立即生效）或 "request"（我向 TargetUserID 申请借调，需对方同意）
	Direction    string                `json:"direction"`
	TargetUserID int64                 `json:"target_user_id"`
	AmountPct    float64               `json:"amount_pct"`
	Kind         TeamQuotaTransferKind `json:"kind"` // "gift" | "loan"
	Note         string                `json:"note"`
}

// RespondTeamQuotaTransferInput 审批或撤回划转入参。
type RespondTeamQuotaTransferInput struct {
	Action string `json:"action"` // "accept" | "reject" | "cancel"
}

// UpdateTeamQuotaSharePrefInput 成员更新闲置共享开关入参。
type UpdateTeamQuotaSharePrefInput struct {
	ShareIdleEnabled bool    `json:"share_idle_enabled"`
	ReservePct       float64 `json:"reserve_pct"`
}

// AdminAdjustTeamQuotaTransferInput 管理员直接划转成员额度入参。
type AdminAdjustTeamQuotaTransferInput struct {
	FromUserID int64                 `json:"from_user_id"`
	ToUserID   int64                 `json:"to_user_id"`
	AmountPct  float64               `json:"amount_pct"`
	Kind       TeamQuotaTransferKind `json:"kind"`
	Note       string                `json:"note"`
}

// TeamQuotaRepository 车队额度数据访问接口。
type TeamQuotaRepository interface {
	InsertSample(ctx context.Context, sample *TeamQuotaSample) error
	GetLatestSample(ctx context.Context, accountID, epochID int64) (*TeamQuotaSample, error)
	ListSamplesByEpoch(ctx context.Context, accountID, epochID int64, limit int) ([]TeamQuotaSample, error)
	ListDistinctCycleKeysBefore(ctx context.Context, accountID, epochID int64, currentCycleKey string, limit int) ([]string, error)

	ListActiveUsers(ctx context.Context) ([]TeamQuotaMemberUser, error)
	QueryUserModelUsage(ctx context.Context, accountID int64, from, to time.Time) ([]TeamQuotaUserModelUsage, error)
	QueryUserTrendBuckets(ctx context.Context, accountID int64, from, to time.Time, granularity string) ([]TeamQuotaTrendBucketRow, error)
	QueryIntervalModelSpend(ctx context.Context, accountID int64, from, to time.Time) ([]TeamQuotaIntervalModelSpend, error)

	ListTransfersByCycles(ctx context.Context, cycleKeys []string) ([]TeamQuotaTransfer, error)
	ListPendingIncomingTransfers(ctx context.Context, userID int64, cycleKey string) ([]TeamQuotaTransfer, error)
	ListLoansToRepay(ctx context.Context, prevCycleKey string) ([]TeamQuotaTransfer, error)
	GetTransferByID(ctx context.Context, id int64) (*TeamQuotaTransfer, error)
	CreateTransfer(ctx context.Context, transfer *TeamQuotaTransfer) error
	UpdateTransferStatus(ctx context.Context, id int64, expectedStatus, nextStatus TeamQuotaTransferStatus, respondedAt time.Time) (bool, error)

	ListMemberPrefs(ctx context.Context) (map[int64]TeamQuotaMemberPref, error)
	UpsertMemberPref(ctx context.Context, pref TeamQuotaMemberPref) error
}
