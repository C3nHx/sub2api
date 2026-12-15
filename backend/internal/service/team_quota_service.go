package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

var teamQuotaLiveHook atomic.Pointer[func(accountID int64, updates map[string]any)]

// notifyTeamQuotaUsageSnapshot 在实时流量或探测更新账号 Codex 额度快照后非阻塞触发车队额度采样。
func notifyTeamQuotaUsageSnapshot(accountID int64, updates map[string]any) {
	if accountID <= 0 || len(updates) == 0 {
		return
	}
	hook := teamQuotaLiveHook.Load()
	if hook == nil || *hook == nil {
		return
	}
	(*hook)(accountID, updates)
}

type teamQuotaEvalSnapshot struct {
	Config                TeamQuotaConfig
	Account               *TeamQuotaAccountView
	MembersByID           map[int64]*TeamQuotaMemberRow
	MembersOrdered        []TeamQuotaMemberRow
	IdlePool              TeamQuotaIdlePoolSummary
	EffectiveMap          map[string]float64
	CycleCalibrationScale float64
	Fit                   *TeamQuotaFitReport
	Transfers             []TeamQuotaTransfer
	LoansToRepay          []TeamQuotaTransfer
	PrevCycleKey          string
	ComputedAt            time.Time
}

// TeamQuotaService 实现原位内生的车队额度服务：
// - 自动发现活跃 OpenAI OAuth 主账号（告别 account-5 硬编码）
// - 实时/定时采集 7d 有效周窗口样本（过滤 24h 图片桥瞬态窗口）
// - 按订阅纪元（Epoch）执行滚动窗口 NNLS 模型系数拟合与新模型告警
// - 支持观察 / 尾部防垄断 / 均分+P2P 借调+闲置共享三档渐进控制模式
type TeamQuotaService struct {
	settingRepo  SettingRepository
	accountRepo  AccountRepository
	quotaService *OpenAIQuotaService
	repo         TeamQuotaRepository

	mu                    sync.RWMutex
	wishMu                sync.Mutex
	evalCache             *teamQuotaEvalSnapshot
	fitCache              *TeamQuotaFitReport
	fitCacheEpochKey      string
	fitCacheAt            time.Time
	lastManualRefresh     time.Time
	lastResetCreditsProbe time.Time
	refreshSF             singleflight.Group

	stopCh   chan struct{}
	stopOnce sync.Once
	nowFn    func() time.Time
}

// NewTeamQuotaService 创建车队额度服务。
func NewTeamQuotaService(
	settingRepo SettingRepository,
	accountRepo AccountRepository,
	quotaService *OpenAIQuotaService,
	repo TeamQuotaRepository,
) *TeamQuotaService {
	return &TeamQuotaService{
		settingRepo:  settingRepo,
		accountRepo:  accountRepo,
		quotaService: quotaService,
		repo:         repo,
		stopCh:       make(chan struct{}),
		nowFn:        time.Now,
	}
}

// Start 注册实时流量采样回调并启动后台轻量周期采样器。
func (s *TeamQuotaService) Start() {
	if s == nil {
		return
	}
	fn := func(accountID int64, updates map[string]any) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			s.handleLiveSnapshotUpdate(ctx, accountID, updates)
		}()
	}
	teamQuotaLiveHook.Store(&fn)

	go s.runBackgroundSampler()
}

// Stop 优雅停止后台采样器。
func (s *TeamQuotaService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
}

func (s *TeamQuotaService) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn().UTC()
	}
	return time.Now().UTC()
}

func (s *TeamQuotaService) invalidateCaches() {
	s.mu.Lock()
	s.evalCache = nil
	s.fitCache = nil
	s.fitCacheAt = time.Time{}
	s.mu.Unlock()
}

func (s *TeamQuotaService) invalidateEvalCacheOnly() {
	s.mu.Lock()
	s.evalCache = nil
	s.mu.Unlock()
}

func (s *TeamQuotaService) runBackgroundSampler() {
	// 启动后延迟 30 秒做首次检查，避免与启动迁移争抢连接
	select {
	case <-time.After(30 * time.Second):
	case <-s.stopCh:
		return
	}
	s.safePollOnce()

	ticker := time.NewTicker(teamQuotaPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.safePollOnce()
		case <-s.stopCh:
			return
		}
	}
}

func (s *TeamQuotaService) safePollOnce() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled || s.accountRepo == nil || s.repo == nil {
		return
	}
	acc, err := s.resolvePrimaryAccount(ctx, cfg)
	if err != nil || acc == nil {
		return
	}

	view := buildTeamQuotaAccountView(acc, s.now())
	// 若快照陈旧超过阈值，或可用重置卡尚未拉取/超过 30 分钟未更新，主动只读探测一次 /wham/usage + reset-credits
	now := s.now()
	s.mu.RLock()
	resetCreditsStale := view.ResetCredits == nil || s.lastResetCreditsProbe.IsZero() || now.Sub(s.lastResetCreditsProbe) >= teamQuotaResetCreditsProbeInterval
	s.mu.RUnlock()
	stale := view.UpdatedAt == nil || now.Sub(*view.UpdatedAt) >= teamQuotaAutoProbeStaleThreshold
	if (stale || resetCreditsStale) && s.quotaService != nil {
		if usage, qErr := s.quotaService.QueryUsage(ctx, acc.ID); qErr == nil && usage != nil {
			s.persistQuotaUsageSnapshot(ctx, acc, usage, now)
			view = buildTeamQuotaAccountView(acc, now)
		}
	}
	s.recordSampleFromAccountView(ctx, &cfg, view)
}

func (s *TeamQuotaService) handleLiveSnapshotUpdate(ctx context.Context, accountID int64, updates map[string]any) {
	if s == nil || s.repo == nil || s.accountRepo == nil {
		return
	}
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled {
		return
	}
	acc, err := s.resolvePrimaryAccount(ctx, cfg)
	if err != nil || acc == nil || acc.ID != accountID {
		return
	}

	// 检查本次更新是否包含合法的 7d 窗口
	winMins := parseIntFromAny(updates["codex_7d_window_minutes"])
	if winMins > 0 && !IsValidWeeklyWindowMinutes(winMins) {
		return
	}

	merged := *acc
	merged.Extra = cloneExtraMap(acc.Extra)
	mergeAccountExtra(&merged, updates)
	view := buildTeamQuotaAccountView(&merged, s.now())
	s.recordSampleFromAccountView(ctx, &cfg, view)
}

// loadConfig 从 settings 读取车队额度配置；缺失时返回默认观察模式配置。
func (s *TeamQuotaService) loadConfig(ctx context.Context) TeamQuotaConfig {
	def := DefaultTeamQuotaConfig()
	if s == nil || s.settingRepo == nil {
		return def
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyTeamQuotaConfig)
	if err != nil || strings.TrimSpace(raw) == "" {
		return def
	}
	cfg := def
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return def
	}
	return cfg.Normalize()
}

func (s *TeamQuotaService) saveConfig(ctx context.Context, cfg TeamQuotaConfig) error {
	if s == nil || s.settingRepo == nil {
		return fmt.Errorf("team quota setting repository is nil")
	}
	normalized := cfg.Normalize()
	raw, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	if err := s.settingRepo.Set(ctx, SettingKeyTeamQuotaConfig, string(raw)); err != nil {
		return err
	}
	s.invalidateCaches()
	return nil
}

// GetConfig 返回规范化后的当前配置（供管理端调用）。
func (s *TeamQuotaService) GetAdminConfig(ctx context.Context, adminUserID int64) (*TeamQuotaAdminConfigResponse, error) {
	cfg := s.loadConfig(ctx)
	accounts, err := s.listCandidateAccounts(ctx)
	if err != nil {
		return nil, err
	}
	users, err := s.repo.ListActiveUsers(ctx)
	if err != nil {
		return nil, err
	}

	var resolvedID int64
	if primary, pErr := s.resolvePrimaryAccount(ctx, cfg); pErr == nil && primary != nil {
		resolvedID = primary.ID
	}

	overview, _ := s.GetOverview(ctx, adminUserID, true)
	return &TeamQuotaAdminConfigResponse{
		Config:            cfg,
		ResolvedAccountID: resolvedID,
		Accounts:          accounts,
		Users:             users,
		Overview:          overview,
	}, nil
}

// UpdateAdminConfig 更新车队额度策略配置并立即刷新内存缓存。
func (s *TeamQuotaService) UpdateAdminConfig(ctx context.Context, adminUserID int64, input UpdateTeamQuotaConfigInput) (*TeamQuotaAdminConfigResponse, error) {
	cfg := s.loadConfig(ctx)
	if input.Enabled != nil {
		cfg.Enabled = *input.Enabled
	}
	if input.Mode != nil {
		cfg.Mode = *input.Mode
	}
	if input.AccountID != nil {
		cfg.AccountID = *input.AccountID
	}
	if input.EpochLabel != nil {
		cfg.EpochLabel = strings.TrimSpace(*input.EpochLabel)
	}
	if input.RollingCycles != nil {
		cfg.RollingCycles = *input.RollingCycles
	}
	if input.TailGuardThresholdPct != nil {
		cfg.TailGuardThresholdPct = *input.TailGuardThresholdPct
	}
	if input.TailReleaseHours != nil {
		cfg.TailReleaseHours = *input.TailReleaseHours
	}
	if input.MaxBorrowAdvancePct != nil {
		cfg.MaxBorrowAdvancePct = *input.MaxBorrowAdvancePct
	}
	if input.ProtectedModelPatterns != nil {
		cfg.ProtectedModelPatterns = input.ProtectedModelPatterns
	}
	if input.FallbackPctPerUSD != nil {
		cfg.FallbackPctPerUSD = *input.FallbackPctPerUSD
	}
	if input.ModelWeightsOverride != nil {
		cfg.ModelWeightsOverride = input.ModelWeightsOverride
	}
	if input.NewModelAlertUSD != nil {
		cfg.NewModelAlertUSD = *input.NewModelAlertUSD
	}
	if input.MemberShares != nil {
		cfg.MemberShares = input.MemberShares
	}
	if input.ExcludedUserIDs != nil {
		cfg.ExcludedUserIDs = input.ExcludedUserIDs
	}
	if input.ShowMemberEmails != nil {
		cfg.ShowMemberEmails = *input.ShowMemberEmails
	}
	if input.HardBlockNoFallback != nil {
		cfg.HardBlockNoFallback = *input.HardBlockNoFallback
	}

	if err := s.saveConfig(ctx, cfg); err != nil {
		return nil, err
	}
	return s.GetAdminConfig(ctx, adminUserID)
}

// ResetEpoch 手动开启新的拟合纪元（用于 Pro 200 降档至 Pro 100 等 plan_type 字符串不变但容量变更的场景）。
func (s *TeamQuotaService) ResetEpoch(ctx context.Context, adminUserID int64, input ResetTeamQuotaEpochInput) (*TeamQuotaAdminConfigResponse, error) {
	cfg := s.loadConfig(ctx)
	now := s.now()
	cfg.CurrentEpoch++
	label := strings.TrimSpace(input.Label)
	if label == "" {
		label = fmt.Sprintf("纪元 #%d (%s)", cfg.CurrentEpoch, now.Format("2006-01-02"))
	}
	cfg.EpochLabel = label
	cfg.EpochStartedAt = &now
	if input.ClearWeightOverrides {
		cfg.ModelWeightsOverride = map[string]float64{}
	}
	if err := s.saveConfig(ctx, cfg); err != nil {
		return nil, err
	}
	// 立即采一条新纪元基准样本
	if acc, err := s.resolvePrimaryAccount(ctx, cfg); err == nil && acc != nil {
		view := buildTeamQuotaAccountView(acc, now)
		s.recordSampleFromAccountView(ctx, &cfg, view)
	}
	return s.GetAdminConfig(ctx, adminUserID)
}

// RefreshNow 主动刷新上游 /wham/usage 快照并重算拟合（带短冷却与 singleflight 保护）。
func (s *TeamQuotaService) RefreshNow(ctx context.Context, userID int64, isAdmin bool, force bool) (*TeamQuotaOverviewResponse, error) {
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled && !isAdmin {
		return nil, ErrTeamQuotaDisabled
	}

	s.mu.RLock()
	cooldownActive := !force && !isAdmin && !s.lastManualRefresh.IsZero() && s.now().Sub(s.lastManualRefresh) < teamQuotaRefreshCooldown
	s.mu.RUnlock()

	if !cooldownActive {
		_, err, _ := s.refreshSF.Do("team-quota-refresh", func() (any, error) {
			acc, aErr := s.resolvePrimaryAccount(ctx, cfg)
			if aErr != nil || acc == nil {
				return nil, aErr
			}
			now := s.now()
			if s.quotaService != nil {
				if usage, qErr := s.quotaService.QueryUsage(ctx, acc.ID); qErr == nil && usage != nil {
					s.persistQuotaUsageSnapshot(ctx, acc, usage, now)
				}
			}
			view := buildTeamQuotaAccountView(acc, now)
			s.recordSampleFromAccountView(ctx, &cfg, view)
			s.mu.Lock()
			s.lastManualRefresh = now
			s.mu.Unlock()
			s.invalidateCaches()
			return nil, nil
		})
		if err != nil {
			slog.Warn("team_quota: manual refresh warning", "err", err)
		}
	}

	return s.GetOverview(ctx, userID, isAdmin)
}

// CheckRequestAdmission 网关实时准入判定：
// - 观察模式（observe）或非 OpenAI 平台直接放行；
// - 保底模型（命中 ProtectedModelPatterns）直接放行；
// - 尾部防垄断 / 均分模式使用 10 秒内存快照毫秒级校验，DB 异常时 fail-open 避免误伤主链路。
func (s *TeamQuotaService) CheckRequestAdmission(ctx context.Context, userID int64, platform string, reqModel string) (*TeamQuotaDecision, error) {
	if s == nil || userID <= 0 || platform != PlatformOpenAI {
		return &TeamQuotaDecision{Allowed: true, Mode: TeamQuotaModeObserve}, nil
	}

	snap, err := s.getOrBuildEvalSnapshot(ctx)
	if err != nil || snap == nil {
		// 故障降级为 fail-open，绝不因统计/配置查询异常阻塞正常转发
		return &TeamQuotaDecision{Allowed: true, Mode: TeamQuotaModeObserve}, nil
	}
	cfg := snap.Config
	if !cfg.Enabled || cfg.Mode == TeamQuotaModeObserve {
		return &TeamQuotaDecision{Allowed: true, Mode: TeamQuotaModeObserve}, nil
	}
	if cfg.IsProtectedModel(reqModel) {
		return &TeamQuotaDecision{
			Allowed:          true,
			Mode:             cfg.Mode,
			FallbackPatterns: cfg.ProtectedModelPatterns,
		}, nil
	}

	member, ok := snap.MembersByID[userID]
	if !ok || member == nil || member.Excluded {
		return &TeamQuotaDecision{Allowed: true, Mode: cfg.Mode}, nil
	}

	globalUsed := 0.0
	if snap.Account != nil {
		globalUsed = snap.Account.Used7dPercent
	}

	fallbackHint := "配置的保底模型"
	if len(cfg.ProtectedModelPatterns) > 0 {
		fallbackHint = strings.Join(cfg.ProtectedModelPatterns, " / ")
	}

	switch cfg.Mode {
	case TeamQuotaModeTailGuard:
		if globalUsed < cfg.TailGuardThresholdPct {
			return &TeamQuotaDecision{
				Allowed:          true,
				Mode:             cfg.Mode,
				UserUsedPct:      member.CycleUsedPct,
				UserEffectivePct: member.EffectiveLimitPct,
				GlobalUsedPct:    globalUsed,
			}, nil
		}
		if member.CycleUsedPct < member.EffectiveLimitPct {
			return &TeamQuotaDecision{
				Allowed:          true,
				Mode:             cfg.Mode,
				UserUsedPct:      member.CycleUsedPct,
				UserEffectivePct: member.EffectiveLimitPct,
				GlobalUsedPct:    globalUsed,
			}, nil
		}
		return &TeamQuotaDecision{
			Allowed:          false,
			Mode:             cfg.Mode,
			UserUsedPct:      member.CycleUsedPct,
			UserEffectivePct: member.EffectiveLimitPct,
			GlobalUsedPct:    globalUsed,
			FallbackPatterns: cfg.ProtectedModelPatterns,
			Reason: fmt.Sprintf(
				"车队尾部保护已激活（全站 7d 已用 %.1f%% >= 阈值 %.0f%%），您本周期已用 %.1f%% / %.1f%%。请切换至保底模型（%s）或前往「车队额度」页向队友借调。",
				globalUsed, cfg.TailGuardThresholdPct, member.CycleUsedPct, member.EffectiveLimitPct, fallbackHint,
			),
		}, nil

	case TeamQuotaModeEqual:
		if member.CycleUsedPct < member.EffectiveLimitPct {
			return &TeamQuotaDecision{
				Allowed:          true,
				Mode:             cfg.Mode,
				UserUsedPct:      member.CycleUsedPct,
				UserEffectivePct: member.EffectiveLimitPct,
				GlobalUsedPct:    globalUsed,
			}, nil
		}
		// 超额后若存在可用闲置共享池且全站未打穿（<98%），允许顺延借用共享池
		if snap.IdlePool.RemainingPoolPct > 0.05 && globalUsed < 98.0 {
			return &TeamQuotaDecision{
				Allowed:          true,
				Mode:             cfg.Mode,
				UserUsedPct:      member.CycleUsedPct,
				UserEffectivePct: member.EffectiveLimitPct,
				GlobalUsedPct:    globalUsed,
			}, nil
		}
		return &TeamQuotaDecision{
			Allowed:          false,
			Mode:             cfg.Mode,
			UserUsedPct:      member.CycleUsedPct,
			UserEffectivePct: member.EffectiveLimitPct,
			GlobalUsedPct:    globalUsed,
			FallbackPatterns: cfg.ProtectedModelPatterns,
			Reason: fmt.Sprintf(
				"您本周期车队额度已用尽（%.1f%% / %.1f%%），当前无可用闲置共享额度。请切换至保底模型（%s）或前往「车队额度」页向队友借调。",
				member.CycleUsedPct, member.EffectiveLimitPct, fallbackHint,
			),
		}, nil
	}

	return &TeamQuotaDecision{Allowed: true, Mode: cfg.Mode}, nil
}

// GetOverview 返回用户端完整的「车队额度」总览响应（默认隐藏已排除成员，自动处理邮箱隐私脱敏）。
func (s *TeamQuotaService) GetOverview(ctx context.Context, viewerUserID int64, isAdmin bool) (*TeamQuotaOverviewResponse, error) {
	return s.GetOverviewWithOptions(ctx, viewerUserID, isAdmin, false)
}

// GetOverviewWithOptions 支持管理员按需展示被排除成员。
func (s *TeamQuotaService) GetOverviewWithOptions(ctx context.Context, viewerUserID int64, isAdmin bool, includeExcluded bool) (*TeamQuotaOverviewResponse, error) {
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled && !isAdmin {
		return nil, ErrTeamQuotaDisabled
	}
	snap, err := s.getOrBuildEvalSnapshot(ctx)
	if err != nil {
		return nil, err
	}

	showEmails := isAdmin || cfg.ShowMemberEmails
	showExcluded := isAdmin && includeExcluded
	labelByID := make(map[int64]string, len(snap.MembersOrdered))
	members := make([]TeamQuotaMemberRow, 0, len(snap.MembersOrdered))
	var me *TeamQuotaMemberRow
	excludedHidden := 0

	aliasSeq := 0
	for _, row := range snap.MembersOrdered {
		cloned := row
		cloned.IsMe = row.UserID == viewerUserID
		if !cloned.Excluded {
			aliasSeq++
		}
		if !showEmails && !cloned.IsMe {
			if cloned.Excluded {
				cloned.DisplayName = "非车队账号"
			} else {
				cloned.DisplayName = fmt.Sprintf("成员 #%d", aliasSeq)
			}
			cloned.Email = ""
		}
		labelByID[cloned.UserID] = cloned.DisplayName
		if cloned.IsMe {
			copyRow := cloned
			me = &copyRow
		}
		if cloned.Excluded && !showExcluded {
			excludedHidden++
			continue
		}
		members = append(members, cloned)
	}

	decorateTransfers := func(src []TeamQuotaTransfer) []TeamQuotaTransfer {
		out := make([]TeamQuotaTransfer, 0, len(src))
		for _, t := range src {
			item := t
			if lbl, ok := labelByID[t.FromUserID]; ok {
				item.FromLabel = lbl
			} else {
				item.FromLabel = fmt.Sprintf("用户 #%d", t.FromUserID)
			}
			if lbl, ok := labelByID[t.ToUserID]; ok {
				item.ToLabel = lbl
			} else {
				item.ToLabel = fmt.Sprintf("用户 #%d", t.ToUserID)
			}
			out = append(out, item)
		}
		return out
	}

	allTransfers := decorateTransfers(snap.Transfers)
	pendingIncoming := make([]TeamQuotaTransfer, 0)
	for _, t := range allTransfers {
		if t.Status == TeamQuotaTransferStatusPending && t.FromUserID == viewerUserID {
			pendingIncoming = append(pendingIncoming, t)
		}
	}

	tailGuardActive := cfg.Mode == TeamQuotaModeTailGuard && snap.Account != nil && snap.Account.Used7dPercent >= cfg.TailGuardThresholdPct
	cycleKey := ""
	if snap.Account != nil {
		cycleKey = snap.Account.CycleKey
	}
	resetWish := s.loadResetWishState(ctx, cycleKey, viewerUserID)

	return &TeamQuotaOverviewResponse{
		Enabled:                cfg.Enabled,
		Mode:                   cfg.Mode,
		TailGuardThresholdPct:  cfg.TailGuardThresholdPct,
		TailGuardActive:        tailGuardActive,
		ProtectedModelPatterns: cfg.ProtectedModelPatterns,
		MaxBorrowAdvancePct:    cfg.MaxBorrowAdvancePct,
		IsAdmin:                isAdmin,
		Account:                snap.Account,
		ResetWish:              resetWish,
		Me:                     me,
		Members:                members,
		ExcludedHiddenCount:    excludedHidden,
		IdlePool:               snap.IdlePool,
		PendingIncoming:        pendingIncoming,
		Transfers:              allTransfers,
		Fit:                    snap.Fit,
		GeneratedAt:            s.now(),
	}, nil
}

// CreateTransfer 成员发起点对点赠送/借出（direction="send"，立即生效）或申请借调（direction="request"，等待出借人同意）。
func (s *TeamQuotaService) CreateTransfer(ctx context.Context, actorUserID int64, input CreateTeamQuotaTransferInput) (*TeamQuotaTransfer, error) {
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled {
		return nil, ErrTeamQuotaDisabled
	}

	direction := strings.ToLower(strings.TrimSpace(input.Direction))
	if direction != "send" && direction != "request" {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "direction must be send or request"})
	}
	kind := input.Kind
	if kind != TeamQuotaTransferKindGift && kind != TeamQuotaTransferKindLoan {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "kind must be gift or loan"})
	}
	amount := teamQuotaRoundTo(input.AmountPct, 2)
	if amount < 0.5 || amount > 100 {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "amount_pct must be between 0.5 and 100"})
	}
	if input.TargetUserID <= 0 || input.TargetUserID == actorUserID {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "target_user_id must be another active member"})
	}

	snap, err := s.buildEvalSnapshotFresh(ctx)
	if err != nil {
		return nil, err
	}
	if snap.Account == nil || snap.Account.CycleKey == "" {
		return nil, ErrTeamQuotaNoAccount
	}

	var fromID, toID int64
	var status TeamQuotaTransferStatus
	var respondedAt *time.Time
	now := s.now()

	if direction == "send" {
		fromID = actorUserID
		toID = input.TargetUserID
		status = TeamQuotaTransferStatusAccepted
		respondedAt = &now
	} else {
		fromID = input.TargetUserID
		toID = actorUserID
		status = TeamQuotaTransferStatusPending
	}

	fromMember := snap.MembersByID[fromID]
	toMember := snap.MembersByID[toID]
	if fromMember == nil || toMember == nil || fromMember.Excluded || toMember.Excluded {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "both users must be active team members"})
	}

	if err := validateTransferCapacity(cfg, snap, fromMember, toMember, amount, kind); err != nil {
		return nil, err
	}

	repayCycleKey := ""
	if kind == TeamQuotaTransferKindLoan && snap.Account.Reset7dAt != nil {
		repayCycleKey = BuildTeamQuotaCycleKey(snap.Account.Reset7dAt.Add(teamQuotaCycleDuration))
	}

	note := strings.TrimSpace(input.Note)
	if len([]rune(note)) > 200 {
		note = string([]rune(note)[:200])
	}

	rec := &TeamQuotaTransfer{
		CycleKey:      snap.Account.CycleKey,
		FromUserID:    fromID,
		ToUserID:      toID,
		AmountPct:     amount,
		Kind:          kind,
		Status:        status,
		InitiatedBy:   actorUserID,
		RepayCycleKey: repayCycleKey,
		Note:          note,
		RespondedAt:   respondedAt,
	}
	if err := s.repo.CreateTransfer(ctx, rec); err != nil {
		return nil, err
	}
	s.invalidateEvalCacheOnly()
	return rec, nil
}

// RespondTransfer 出借人同意/拒绝待处理借调，或发起人撤回自己的待处理申请。
func (s *TeamQuotaService) RespondTransfer(ctx context.Context, actorUserID int64, isAdmin bool, transferID int64, input RespondTeamQuotaTransferInput) (*TeamQuotaTransfer, error) {
	action := strings.ToLower(strings.TrimSpace(input.Action))
	if action != "accept" && action != "reject" && action != "cancel" {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "action must be accept, reject or cancel"})
	}

	rec, err := s.repo.GetTransferByID(ctx, transferID)
	if err != nil {
		return nil, err
	}
	if rec.Status != TeamQuotaTransferStatusPending {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "transfer is no longer pending"})
	}

	var nextStatus TeamQuotaTransferStatus
	switch action {
	case "accept":
		if rec.FromUserID != actorUserID && !isAdmin {
			return nil, ErrTeamQuotaForbidden
		}
		// 同意前重新校验当前周期出借人剩余额度与借入人下周期预支上限
		snap, sErr := s.buildEvalSnapshotFresh(ctx)
		if sErr != nil {
			return nil, sErr
		}
		if snap.Account == nil || rec.CycleKey != snap.Account.CycleKey {
			return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "transfer belongs to an expired cycle"})
		}
		fromMember := snap.MembersByID[rec.FromUserID]
		toMember := snap.MembersByID[rec.ToUserID]
		if fromMember == nil || toMember == nil {
			return nil, ErrTeamQuotaInvalidTransfer
		}
		if vErr := validateTransferCapacity(snap.Config, snap, fromMember, toMember, rec.AmountPct, rec.Kind); vErr != nil {
			return nil, vErr
		}
		nextStatus = TeamQuotaTransferStatusAccepted
	case "reject":
		if rec.FromUserID != actorUserID && !isAdmin {
			return nil, ErrTeamQuotaForbidden
		}
		nextStatus = TeamQuotaTransferStatusRejected
	case "cancel":
		if rec.InitiatedBy != actorUserID && !isAdmin {
			return nil, ErrTeamQuotaForbidden
		}
		nextStatus = TeamQuotaTransferStatusCancelled
	}

	now := s.now()
	updated, err := s.repo.UpdateTransferStatus(ctx, rec.ID, TeamQuotaTransferStatusPending, nextStatus, now)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{"detail": "transfer already processed"})
	}
	rec.Status = nextStatus
	rec.RespondedAt = &now
	rec.UpdatedAt = now
	s.invalidateEvalCacheOnly()
	return rec, nil
}

// AdminAdjustTransfer 管理员在本周期直接调整两位成员之间的额度。
func (s *TeamQuotaService) AdminAdjustTransfer(ctx context.Context, adminUserID int64, input AdminAdjustTeamQuotaTransferInput) (*TeamQuotaTransfer, error) {
	if input.FromUserID <= 0 || input.ToUserID <= 0 || input.FromUserID == input.ToUserID {
		return nil, ErrTeamQuotaInvalidTransfer
	}
	amount := teamQuotaRoundTo(input.AmountPct, 2)
	if amount < 0.5 || amount > 100 {
		return nil, ErrTeamQuotaInvalidTransfer
	}
	kind := input.Kind
	if kind != TeamQuotaTransferKindGift && kind != TeamQuotaTransferKindLoan {
		kind = TeamQuotaTransferKindGift
	}
	snap, err := s.buildEvalSnapshotFresh(ctx)
	if err != nil {
		return nil, err
	}
	if snap.Account == nil || snap.Account.CycleKey == "" {
		return nil, ErrTeamQuotaNoAccount
	}
	repayCycleKey := ""
	if kind == TeamQuotaTransferKindLoan && snap.Account.Reset7dAt != nil {
		repayCycleKey = BuildTeamQuotaCycleKey(snap.Account.Reset7dAt.Add(teamQuotaCycleDuration))
	}
	now := s.now()
	rec := &TeamQuotaTransfer{
		CycleKey:      snap.Account.CycleKey,
		FromUserID:    input.FromUserID,
		ToUserID:      input.ToUserID,
		AmountPct:     amount,
		Kind:          kind,
		Status:        TeamQuotaTransferStatusAccepted,
		InitiatedBy:   adminUserID,
		RepayCycleKey: repayCycleKey,
		Note:          strings.TrimSpace(input.Note),
		RespondedAt:   &now,
	}
	if err := s.repo.CreateTransfer(ctx, rec); err != nil {
		return nil, err
	}
	s.invalidateEvalCacheOnly()
	return rec, nil
}

// UpdateSharePreference 成员更新自己的闲置共享开关与保留下限。
func (s *TeamQuotaService) UpdateSharePreference(ctx context.Context, userID int64, input UpdateTeamQuotaSharePrefInput) (*TeamQuotaMemberPref, error) {
	if userID <= 0 {
		return nil, ErrTeamQuotaForbidden
	}
	reserve := teamQuotaRoundTo(input.ReservePct, 2)
	if math.IsNaN(reserve) || reserve < 0 {
		reserve = 0
	}
	if reserve > 100 {
		reserve = 100
	}
	pref := TeamQuotaMemberPref{
		UserID:           userID,
		ShareIdleEnabled: input.ShareIdleEnabled,
		ReservePct:       reserve,
		UpdatedAt:        s.now(),
	}
	if err := s.repo.UpsertMemberPref(ctx, pref); err != nil {
		return nil, err
	}
	s.invalidateEvalCacheOnly()
	return &pref, nil
}

func validateTransferCapacity(
	cfg TeamQuotaConfig,
	snap *teamQuotaEvalSnapshot,
	fromMember, toMember *TeamQuotaMemberRow,
	amount float64,
	kind TeamQuotaTransferKind,
) error {
	if fromMember.RemainingPct+0.01 < amount {
		return ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{
			"detail": fmt.Sprintf("出借方当前可用余额仅剩 %.1f%%，不足以划转 %.1f%%", fromMember.RemainingPct, amount),
		})
	}
	if kind == TeamQuotaTransferKindLoan && cfg.MaxBorrowAdvancePct >= 0 {
		// 统计借入方在本周期已生效的借调总额，防止下周期负债滚雪球
		var alreadyBorrowed float64
		for _, t := range snap.Transfers {
			if t.Status == TeamQuotaTransferStatusAccepted &&
				t.Kind == TeamQuotaTransferKindLoan &&
				t.ToUserID == toMember.UserID {
				alreadyBorrowed += t.AmountPct
			}
		}
		if alreadyBorrowed+amount > cfg.MaxBorrowAdvancePct+0.01 {
			return ErrTeamQuotaInvalidTransfer.WithMetadata(map[string]string{
				"detail": fmt.Sprintf(
					"借入方本周期累计借调上限为 %.1f%%（当前已借 %.1f%%，本次申请 %.1f%%）",
					cfg.MaxBorrowAdvancePct, alreadyBorrowed, amount,
				),
			})
		}
	}
	return nil
}

func (s *TeamQuotaService) getOrBuildEvalSnapshot(ctx context.Context) (*teamQuotaEvalSnapshot, error) {
	s.mu.RLock()
	cached := s.evalCache
	s.mu.RUnlock()
	if cached != nil && s.now().Sub(cached.ComputedAt) < teamQuotaDecisionCacheTTL {
		return cached, nil
	}
	return s.buildEvalSnapshotFresh(ctx)
}

func (s *TeamQuotaService) buildEvalSnapshotFresh(ctx context.Context) (*teamQuotaEvalSnapshot, error) {
	now := s.now()
	cfg := s.loadConfig(ctx)

	acc, err := s.resolvePrimaryAccount(ctx, cfg)
	if err != nil {
		return nil, err
	}

	var accView *TeamQuotaAccountView
	if acc != nil {
		accView = buildTeamQuotaAccountView(acc, now)
		// 检测 plan_type 变更（如 pro -> plus）时自动开启新纪元
		if accView.PlanType != "" && cfg.LastPlanType != "" && !strings.EqualFold(accView.PlanType, cfg.LastPlanType) {
			cfg.CurrentEpoch++
			cfg.EpochLabel = fmt.Sprintf("%s (自动切换)", accView.PlanType)
			cfg.EpochStartedAt = &now
			cfg.LastPlanType = accView.PlanType
			_ = s.saveConfig(ctx, cfg)
		} else if accView.PlanType != "" && cfg.LastPlanType == "" {
			cfg.LastPlanType = accView.PlanType
			_ = s.saveConfig(ctx, cfg)
		}
	}

	users, err := s.repo.ListActiveUsers(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := s.repo.ListMemberPrefs(ctx)
	if err != nil {
		prefs = map[int64]TeamQuotaMemberPref{}
	}

	var cycleUsage, todayUsage []TeamQuotaUserModelUsage
	currentCycleModelSpend := make(map[string]float64)
	if accView != nil {
		if rows, uErr := s.repo.QueryUserModelUsage(ctx, accView.ID, accView.CycleStartedAt, now.Add(time.Minute)); uErr == nil {
			cycleUsage = rows
			for _, r := range rows {
				currentCycleModelSpend[strings.ToLower(strings.TrimSpace(r.Model))] += r.TotalCost
			}
		}
		shanghaiLoc, locErr := time.LoadLocation("Asia/Shanghai")
		if locErr != nil {
			shanghaiLoc = time.FixedZone("CST", 8*3600)
		}
		nowCN := now.In(shanghaiLoc)
		todayStart := time.Date(nowCN.Year(), nowCN.Month(), nowCN.Day(), 0, 0, 0, 0, shanghaiLoc).UTC()
		if rows, uErr := s.repo.QueryUserModelUsage(ctx, accView.ID, todayStart, now.Add(time.Minute)); uErr == nil {
			todayUsage = rows
		}
	}

	// 计算或命中缓存的滚动纪元拟合报告
	var fitReport *TeamQuotaFitReport
	if accView != nil {
		fitReport = s.getOrComputeFitReport(ctx, cfg, accView.ID, currentCycleModelSpend, now)
	}

	effectiveWeights := make(map[string]float64)
	if fitReport != nil {
		for _, m := range fitReport.Models {
			effectiveWeights[m.Model] = m.PctPerUSD
		}
	}
	for m, w := range cfg.ModelWeightsOverride {
		effectiveWeights[strings.ToLower(strings.TrimSpace(m))] = w
	}

	// 查询本周期划转 + 上周期需自动归还的借调
	var transfers []TeamQuotaTransfer
	var loansToRepay []TeamQuotaTransfer
	var prevCycleKey string
	if accView != nil && accView.CycleKey != "" {
		if tList, tErr := s.repo.ListTransfersByCycles(ctx, []string{accView.CycleKey}); tErr == nil {
			transfers = tList
		}
		// 确定上一个周期键：同时检查样本历史与 Reset7dAt - 7d，去重合并
		seenLoanID := make(map[int64]struct{})
		candidateKeys := make([]string, 0, 2)
		if accView.Reset7dAt != nil {
			candidateKeys = append(candidateKeys, BuildTeamQuotaCycleKey(accView.Reset7dAt.Add(-teamQuotaCycleDuration)))
		}
		if prevKeys, pErr := s.repo.ListDistinctCycleKeysBefore(ctx, accView.ID, cfg.CurrentEpoch, accView.CycleKey, 1); pErr == nil && len(prevKeys) > 0 {
			prevCycleKey = prevKeys[0]
			candidateKeys = append(candidateKeys, prevKeys[0])
		} else if len(candidateKeys) > 0 {
			prevCycleKey = candidateKeys[0]
		}
		for _, ck := range candidateKeys {
			if ck == "" || ck == accView.CycleKey {
				continue
			}
			if list, lErr := s.repo.ListLoansToRepay(ctx, ck); lErr == nil {
				for _, loan := range list {
					if loan.CycleKey == accView.CycleKey {
						continue
					}
					if _, dup := seenLoanID[loan.ID]; dup {
						continue
					}
					seenLoanID[loan.ID] = struct{}{}
					loansToRepay = append(loansToRepay, loan)
				}
			}
		}
		// 也按 repay_cycle_key 直接匹配当前周期键
		if list, lErr := s.repo.ListLoansToRepay(ctx, accView.CycleKey); lErr == nil {
			for _, loan := range list {
				if loan.CycleKey == accView.CycleKey {
					continue
				}
				if _, dup := seenLoanID[loan.ID]; dup {
					continue
				}
				seenLoanID[loan.ID] = struct{}{}
				loansToRepay = append(loansToRepay, loan)
			}
		}
	}

	// 计算每位活跃成员的基础份额（自定义份额优先，剩余百分比由未设自定义的活跃成员均分）
	excludedSet := make(map[int64]struct{}, len(cfg.ExcludedUserIDs))
	for _, uid := range cfg.ExcludedUserIDs {
		excludedSet[uid] = struct{}{}
	}
	var fixedShareSum float64
	var equalCount int
	for _, u := range users {
		if _, ex := excludedSet[u.ID]; ex {
			continue
		}
		if share, ok := cfg.MemberShares[u.ID]; ok {
			fixedShareSum += share
		} else {
			equalCount++
		}
	}
	remainingForEqual := math.Max(0, 100.0-fixedShareSum)
	defaultEqualShare := 0.0
	if equalCount > 0 {
		defaultEqualShare = remainingForEqual / float64(equalCount)
	}

	// 聚合划转净额与上周期借调自动归还项
	netTransfers := make(map[int64]float64)
	for _, t := range transfers {
		if t.Status != TeamQuotaTransferStatusAccepted {
			continue
		}
		netTransfers[t.FromUserID] -= t.AmountPct
		netTransfers[t.ToUserID] += t.AmountPct
	}
	loanCarryover := make(map[int64]float64)
	for _, loan := range loansToRepay {
		// 上周期 A 借给 B → 本周期 B 归还给 A
		loanCarryover[loan.FromUserID] += loan.AmountPct
		loanCarryover[loan.ToUserID] -= loan.AmountPct
	}

	// 聚合本周期和今日按用户的用量与模型明细
	cycleByUser := make(map[int64][]TeamQuotaUserModelUsage)
	for _, row := range cycleUsage {
		cycleByUser[row.UserID] = append(cycleByUser[row.UserID], row)
	}
	todayByUser := make(map[int64][]TeamQuotaUserModelUsage)
	for _, row := range todayUsage {
		todayByUser[row.UserID] = append(todayByUser[row.UserID], row)
	}

	tailReleaseActive := cfg.TailReleaseHours > 0 &&
		accView != nil && accView.Reset7dAt != nil &&
		accView.Reset7dAt.After(now) &&
		accView.Reset7dAt.Sub(now) <= time.Duration(cfg.TailReleaseHours)*time.Hour

	// 第一遍：按生效模型系数计算所有活跃用户的原始预估消耗（含被排除账号，因它们同样消耗上游 7d 额度）
	rawUserUsed := make([]float64, len(users))
	rawModelPcts := make([][]float64, len(users))
	var totalRawUsed, totalPaidSpend float64
	for idx, u := range users {
		rows := cycleByUser[u.ID]
		mPcts := make([]float64, len(rows))
		var uRaw float64
		for j, mu := range rows {
			mName := strings.ToLower(strings.TrimSpace(mu.Model))
			isProt := cfg.IsProtectedModel(mName)
			weight := cfg.FallbackPctPerUSD
			if isProt {
				weight = 0
			} else if w, ok := effectiveWeights[mName]; ok {
				weight = w
			}
			rawPct := mu.TotalCost * weight
			mPcts[j] = rawPct
			uRaw += rawPct
			if !isProt && mu.TotalCost > 0 {
				totalPaidSpend += mu.TotalCost
			}
		}
		rawUserUsed[idx] = uRaw
		rawModelPcts[idx] = mPcts
		totalRawUsed += uRaw
	}

	// 新纪元尚无有效多点拟合样本时，用本周期付费消耗与真实 7d 进度补齐「100% 约合」估算（拷贝避免污染 fitCache）
	if fitReport != nil && fitReport.EstimatedFullCycleUSD <= 0 &&
		accView != nil && accView.Window7dValid && accView.Used7dPercent >= 1.0 && totalPaidSpend > 0 {
		copied := *fitReport
		copied.EstimatedFullCycleUSD = teamQuotaRoundTo(totalPaidSpend/(accView.Used7dPercent/100.0), 2)
		fitReport = &copied
	}

	// 周期守恒校准：保留模型相对消耗权重比，将本周期所有成员的预估占比精确锚定到上游真实 7d 已用百分比，
	// 确保 ∑ 个人已用 == 7d 实际已用、100% - ∑ 个人已用 == 7d 剩余额度。
	calibrationScale := 1.0
	calibratedUserUsed := make([]float64, len(users))
	if accView != nil && accView.Window7dValid && totalRawUsed > 0 {
		if accView.Used7dPercent > 0 {
			calibrationScale = accView.Used7dPercent / totalRawUsed
			calibratedUserUsed = distributeRoundedPercentages(rawUserUsed, accView.Used7dPercent)
		} else if totalRawUsed >= 1.0 {
			// 上游整数进度仍为 0% 时，避免兜底系数估算超过 1%
			calibrationScale = 0.9 / totalRawUsed
			calibratedUserUsed = distributeRoundedPercentages(rawUserUsed, 0.9)
		} else {
			for idx, v := range rawUserUsed {
				calibratedUserUsed[idx] = teamQuotaRoundTo(v, 2)
			}
		}
	} else {
		for idx, v := range rawUserUsed {
			calibratedUserUsed[idx] = teamQuotaRoundTo(v, 2)
		}
	}

	members := make([]TeamQuotaMemberRow, 0, len(users))
	membersByID := make(map[int64]*TeamQuotaMemberRow, len(users))

	var totalIdlePool, totalOverCapUsage float64
	sharingMembers := 0

	for idx, u := range users {
		_, isExcluded := excludedSet[u.ID]
		baseShare := 0.0
		if !isExcluded {
			if custom, ok := cfg.MemberShares[u.ID]; ok {
				baseShare = custom
			} else {
				baseShare = defaultEqualShare
			}
		}

		netT := netTransfers[u.ID]
		carry := loanCarryover[u.ID]
		effectiveLimit := math.Max(0, baseShare+netT+carry)

		cycleUsedPct := calibratedUserUsed[idx]
		var cycleCost float64
		var cycleReqs, cycleToks int64
		userRows := cycleByUser[u.ID]
		models := make([]TeamQuotaModelBreakdown, 0, len(userRows))
		var calibratedModels []float64
		if cycleUsedPct > 0 && len(userRows) > 0 {
			calibratedModels = distributeRoundedPercentages(rawModelPcts[idx], cycleUsedPct)
		}

		for j, mu := range userRows {
			mName := strings.ToLower(strings.TrimSpace(mu.Model))
			isProt := cfg.IsProtectedModel(mName)
			estPct := 0.0
			if !isProt && j < len(calibratedModels) {
				estPct = calibratedModels[j]
			}
			cycleCost += mu.TotalCost
			cycleReqs += mu.Requests
			cycleToks += mu.Tokens
			models = append(models, TeamQuotaModelBreakdown{
				Model:        mName,
				Requests:     mu.Requests,
				Tokens:       mu.Tokens,
				TotalCost:    teamQuotaRoundTo(mu.TotalCost, 4),
				EstimatedPct: estPct,
				Protected:    isProt,
			})
		}
		sort.Slice(models, func(i, j int) bool {
			return models[i].TotalCost > models[j].TotalCost
		})

		var todayCost float64
		var todayReqs, todayToks int64
		for _, tu := range todayByUser[u.ID] {
			todayCost += tu.TotalCost
			todayReqs += tu.Requests
			todayToks += tu.Tokens
		}

		pref, hasPref := prefs[u.ID]
		shareEnabled := hasPref && pref.ShareIdleEnabled
		reservePct := teamQuotaDefaultReservePct
		if hasPref {
			reservePct = pref.ReservePct
		}

		remainingPct := math.Max(0, effectiveLimit-cycleUsedPct)
		idleContrib := 0.0
		if !isExcluded {
			if tailReleaseActive {
				idleContrib = remainingPct
			} else if shareEnabled {
				floor := math.Max(cycleUsedPct, reservePct)
				if effectiveLimit > floor {
					idleContrib = effectiveLimit - floor
				}
			}
			if idleContrib > 0 {
				totalIdlePool += idleContrib
				sharingMembers++
			}
			if cycleUsedPct > effectiveLimit {
				totalOverCapUsage += cycleUsedPct - effectiveLimit
			}
		}

		displayName := strings.TrimSpace(u.Username)
		if displayName == "" {
			if at := strings.Index(u.Email, "@"); at > 0 {
				displayName = u.Email[:at]
			} else {
				displayName = u.Email
			}
		}
		if displayName == "" {
			displayName = fmt.Sprintf("用户 #%d", u.ID)
		}

		row := TeamQuotaMemberRow{
			UserID:            u.ID,
			DisplayName:       displayName,
			Email:             u.Email,
			Role:              u.Role,
			Excluded:          isExcluded,
			BaseSharePct:      teamQuotaRoundTo(baseShare, 2),
			NetTransferPct:    teamQuotaRoundTo(netT, 2),
			LoanCarryoverPct:  teamQuotaRoundTo(carry, 2),
			EffectiveLimitPct: teamQuotaRoundTo(effectiveLimit, 2),
			CycleUsedPct:      teamQuotaRoundTo(cycleUsedPct, 2),
			RemainingPct:      teamQuotaRoundTo(remainingPct, 2),
			CycleTotalCost:    teamQuotaRoundTo(cycleCost, 2),
			CycleRequests:     cycleReqs,
			CycleTokens:       cycleToks,
			TodayTotalCost:    teamQuotaRoundTo(todayCost, 2),
			TodayRequests:     todayReqs,
			TodayTokens:       todayToks,
			ShareIdleEnabled:  shareEnabled,
			ReservePct:        teamQuotaRoundTo(reservePct, 2),
			IdleContribution:  teamQuotaRoundTo(idleContrib, 2),
			IsOverCap:         !isExcluded && cycleUsedPct >= effectiveLimit && effectiveLimit > 0,
			Models:            models,
		}
		members = append(members, row)
	}

	idlePool := TeamQuotaIdlePoolSummary{
		TailReleaseActive: tailReleaseActive,
		TailReleaseHours:  cfg.TailReleaseHours,
		SharingMembers:    sharingMembers,
		TotalPoolPct:      teamQuotaRoundTo(totalIdlePool, 2),
		UsedPoolPct:       teamQuotaRoundTo(totalOverCapUsage, 2),
		RemainingPoolPct:  teamQuotaRoundTo(math.Max(0, totalIdlePool-totalOverCapUsage), 2),
	}

	// 计算每位成员当前是否处于受限状态（仅展示用途，与 CheckRequestAdmission 同口径）
	globalUsed := 0.0
	if accView != nil {
		globalUsed = accView.Used7dPercent
	}
	for i := range members {
		m := &members[i]
		if m.Excluded {
			continue
		}
		switch cfg.Mode {
		case TeamQuotaModeTailGuard:
			m.IsRestrictedNow = globalUsed >= cfg.TailGuardThresholdPct && m.CycleUsedPct >= m.EffectiveLimitPct
		case TeamQuotaModeEqual:
			m.IsRestrictedNow = m.CycleUsedPct >= m.EffectiveLimitPct && (idlePool.RemainingPoolPct <= 0.05 || globalUsed >= 98.0)
		}
	}

	// 成员按本周期消耗降序排列
	sort.Slice(members, func(i, j int) bool {
		if members[i].Excluded != members[j].Excluded {
			return !members[i].Excluded
		}
		if members[i].CycleUsedPct == members[j].CycleUsedPct {
			return members[i].UserID < members[j].UserID
		}
		return members[i].CycleUsedPct > members[j].CycleUsedPct
	})
	for i := range members {
		membersByID[members[i].UserID] = &members[i]
	}

	snap := &teamQuotaEvalSnapshot{
		Config:                cfg,
		Account:               accView,
		MembersByID:           membersByID,
		MembersOrdered:        members,
		IdlePool:              idlePool,
		EffectiveMap:          effectiveWeights,
		CycleCalibrationScale: calibrationScale,
		Fit:                   fitReport,
		Transfers:             transfers,
		LoansToRepay:          loansToRepay,
		PrevCycleKey:          prevCycleKey,
		ComputedAt:            now,
	}

	s.mu.Lock()
	s.evalCache = snap
	s.mu.Unlock()
	return snap, nil
}

func (s *TeamQuotaService) getOrComputeFitReport(
	ctx context.Context,
	cfg TeamQuotaConfig,
	accountID int64,
	currentCycleModelSpend map[string]float64,
	now time.Time,
) *TeamQuotaFitReport {
	cacheKey := fmt.Sprintf("%d:%d:%d", accountID, cfg.CurrentEpoch, cfg.RollingCycles)
	s.mu.RLock()
	cached := s.fitCache
	cachedKey := s.fitCacheEpochKey
	cachedAt := s.fitCacheAt
	s.mu.RUnlock()
	if cached != nil && cachedKey == cacheKey && now.Sub(cachedAt) < 60*time.Second {
		return cached
	}

	samples, err := s.repo.ListSamplesByEpoch(ctx, accountID, cfg.CurrentEpoch, 3000)
	if err != nil {
		return nil
	}
	report := ComputeTeamQuotaFitReport(
		cfg,
		samples,
		currentCycleModelSpend,
		func(from, to time.Time) ([]TeamQuotaIntervalModelSpend, error) {
			return s.repo.QueryIntervalModelSpend(ctx, accountID, from, to)
		},
		now,
	)

	s.mu.Lock()
	s.fitCache = report
	s.fitCacheEpochKey = cacheKey
	s.fitCacheAt = now
	s.mu.Unlock()
	return report
}

func (s *TeamQuotaService) recordSampleFromAccountView(ctx context.Context, cfg *TeamQuotaConfig, view *TeamQuotaAccountView) {
	if s == nil || s.repo == nil || cfg == nil || view == nil {
		return
	}
	// 严格过滤非 7d 窗口（如 1440m 图片桥窗口）以及无重置时间的快照
	if !view.Window7dValid || view.Reset7dAt == nil || view.CycleKey == "" {
		return
	}
	now := s.now()
	// 窗口已过期（now >= Reset7dAt）时，buildCodexUsageProgressFromExtra 会把 Utilization 归零但仍保留旧 ResetAt；
	// 绝不能把该 0% 脏样本写入已结束的旧周期末尾，否则会清空旧周期的 end_pct 与 100% 容量推算。
	if !view.Reset7dAt.After(now) {
		return
	}

	latest, err := s.repo.GetLatestSample(ctx, view.ID, cfg.CurrentEpoch)
	if err != nil {
		return
	}

	// 优先使用快照本身的观测时间，避免复用陈旧缓存时写入虚假的 now 时间戳
	observedAt := now
	if view.UpdatedAt != nil && !view.UpdatedAt.IsZero() && !view.UpdatedAt.After(now) && now.Sub(*view.UpdatedAt) < teamQuotaCycleDuration {
		if latest == nil || !view.UpdatedAt.Before(latest.ObservedAt) {
			observedAt = view.UpdatedAt.UTC()
		}
	}

	if latest != nil {
		sameCycle := latest.CycleKey == view.CycleKey ||
			(!latest.ResetAt.IsZero() && absDuration(view.Reset7dAt.Sub(latest.ResetAt)) <= teamQuotaCycleMergeTolerance)
		pctDiff := math.Abs(latest.UsedPercent - view.Used7dPercent)
		elapsed := observedAt.Sub(latest.ObservedAt)
		// 同周期内忽略并发流式旧响应头导致的瞬时小幅回退（如 31% -> 30%），仅放行真实的重置卡清零骤降（>=10% 降至 <=5%）
		if sameCycle && view.Used7dPercent < latest.UsedPercent-0.05 {
			isLikelyReset := latest.UsedPercent >= 10.0 && view.Used7dPercent <= 5.0 && (latest.UsedPercent-view.Used7dPercent) >= 10.0
			if !isLikelyReset {
				return
			}
		}
		// 同周期且额度无变化（<0.1%）且距上次采样不足 15 分钟则跳过，控制样本密度
		if sameCycle && pctDiff < 0.1 && elapsed < teamQuotaSampleMinElapsedWithoutDiff {
			return
		}
	}

	sample := &TeamQuotaSample{
		AccountID:     view.ID,
		EpochID:       cfg.CurrentEpoch,
		CycleKey:      view.CycleKey,
		ResetAt:       view.Reset7dAt.UTC(),
		UsedPercent:   view.Used7dPercent,
		WindowMinutes: view.Window7dMinutes,
		PlanType:      view.PlanType,
		ObservedAt:    observedAt,
	}
	if err := s.repo.InsertSample(ctx, sample); err == nil {
		s.invalidateCaches()
	}
}

func (s *TeamQuotaService) listCandidateAccounts(ctx context.Context) ([]TeamQuotaAccountOption, error) {
	if s.accountRepo == nil {
		return []TeamQuotaAccountOption{}, nil
	}
	accounts, err := s.accountRepo.ListByPlatform(ctx, PlatformOpenAI)
	if err != nil {
		return nil, err
	}
	out := make([]TeamQuotaAccountOption, 0, len(accounts))
	for i := range accounts {
		acc := &accounts[i]
		if !isUsageHubCodexAccount(acc) {
			continue
		}
		identity := extractCodexAccountIdentity(acc)
		out = append(out, TeamQuotaAccountOption{
			ID:          acc.ID,
			Name:        usageHubFirstNonEmpty(acc.Name, identity.Email, fmt.Sprintf("OpenAI #%d", acc.ID)),
			PlanType:    identity.PlanType,
			Status:      acc.Status,
			Schedulable: acc.Schedulable,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *TeamQuotaService) resolvePrimaryAccount(ctx context.Context, cfg TeamQuotaConfig) (*Account, error) {
	if s.accountRepo == nil {
		return nil, nil
	}
	if cfg.AccountID > 0 {
		acc, err := s.accountRepo.GetByID(ctx, cfg.AccountID)
		if err == nil && acc != nil && isUsageHubCodexAccount(acc) {
			return acc, nil
		}
	}

	accounts, err := s.accountRepo.ListByPlatform(ctx, PlatformOpenAI)
	if err != nil {
		return nil, err
	}

	var candidates []*Account
	for i := range accounts {
		acc := &accounts[i]
		if !isUsageHubCodexAccount(acc) {
			continue
		}
		if acc.Status == StatusDisabled {
			continue
		}
		candidates = append(candidates, acc)
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	// 优先级：active + schedulable > active > 有有效 7d 快照 > 最新更新时间 > 最小 ID
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		aReady := a.Status == StatusActive && a.Schedulable
		bReady := b.Status == StatusActive && b.Schedulable
		if aReady != bReady {
			return aReady
		}
		if (a.Status == StatusActive) != (b.Status == StatusActive) {
			return a.Status == StatusActive
		}
		aHas7d := parseIntFromAny(a.Extra["codex_7d_window_minutes"]) >= teamQuotaWeeklyWindowMinutesMin || a.Extra["codex_7d_used_percent"] != nil
		bHas7d := parseIntFromAny(b.Extra["codex_7d_window_minutes"]) >= teamQuotaWeeklyWindowMinutesMin || b.Extra["codex_7d_used_percent"] != nil
		if aHas7d != bHas7d {
			return aHas7d
		}
		return a.ID < b.ID
	})
	return candidates[0], nil
}

func buildTeamQuotaAccountView(account *Account, now time.Time) *TeamQuotaAccountView {
	if account == nil {
		return nil
	}
	identity := extractCodexAccountIdentity(account)
	usage := &UsageInfo{}
	applyExtraToUsage(usage, account.Extra, now)

	view := &TeamQuotaAccountView{
		ID:           account.ID,
		Name:         usageHubFirstNonEmpty(account.Name, identity.Email, fmt.Sprintf("OpenAI #%d", account.ID)),
		PlanType:     identity.PlanType,
		Status:       account.Status,
		Schedulable:  account.Schedulable,
		ResetCredits: sortResetCreditsAscending(extractOpenAIResetCreditsFromExtra(account.Extra)),
		Credits:      extractOpenAICreditsFromExtra(account.Extra),
		UpdatedAt:    usage.UpdatedAt,
	}

	// 提取 7d 窗口并校验 window_minutes，防御 24h (1440m) 图片桥窗口误写
	win7d := parseIntFromAny(account.Extra["codex_7d_window_minutes"])
	if win7d == 0 {
		// 历史快照未写 window_minutes 但存在 7d reset_at 时按 10080 兜底
		if usage.SevenDay != nil && usage.SevenDay.ResetsAt != nil {
			win7d = teamQuotaWeeklyWindowNominalMinutes
		}
	}
	view.Window7dMinutes = win7d
	view.Window7dValid = IsValidWeeklyWindowMinutes(win7d)

	if usage.SevenDay != nil && view.Window7dValid {
		view.Used7dPercent = teamQuotaRoundTo(usage.SevenDay.Utilization, 2)
		view.Remaining7dPercent = clampPercentRemaining(view.Used7dPercent)
		view.Reset7dAt = usage.SevenDay.ResetsAt
		view.Remaining7dSeconds = int64(usage.SevenDay.RemainingSeconds)
		if view.Reset7dAt != nil {
			view.CycleKey = BuildTeamQuotaCycleKey(*view.Reset7dAt)
			view.CycleStartedAt = EstimateCycleStart(*view.Reset7dAt, now)
		}
	} else {
		view.Remaining7dPercent = 100.0
	}
	if view.CycleKey == "" {
		// 尚无上游 7d 重置时间时，按自然周一零点（UTC）构造回退周期，避免页面空白
		weekStart := truncateToWeekStartUTC(now)
		resetAt := weekStart.Add(teamQuotaCycleDuration)
		view.CycleKey = BuildTeamQuotaCycleKey(resetAt)
		view.CycleStartedAt = weekStart
	}

	// 提取 5h 窗口（Pro 档位通常无 5h 窗口；若未来有则平滑呈现）
	win5h := parseIntFromAny(account.Extra["codex_5h_window_minutes"])
	view.Window5hMinutes = win5h
	if usage.FiveHour != nil && (win5h > 0 && win5h <= 360) && !usage.FiveHour.UtilizationUnknown {
		view.FiveHourActive = true
		view.Used5hPercent = teamQuotaRoundTo(usage.FiveHour.Utilization, 2)
		view.Remaining5hPercent = clampPercentRemaining(view.Used5hPercent)
		view.Reset5hAt = usage.FiveHour.ResetsAt
		view.Remaining5hSeconds = int64(usage.FiveHour.RemainingSeconds)
	} else {
		view.Remaining5hPercent = 100.0
	}

	return view
}

func truncateToWeekStartUTC(t time.Time) time.Time {
	u := t.UTC()
	offset := (int(u.Weekday()) + 6) % 7 // Monday = 0
	dayStart := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	return dayStart.AddDate(0, 0, -offset)
}

func parseIntFromAny(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int32:
		return int(x)
	case int64:
		return int(x)
	case float64:
		return int(x)
	case float32:
		return int(x)
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return int(i)
		}
	case string:
		if i, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return i
		}
	}
	return 0
}

func cloneExtraMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return map[string]any{}
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
