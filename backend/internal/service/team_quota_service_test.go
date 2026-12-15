package service

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type memTeamQuotaSettingRepo struct {
	SettingRepository
	values map[string]string
}

func newMemTeamQuotaSettingRepo() *memTeamQuotaSettingRepo {
	return &memTeamQuotaSettingRepo{values: make(map[string]string)}
}

func (r *memTeamQuotaSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	return r.values[key], nil
}

func (r *memTeamQuotaSettingRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

type memTeamQuotaAccountRepo struct {
	AccountRepository
	accounts []Account
}

func (r *memTeamQuotaAccountRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	for i := range r.accounts {
		if r.accounts[i].ID == id {
			cp := r.accounts[i]
			cp.Extra = cloneExtraMap(cp.Extra)
			return &cp, nil
		}
	}
	return nil, errors.New("not found")
}

func (r *memTeamQuotaAccountRepo) ListByPlatform(_ context.Context, platform string) ([]Account, error) {
	var out []Account
	for _, a := range r.accounts {
		if a.Platform == platform {
			cp := a
			cp.Extra = cloneExtraMap(cp.Extra)
			out = append(out, cp)
		}
	}
	return out, nil
}

func (r *memTeamQuotaAccountRepo) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	for i := range r.accounts {
		if r.accounts[i].ID == id {
			mergeAccountExtra(&r.accounts[i], updates)
			return nil
		}
	}
	return nil
}

type memTeamQuotaRepo struct {
	samples        []TeamQuotaSample
	users          []TeamQuotaMemberUser
	usage          []TeamQuotaUserModelUsage
	trendBuckets   []TeamQuotaTrendBucketRow
	intervalSpends map[string][]TeamQuotaIntervalModelSpend
	transfers      []TeamQuotaTransfer
	prefs          map[int64]TeamQuotaMemberPref
	nextSampleID   int64
	nextTransferID int64
}

func newMemTeamQuotaRepo(users []TeamQuotaMemberUser) *memTeamQuotaRepo {
	return &memTeamQuotaRepo{
		users:          users,
		intervalSpends: make(map[string][]TeamQuotaIntervalModelSpend),
		prefs:          make(map[int64]TeamQuotaMemberPref),
		nextSampleID:   1,
		nextTransferID: 1,
	}
}

func (r *memTeamQuotaRepo) InsertSample(_ context.Context, sample *TeamQuotaSample) error {
	sample.ID = r.nextSampleID
	r.nextSampleID++
	r.samples = append(r.samples, *sample)
	return nil
}

func (r *memTeamQuotaRepo) GetLatestSample(_ context.Context, accountID, epochID int64) (*TeamQuotaSample, error) {
	var latest *TeamQuotaSample
	for i := range r.samples {
		s := &r.samples[i]
		if s.AccountID == accountID && s.EpochID == epochID {
			if latest == nil || s.ObservedAt.After(latest.ObservedAt) {
				cp := *s
				latest = &cp
			}
		}
	}
	return latest, nil
}

func (r *memTeamQuotaRepo) ListSamplesByEpoch(_ context.Context, accountID, epochID int64, _ int) ([]TeamQuotaSample, error) {
	var out []TeamQuotaSample
	for _, s := range r.samples {
		if s.AccountID == accountID && s.EpochID == epochID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *memTeamQuotaRepo) ListDistinctCycleKeysBefore(_ context.Context, accountID, epochID int64, currentCycleKey string, limit int) ([]string, error) {
	seen := make(map[string]struct{})
	var keys []string
	for i := len(r.samples) - 1; i >= 0; i-- {
		s := r.samples[i]
		if s.AccountID == accountID && s.EpochID == epochID && s.CycleKey < currentCycleKey {
			if _, ok := seen[s.CycleKey]; !ok {
				seen[s.CycleKey] = struct{}{}
				keys = append(keys, s.CycleKey)
				if len(keys) >= limit {
					break
				}
			}
		}
	}
	return keys, nil
}

func (r *memTeamQuotaRepo) ListActiveUsers(_ context.Context) ([]TeamQuotaMemberUser, error) {
	return r.users, nil
}

func (r *memTeamQuotaRepo) QueryUserModelUsage(_ context.Context, _ int64, _, _ time.Time) ([]TeamQuotaUserModelUsage, error) {
	return r.usage, nil
}

func (r *memTeamQuotaRepo) QueryUserTrendBuckets(_ context.Context, _ int64, _, _ time.Time, _ string) ([]TeamQuotaTrendBucketRow, error) {
	return r.trendBuckets, nil
}

func (r *memTeamQuotaRepo) QueryIntervalModelSpend(_ context.Context, _ int64, from, to time.Time) ([]TeamQuotaIntervalModelSpend, error) {
	key := from.UTC().Format(time.RFC3339) + "|" + to.UTC().Format(time.RFC3339)
	return r.intervalSpends[key], nil
}

func (r *memTeamQuotaRepo) ListTransfersByCycles(_ context.Context, cycleKeys []string) ([]TeamQuotaTransfer, error) {
	set := make(map[string]struct{}, len(cycleKeys))
	for _, k := range cycleKeys {
		set[k] = struct{}{}
	}
	var out []TeamQuotaTransfer
	for _, t := range r.transfers {
		if _, ok := set[t.CycleKey]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func (r *memTeamQuotaRepo) ListPendingIncomingTransfers(_ context.Context, userID int64, cycleKey string) ([]TeamQuotaTransfer, error) {
	var out []TeamQuotaTransfer
	for _, t := range r.transfers {
		if t.CycleKey == cycleKey && t.FromUserID == userID && t.Status == TeamQuotaTransferStatusPending {
			out = append(out, t)
		}
	}
	return out, nil
}

func (r *memTeamQuotaRepo) ListLoansToRepay(_ context.Context, prevCycleKey string) ([]TeamQuotaTransfer, error) {
	var out []TeamQuotaTransfer
	for _, t := range r.transfers {
		if t.Kind == TeamQuotaTransferKindLoan && t.Status == TeamQuotaTransferStatusAccepted &&
			(t.CycleKey == prevCycleKey || t.RepayCycleKey == prevCycleKey) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (r *memTeamQuotaRepo) GetTransferByID(_ context.Context, id int64) (*TeamQuotaTransfer, error) {
	for i := range r.transfers {
		if r.transfers[i].ID == id {
			cp := r.transfers[i]
			return &cp, nil
		}
	}
	return nil, ErrTeamQuotaTransferNotFound
}

func (r *memTeamQuotaRepo) CreateTransfer(_ context.Context, transfer *TeamQuotaTransfer) error {
	transfer.ID = r.nextTransferID
	r.nextTransferID++
	now := time.Now().UTC()
	transfer.CreatedAt = now
	transfer.UpdatedAt = now
	r.transfers = append(r.transfers, *transfer)
	return nil
}

func (r *memTeamQuotaRepo) UpdateTransferStatus(_ context.Context, id int64, expected, next TeamQuotaTransferStatus, respondedAt time.Time) (bool, error) {
	for i := range r.transfers {
		if r.transfers[i].ID == id && r.transfers[i].Status == expected {
			r.transfers[i].Status = next
			r.transfers[i].UpdatedAt = respondedAt
			ts := respondedAt
			r.transfers[i].RespondedAt = &ts
			return true, nil
		}
	}
	return false, nil
}

func (r *memTeamQuotaRepo) ListMemberPrefs(_ context.Context) (map[int64]TeamQuotaMemberPref, error) {
	out := make(map[int64]TeamQuotaMemberPref, len(r.prefs))
	for k, v := range r.prefs {
		out[k] = v
	}
	return out, nil
}

func (r *memTeamQuotaRepo) UpsertMemberPref(_ context.Context, pref TeamQuotaMemberPref) error {
	r.prefs[pref.UserID] = pref
	return nil
}

func TestTeamQuotaFitRollingNNLSAndWindowGuard(t *testing.T) {
	require.False(t, IsValidWeeklyWindowMinutes(1440), "24h image window must be rejected")
	require.False(t, IsValidWeeklyWindowMinutes(300), "5h window must be rejected")
	require.True(t, IsValidWeeklyWindowMinutes(10080), "standard 7d window must be valid")

	// 重置时间轻微抖动（±2 分钟）应落入同一周期键
	r1 := time.Date(2026, 12, 6, 3, 0, 15, 0, time.UTC)
	r2 := time.Date(2026, 12, 6, 3, 2, 10, 0, time.UTC)
	require.Equal(t, BuildTeamQuotaCycleKey(r1), BuildTeamQuotaCycleKey(r2))

	cfg := DefaultTeamQuotaConfig()
	cfg.RollingCycles = 2
	cfg.NewModelAlertUSD = 15.0

	// 构造真实权重：gpt-6.2-astra = 0.12 %/USD，gpt-6.2-sol = 0.05 %/USD，gpt-6-luna = 保底免扣
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	resetAt := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	ck := BuildTeamQuotaCycleKey(resetAt)

	type ivSpec struct {
		astra float64
		sol   float64
		luna  float64
	}
	specs := []ivSpec{
		{astra: 20, sol: 40, luna: 100}, // delta = 2.4 + 2.0 = 4.4
		{astra: 50, sol: 20, luna: 80},  // delta = 6.0 + 1.0 = 7.0
		{astra: 10, sol: 80, luna: 50},  // delta = 1.2 + 4.0 = 5.2
		{astra: 40, sol: 60, luna: 30},  // delta = 4.8 + 3.0 = 7.8
		{astra: 30, sol: 30, luna: 20},  // delta = 3.6 + 1.5 = 5.1
		{astra: 60, sol: 10, luna: 90},  // delta = 7.2 + 0.5 = 7.7
	}

	samples := []TeamQuotaSample{
		{AccountID: 17, EpochID: 1, CycleKey: ck, ResetAt: resetAt, UsedPercent: 0, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0},
		// 混入一条非法 1440m 图片窗口脏样本，必须被自动忽略
		{AccountID: 17, EpochID: 1, CycleKey: "bad-24h", ResetAt: t0.Add(24 * time.Hour), UsedPercent: 99, WindowMinutes: 1440, PlanType: "pro", ObservedAt: t0.Add(10 * time.Minute)},
	}
	intervalData := make(map[string][]TeamQuotaIntervalModelSpend)
	cumPct := 0.0
	prevTime := t0
	for i, sp := range specs {
		curTime := t0.Add(time.Duration(i+1) * time.Hour)
		cumPct += sp.astra*0.12 + sp.sol*0.05
		samples = append(samples, TeamQuotaSample{
			AccountID: 17, EpochID: 1, CycleKey: ck, ResetAt: resetAt, UsedPercent: cumPct, WindowMinutes: 10080, PlanType: "pro", ObservedAt: curTime,
		})
		key := prevTime.UTC().Format(time.RFC3339) + "|" + curTime.UTC().Format(time.RFC3339)
		intervalData[key] = []TeamQuotaIntervalModelSpend{
			{Model: "gpt-6.2-astra", TotalCost: sp.astra, Requests: 10},
			{Model: "gpt-6.2-sol", TotalCost: sp.sol, Requests: 20},
			{Model: "gpt-6-luna", TotalCost: sp.luna, Requests: 50},
		}
		prevTime = curTime
	}

	// 新模型 gpt-7-preview 在当前周期突然花掉 $42，应触发未标定告警
	currentSpend := map[string]float64{
		"gpt-6.2-astra": 210,
		"gpt-6.2-sol":   240,
		"gpt-6-luna":    370,
		"gpt-7-preview": 42,
	}

	report := ComputeTeamQuotaFitReport(cfg, samples, currentSpend, func(from, to time.Time) ([]TeamQuotaIntervalModelSpend, error) {
		return intervalData[from.UTC().Format(time.RFC3339)+"|"+to.UTC().Format(time.RFC3339)], nil
	}, t0.Add(8*time.Hour))

	require.Equal(t, 1, report.TotalCyclesInEpoch, "24h window sample must not create a cycle")
	require.NotNil(t, report.GlobalR2)
	require.Greater(t, *report.GlobalR2, 0.99)
	// 推算 100% 价值仅按付费模型消费计算（$450 / 37.2% ≈ $1209.68），不得把保底模型 gpt-6-luna($370) 混入虚高
	require.InDelta(t, 1209.68, report.EstimatedFullCycleUSD, 0.5)

	byModel := make(map[string]TeamQuotaFitModelResult)
	for _, m := range report.Models {
		byModel[m.Model] = m
	}
	require.InDelta(t, 0.12, byModel["gpt-6.2-astra"].PctPerUSD, 0.002)
	require.Equal(t, "fitted", byModel["gpt-6.2-astra"].EffectiveSource)
	require.InDelta(t, 0.05, byModel["gpt-6.2-sol"].PctPerUSD, 0.002)
	require.Equal(t, 0.0, byModel["gpt-6-luna"].PctPerUSD, "protected model must remain 0 cost")
	require.True(t, byModel["gpt-6-luna"].Protected)

	require.Len(t, report.UncalibratedModels, 1)
	require.Equal(t, "gpt-7-preview", report.UncalibratedModels[0].Model)
	require.Equal(t, "fallback", byModel["gpt-7-preview"].EffectiveSource)
}

func TestTeamQuotaProgressiveModesTransfersAndAutoRepay(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	resetAt := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)

	users := []TeamQuotaMemberUser{
		{ID: 1, Email: "alice@example.com", Username: "Alice", Role: RoleAdmin, Status: StatusActive},
		{ID: 2, Email: "bob@example.com", Username: "Bob", Role: RoleUser, Status: StatusActive},
		{ID: 3, Email: "carol@example.com", Username: "Carol", Role: RoleUser, Status: StatusActive},
		{ID: 4, Email: "dave@example.com", Username: "Dave", Role: RoleUser, Status: StatusActive},
		{ID: 5, Email: "eve@example.com", Username: "Eve", Role: RoleUser, Status: StatusActive},
	}

	accRepo := &memTeamQuotaAccountRepo{
		accounts: []Account{
			{
				ID:          17,
				Name:        "Pro 100",
				Platform:    PlatformOpenAI,
				Type:        AccountTypeOAuth,
				Status:      StatusActive,
				Schedulable: true,
				Extra: map[string]any{
					"codex_7d_used_percent":   64.0,
					"codex_7d_window_minutes": 10080,
					"codex_7d_reset_at":       resetAt.Format(time.RFC3339),
					"codex_usage_updated_at":  now.Format(time.RFC3339),
				},
			},
		},
	}
	settingRepo := newMemTeamQuotaSettingRepo()
	repo := newMemTeamQuotaRepo(users)
	// 默认兜底权重 0.08 %/USD：Alice $275(22%) + Bob $125(10%) + Carol $0(0%) + Dave $200(16%) + Eve $200(16%) = 64%
	repo.usage = []TeamQuotaUserModelUsage{
		{UserID: 1, Model: "gpt-6.2-astra", Requests: 30, Tokens: 100000, TotalCost: 275.0, ActualCost: 275.0},
		{UserID: 2, Model: "gpt-6.2-astra", Requests: 10, Tokens: 20000, TotalCost: 125.0, ActualCost: 125.0},
		{UserID: 4, Model: "gpt-6.2-astra", Requests: 20, Tokens: 60000, TotalCost: 200.0, ActualCost: 200.0},
		{UserID: 5, Model: "gpt-6.2-astra", Requests: 20, Tokens: 60000, TotalCost: 200.0, ActualCost: 200.0},
	}

	svc := NewTeamQuotaService(settingRepo, accRepo, nil, repo)
	svc.nowFn = func() time.Time { return now }

	// 1. 默认 Observe 模式：即使 Alice 已用 22%，全站 68%，仍全部放行
	dec, err := svc.CheckRequestAdmission(ctx, 1, PlatformOpenAI, "gpt-6.2-astra")
	require.NoError(t, err)
	require.True(t, dec.Allowed)

	// 2. 切换为 TailGuard（阈值 60%）：全站 68% >= 60%，Alice(22% > 20%) 主力模型被拦，保底 luna 放行；Bob(4% < 20%) 放行
	modeTail := TeamQuotaModeTailGuard
	_, err = svc.UpdateAdminConfig(ctx, 1, UpdateTeamQuotaConfigInput{Mode: &modeTail})
	require.NoError(t, err)

	decAliceAstra, _ := svc.CheckRequestAdmission(ctx, 1, PlatformOpenAI, "gpt-6.2-astra")
	require.False(t, decAliceAstra.Allowed)
	decAliceLuna, _ := svc.CheckRequestAdmission(ctx, 1, PlatformOpenAI, "gpt-6-luna")
	require.True(t, decAliceLuna.Allowed)
	decBobAstra, _ := svc.CheckRequestAdmission(ctx, 2, PlatformOpenAI, "gpt-6.2-astra")
	require.True(t, decBobAstra.Allowed)

	// 3. 切换为 Equal（均分借调模式）：Alice 向 Bob 发起借调 5%（下周期自动归还）
	modeEqual := TeamQuotaModeEqual
	_, err = svc.UpdateAdminConfig(ctx, 1, UpdateTeamQuotaConfigInput{Mode: &modeEqual})
	require.NoError(t, err)

	tr, err := svc.CreateTransfer(ctx, 1, CreateTeamQuotaTransferInput{
		Direction:    "request",
		TargetUserID: 2,
		AmountPct:    5.0,
		Kind:         TeamQuotaTransferKindLoan,
		Note:         "这周赶上线，下周还",
	})
	require.NoError(t, err)
	require.Equal(t, TeamQuotaTransferStatusPending, tr.Status)

	// Alice 自己不能替 Bob 同意
	_, err = svc.RespondTransfer(ctx, 1, false, tr.ID, RespondTeamQuotaTransferInput{Action: "accept"})
	require.ErrorIs(t, err, ErrTeamQuotaForbidden)

	// Bob 同意借出 5% 后，Alice 上限变为 25% > 22%，立即恢复放行！
	accepted, err := svc.RespondTransfer(ctx, 2, false, tr.ID, RespondTeamQuotaTransferInput{Action: "accept"})
	require.NoError(t, err)
	require.Equal(t, TeamQuotaTransferStatusAccepted, accepted.Status)

	decAliceAfterBorrow, _ := svc.CheckRequestAdmission(ctx, 1, PlatformOpenAI, "gpt-6.2-astra")
	require.True(t, decAliceAfterBorrow.Allowed, "Alice should be allowed after borrowing 5% from Bob")
	require.InDelta(t, 25.0, decAliceAfterBorrow.UserEffectivePct, 0.01)

	// 4. 测试闲置共享池：Alice 花到 $350 (28% > 25%，全站 70%) 再次被拦；Carol 开启闲置共享（保留 5%，贡献 15%）后立即放行！
	repo.usage[0].TotalCost = 350.0
	accRepo.accounts[0].Extra["codex_7d_used_percent"] = 70.0
	svc.invalidateEvalCacheOnly()
	decAliceOver25, _ := svc.CheckRequestAdmission(ctx, 1, PlatformOpenAI, "gpt-6.2-astra")
	require.False(t, decAliceOver25.Allowed)

	_, err = svc.UpdateSharePreference(ctx, 3, UpdateTeamQuotaSharePrefInput{ShareIdleEnabled: true, ReservePct: 5.0})
	require.NoError(t, err)
	decAliceIdlePool, _ := svc.CheckRequestAdmission(ctx, 1, PlatformOpenAI, "gpt-6.2-astra")
	require.True(t, decAliceIdlePool.Allowed, "Alice should borrow automatically from Carol's shared idle pool")

	// 5. 测试隐私脱敏开关：关闭 ShowMemberEmails 后，Bob 看不到 Alice 的邮箱，但仍看得到自己的
	showEmails := false
	_, err = svc.UpdateAdminConfig(ctx, 1, UpdateTeamQuotaConfigInput{ShowMemberEmails: &showEmails})
	require.NoError(t, err)
	bobView, err := svc.GetOverview(ctx, 2, false)
	require.NoError(t, err)
	for _, m := range bobView.Members {
		if m.UserID == 2 {
			require.Equal(t, "bob@example.com", m.Email)
		} else {
			require.Empty(t, m.Email)
		}
	}

	// 6. 测试下周期自动归还：时间推进到下个 7d 周期（resetAt + 7d），验证 Bob 起步 25%（+5%）、Alice 起步 15%（-5%）
	nextReset := resetAt.Add(7 * 24 * time.Hour)
	nowNext := resetAt.Add(2 * time.Hour)
	svc.nowFn = func() time.Time { return nowNext }
	accRepo.accounts[0].Extra["codex_7d_reset_at"] = nextReset.Format(time.RFC3339)
	accRepo.accounts[0].Extra["codex_7d_used_percent"] = 2.0
	accRepo.accounts[0].Extra["codex_usage_updated_at"] = nowNext.Format(time.RFC3339)
	repo.usage = nil
	svc.invalidateCaches()

	nextOverview, err := svc.GetOverview(ctx, 1, true)
	require.NoError(t, err)
	byUID := make(map[int64]TeamQuotaMemberRow)
	for _, m := range nextOverview.Members {
		byUID[m.UserID] = m
	}
	require.InDelta(t, 15.0, byUID[1].EffectiveLimitPct, 0.01, "Alice must repay 5% loan in next cycle")
	require.InDelta(t, -5.0, byUID[1].LoanCarryoverPct, 0.01)
	require.InDelta(t, 25.0, byUID[2].EffectiveLimitPct, 0.01, "Bob must receive 5% repayment in next cycle")
	require.InDelta(t, 5.0, byUID[2].LoanCarryoverPct, 0.01)

	// 7. 测试开启新拟合纪元（Pro 200 -> Pro 100）
	resetRes, err := svc.ResetEpoch(ctx, 1, ResetTeamQuotaEpochInput{
		Label:                "Pro 100 (2026-12)",
		ClearWeightOverrides: true,
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), resetRes.Config.CurrentEpoch)
	require.Equal(t, "Pro 100 (2026-12)", resetRes.Config.EpochLabel)
	require.Empty(t, resetRes.Config.ModelWeightsOverride)

	// 确认 math 包被有效使用且无 NaN
	require.False(t, math.IsNaN(byUID[1].EffectiveLimitPct))
}

func TestTeamQuotaResetCreditsWishAnalyticsAndExcludedHiding(t *testing.T) {
	ctx := context.Background()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := time.Date(2026, 12, 3, 14, 30, 0, 0, loc).UTC()
	resetAt := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)

	users := []TeamQuotaMemberUser{
		{ID: 1, Email: "alice@example.com", Username: "Alice", Role: RoleAdmin, Status: StatusActive},
		{ID: 2, Email: "bob@example.com", Username: "Bob", Role: RoleUser, Status: StatusActive},
		{ID: 9, Email: "bot@example.com", Username: "BotAccount", Role: RoleUser, Status: StatusActive},
	}

	accRepo := &memTeamQuotaAccountRepo{
		accounts: []Account{
			{
				ID:          17,
				Name:        "Pro 100",
				Platform:    PlatformOpenAI,
				Type:        AccountTypeOAuth,
				Status:      StatusActive,
				Schedulable: true,
				Extra: map[string]any{
					"chatgpt_plan_type":       "pro",
					"codex_7d_used_percent":   34.5,
					"codex_7d_window_minutes": 10080,
					"codex_7d_reset_at":       resetAt.Format(time.RFC3339),
					"codex_usage_updated_at":  now.Format(time.RFC3339),
					"codex_reset_credit_snapshot": map[string]any{
						"available_count": 2,
						"credits": []map[string]any{
							{"expires_at": "2026-12-20T00:00:00Z"},
							{"expires_at": "2026-12-08T00:00:00Z"},
						},
					},
					"codex_credits_snapshot": map[string]any{
						"credits": map[string]any{
							"has_credits": true,
							"unlimited":   false,
							"balance":     "45822.47",
						},
						"fetched_at": now.Unix(),
					},
				},
			},
		},
	}
	settingRepo := newMemTeamQuotaSettingRepo()
	repo := newMemTeamQuotaRepo(users)
	repo.usage = []TeamQuotaUserModelUsage{
		{UserID: 1, Model: "gpt-6.2-astra", Requests: 20, Tokens: 2_000_000, TotalCost: 120.0, ActualCost: 120.0},
		{UserID: 2, Model: "gpt-6-luna", Requests: 10, Tokens: 500_000, TotalCost: 10.0, ActualCost: 10.0},
		{UserID: 9, Model: "gpt-6.2-astra", Requests: 50, Tokens: 5_000_000, TotalCost: 300.0, ActualCost: 300.0},
	}
	hour1 := time.Date(2026, 12, 3, 12, 0, 0, 0, loc).UTC()
	hour2 := time.Date(2026, 12, 3, 13, 0, 0, 0, loc).UTC()
	repo.trendBuckets = []TeamQuotaTrendBucketRow{
		{Bucket: hour1, UserID: 1, Tokens: 1_200_000, TotalCost: 72.0},
		{Bucket: hour2, UserID: 1, Tokens: 800_000, TotalCost: 48.0},
		{Bucket: hour2, UserID: 2, Tokens: 500_000, TotalCost: 10.0},
		{Bucket: hour2, UserID: 9, Tokens: 5_000_000, TotalCost: 300.0},
	}

	svc := NewTeamQuotaService(settingRepo, accRepo, nil, repo)
	svc.nowFn = func() time.Time { return now }

	// 1. 排除账号 9（非车队成员）
	_, err = svc.UpdateAdminConfig(ctx, 1, UpdateTeamQuotaConfigInput{
		ExcludedUserIDs: []int64{9},
	})
	require.NoError(t, err)

	// 2. 验证重置卡升序排序、附加积分、剩余百分比及默认隐藏排除账号
	ovUser, err := svc.GetOverviewWithOptions(ctx, 2, false, true) // 普通用户传 includeExcluded 也不能看到排除账号
	require.NoError(t, err)
	require.NotNil(t, ovUser.Account)
	require.InDelta(t, 65.5, ovUser.Account.Remaining7dPercent, 0.01)
	require.NotNil(t, ovUser.Account.ResetCredits)
	require.Equal(t, 2, ovUser.Account.ResetCredits.AvailableCount)
	require.Len(t, ovUser.Account.ResetCredits.Credits, 2)
	require.Equal(t, "2026-12-08T00:00:00Z", ovUser.Account.ResetCredits.Credits[0].ExpiresAt)
	require.Equal(t, "2026-12-20T00:00:00Z", ovUser.Account.ResetCredits.Credits[1].ExpiresAt)
	require.NotNil(t, ovUser.Account.Credits)
	require.NotNil(t, ovUser.Account.Credits.Balance)
	require.Equal(t, "45822.47", *ovUser.Account.Credits.Balance)
	require.Equal(t, 1, ovUser.ExcludedHiddenCount)
	require.Len(t, ovUser.Members, 2)

	// 管理员显式开启 includeExcluded=true 可看到排除账号
	ovAdminShow, err := svc.GetOverviewWithOptions(ctx, 1, true, true)
	require.NoError(t, err)
	require.Equal(t, 0, ovAdminShow.ExcludedHiddenCount)
	require.Len(t, ovAdminShow.Members, 3)

	// 3. 验证「祈愿重置」计数累加与跨周期自动归零
	w1, err := svc.RecordResetWish(ctx, 2, false)
	require.NoError(t, err)
	require.Equal(t, 1, w1.Count)
	require.True(t, w1.MyWished)

	w2, err := svc.RecordResetWish(ctx, 1, true)
	require.NoError(t, err)
	require.Equal(t, 2, w2.Count)

	ovAfterWish, err := svc.GetOverview(ctx, 2, false)
	require.NoError(t, err)
	require.Equal(t, 2, ovAfterWish.ResetWish.Count)
	require.True(t, ovAfterWish.ResetWish.MyWished)

	// 4. 验证多时间窗用量分析（1d / 7d），排除账号不计入汇总与趋势图
	win1d, err := svc.GetUsageWindow(ctx, 2, false, "1d", false)
	require.NoError(t, err)
	require.Equal(t, TeamQuotaUsageWindow1d, win1d.Window)
	require.Equal(t, "hour", win1d.Trend.Granularity)
	require.Equal(t, 15, len(win1d.Trend.Buckets)) // 00:00 ~ 14:00 共 15 个小时桶
	require.Equal(t, 2, win1d.Summary.ActiveUsers)
	require.Equal(t, 2, win1d.Summary.TotalUsers)
	require.Equal(t, int64(30), win1d.Summary.Requests)
	require.Equal(t, int64(2_500_000), win1d.Summary.Tokens)
	require.InDelta(t, 130.0, win1d.Summary.StandardCost, 0.01)
	require.InDelta(t, 52.0, win1d.Summary.CostPerMillionTokens, 0.01) // $130 / 2.5M = $52/1M
	require.Equal(t, 1, win1d.ExcludedHiddenCount)
	require.Len(t, win1d.Trend.Series, 2) // 不含被排除的 user 9
	require.Equal(t, int64(1), win1d.Trend.Series[0].UserID)

	win7d, err := svc.GetUsageWindow(ctx, 1, true, "7d", true)
	require.NoError(t, err)
	require.Equal(t, TeamQuotaUsageWindow7d, win7d.Window)
	require.Equal(t, "day", win7d.Trend.Granularity)
	require.Equal(t, 7, len(win7d.Trend.Buckets))
	require.Equal(t, 0, win7d.ExcludedHiddenCount)
	require.Equal(t, 3, win7d.Summary.TotalUsers)

	// 5. 推进至下个 7d 周期，祈愿重置计数自动归零
	nextReset := resetAt.Add(7 * 24 * time.Hour)
	nowNext := resetAt.Add(2 * time.Hour)
	svc.nowFn = func() time.Time { return nowNext }
	accRepo.accounts[0].Extra["codex_7d_reset_at"] = nextReset.Format(time.RFC3339)
	accRepo.accounts[0].Extra["codex_usage_updated_at"] = nowNext.Format(time.RFC3339)
	svc.invalidateCaches()

	ovNext, err := svc.GetOverview(ctx, 2, false)
	require.NoError(t, err)
	require.Equal(t, 0, ovNext.ResetWish.Count)
	require.False(t, ovNext.ResetWish.MyWished)
}

func TestTeamQuotaMemberSumReconcilesWithAccountRemaining(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	resetAt := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

	users := []TeamQuotaMemberUser{
		{ID: 1, Email: "alice@example.com", Username: "Alice", Role: RoleAdmin, Status: StatusActive},
		{ID: 2, Email: "bob@example.com", Username: "Bob", Role: RoleUser, Status: StatusActive},
		{ID: 3, Email: "carol@example.com", Username: "Carol", Role: RoleUser, Status: StatusActive},
		{ID: 4, Email: "dave@example.com", Username: "Dave", Role: RoleUser, Status: StatusActive},
	}

	// 上游真实 7d 已用 42.5%（剩余 57.5%），但仅靠默认 0.08 兜底系数算出来是 $1700*0.08=136%（严重偏离）
	accRepo := &memTeamQuotaAccountRepo{
		accounts: []Account{
			{
				ID:          17,
				Name:        "Pro 200",
				Platform:    PlatformOpenAI,
				Type:        AccountTypeOAuth,
				Status:      StatusActive,
				Schedulable: true,
				Extra: map[string]any{
					"chatgpt_plan_type":       "pro",
					"codex_7d_used_percent":   42.5,
					"codex_7d_window_minutes": 10080,
					"codex_7d_reset_at":       resetAt.Format(time.RFC3339),
					"codex_usage_updated_at":  now.Format(time.RFC3339),
				},
			},
		},
	}
	settingRepo := newMemTeamQuotaSettingRepo()
	repo := newMemTeamQuotaRepo(users)
	// 手动配置模型相对权重 2:1（astra=0.10, sol=0.05），保底 luna=0，测试守恒校准既守恒又保留相对比例
	svc := NewTeamQuotaService(settingRepo, accRepo, nil, repo)
	svc.nowFn = func() time.Time { return now }
	_, err := svc.UpdateAdminConfig(ctx, 1, UpdateTeamQuotaConfigInput{
		ModelWeightsOverride: map[string]float64{
			"gpt-6.2-astra": 0.10,
			"gpt-6.2-sol":   0.05,
		},
	})
	require.NoError(t, err)

	// Alice: astra $100 (raw 10) + sol $100 (raw 5) + luna $500 (0) => raw 15
	// Bob:   astra $100 (raw 10) => raw 10
	// Carol: sol   $200 (raw 10) => raw 10
	// Dave:  astra $50  (raw 5)  => raw 5
	// 原始总计 = 40，校准到真实 42.5% 后：
	// Alice = 15.94, Bob = 10.62/10.63, Carol = 10.62/10.63, Dave = 5.31 -> 精确和为 42.50%
	// 且 4 位成员均未超 25% 上限，因此 ∑ RemainingPct 必须精确等于 57.50% == Remaining7dPercent！
	repo.usage = []TeamQuotaUserModelUsage{
		{UserID: 1, Model: "gpt-6.2-astra", Requests: 10, Tokens: 100000, TotalCost: 100, ActualCost: 100},
		{UserID: 1, Model: "gpt-6.2-sol", Requests: 10, Tokens: 100000, TotalCost: 100, ActualCost: 100},
		{UserID: 1, Model: "gpt-6-luna", Requests: 50, Tokens: 500000, TotalCost: 500, ActualCost: 500},
		{UserID: 2, Model: "gpt-6.2-astra", Requests: 10, Tokens: 100000, TotalCost: 100, ActualCost: 100},
		{UserID: 3, Model: "gpt-6.2-sol", Requests: 20, Tokens: 200000, TotalCost: 200, ActualCost: 200},
		{UserID: 4, Model: "gpt-6.2-astra", Requests: 5, Tokens: 50000, TotalCost: 50, ActualCost: 50},
	}
	svc.invalidateCaches()

	ov, err := svc.GetOverview(ctx, 1, true)
	require.NoError(t, err)
	require.NotNil(t, ov.Account)
	require.InDelta(t, 42.5, ov.Account.Used7dPercent, 0.001)
	require.InDelta(t, 57.5, ov.Account.Remaining7dPercent, 0.001)

	var sumUsed, sumRemain float64
	byUID := make(map[int64]TeamQuotaMemberRow)
	for _, m := range ov.Members {
		sumUsed += m.CycleUsedPct
		sumRemain += m.RemainingPct
		byUID[m.UserID] = m
		var modelSum float64
		for _, mb := range m.Models {
			if mb.Protected {
				require.Equal(t, 0.0, mb.EstimatedPct)
			}
			modelSum += mb.EstimatedPct
		}
		require.InDelta(t, m.CycleUsedPct, modelSum, 0.01, "member %d model breakdown must sum to cycle_used_pct", m.UserID)
	}
	require.InDelta(t, 42.5, sumUsed, 0.01, "sum of member cycle_used_pct must equal account used_7d_percent")
	require.InDelta(t, 57.5, sumRemain, 0.01, "sum of member remaining_pct must equal account remaining_7d_percent")
	// 验证相对权重 2:1 保持不变：Bob ($100 astra) 与 Carol ($200 sol) 占比相等
	require.InDelta(t, byUID[2].CycleUsedPct, byUID[3].CycleUsedPct, 0.02)
	// 新纪元 0 样本时也能按本周期付费消费（$550 / 42.5% ≈ $1294.12，不含 luna $500）推算满血容量
	require.NotNil(t, ov.Fit)
	require.InDelta(t, 1294.12, ov.Fit.EstimatedFullCycleUSD, 0.5)

	// 验证 GetUsageWindow("reset") 分模型明细同样与成员 cycle_used_pct 严格一致
	winReset, err := svc.GetUsageWindow(ctx, 1, true, "reset", false)
	require.NoError(t, err)
	for _, u := range winReset.Users {
		var mSum float64
		for _, mb := range u.Models {
			mSum += mb.EstimatedPct
		}
		require.InDelta(t, u.CycleUsedPct, mSum, 0.01, "reset window model sum must match user cycle_used_pct")
	}
}

func TestTeamQuotaFitIgnoresStaleDipsExpiredZerosAndCycleKeyJitter(t *testing.T) {
	cfg := DefaultTeamQuotaConfig()
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	// 重置时间正好卡在 10 分钟分桶边界 03:05:00 附近，±5 秒抖动产生两个不同 cycle_key
	resetA := time.Date(2026, 12, 8, 3, 4, 55, 0, time.UTC) // -> 03:00Z
	resetB := time.Date(2026, 12, 8, 3, 5, 5, 0, time.UTC)  // -> 03:10Z
	require.NotEqual(t, BuildTeamQuotaCycleKey(resetA), BuildTeamQuotaCycleKey(resetB))

	// 真实权重：gpt-6.2-astra = 0.10 %/USD
	// 混入：
	// 1) cycle_key 在 resetA / resetB 间反复横跳；
	// 2) 并发流式旧头导致 10% -> 9% -> 10% 瞬时回退（期间只有 luna 消费，旧代码会误建假区间并报保底模型漂移）；
	// 3) 周期过期后被误写入末尾的 0% 脏样本。
	samples := []TeamQuotaSample{
		{ID: 1, AccountID: 17, EpochID: 1, CycleKey: BuildTeamQuotaCycleKey(resetA), ResetAt: resetA, UsedPercent: 0, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0},
		{ID: 2, AccountID: 17, EpochID: 1, CycleKey: BuildTeamQuotaCycleKey(resetB), ResetAt: resetB, UsedPercent: 10, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0.Add(2 * time.Hour)},
		// 瞬时旧头回退 10 -> 9 -> 10
		{ID: 3, AccountID: 17, EpochID: 1, CycleKey: BuildTeamQuotaCycleKey(resetA), ResetAt: resetA, UsedPercent: 9, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0.Add(2*time.Hour + 2*time.Minute)},
		{ID: 4, AccountID: 17, EpochID: 1, CycleKey: BuildTeamQuotaCycleKey(resetB), ResetAt: resetB, UsedPercent: 10, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0.Add(2*time.Hour + 4*time.Minute)},
		{ID: 5, AccountID: 17, EpochID: 1, CycleKey: BuildTeamQuotaCycleKey(resetA), ResetAt: resetA, UsedPercent: 25, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0.Add(5 * time.Hour)},
		{ID: 6, AccountID: 17, EpochID: 1, CycleKey: BuildTeamQuotaCycleKey(resetB), ResetAt: resetB, UsedPercent: 45, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0.Add(8 * time.Hour)},
		// 窗口过期后被误写入的 0% 脏样本
		{ID: 7, AccountID: 17, EpochID: 1, CycleKey: BuildTeamQuotaCycleKey(resetB), ResetAt: resetB, UsedPercent: 0, WindowMinutes: 10080, PlanType: "pro", ObservedAt: resetB.Add(2 * time.Minute)},
	}

	// 模拟连续时间轴消费：只在真实上升区间有 astra 消费，在旧头抖动 2h02m~2h04m 期间只有保底 luna 消费
	type tx struct {
		at    time.Time
		model string
		cost  float64
	}
	txs := []tx{
		{at: t0.Add(1 * time.Hour), model: "gpt-6.2-astra", cost: 100.0},
		{at: t0.Add(2*time.Hour + 3*time.Minute), model: "gpt-6-luna", cost: 50.0},
		{at: t0.Add(4 * time.Hour), model: "gpt-6.2-astra", cost: 150.0},
		{at: t0.Add(7 * time.Hour), model: "gpt-6.2-astra", cost: 200.0},
	}

	report := ComputeTeamQuotaFitReport(cfg, samples, map[string]float64{"gpt-6.2-astra": 450, "gpt-6-luna": 50}, func(from, to time.Time) ([]TeamQuotaIntervalModelSpend, error) {
		agg := make(map[string]float64)
		for _, item := range txs {
			if !item.at.Before(from) && item.at.Before(to) {
				agg[item.model] += item.cost
			}
		}
		var out []TeamQuotaIntervalModelSpend
		for m, c := range agg {
			out = append(out, TeamQuotaIntervalModelSpend{Model: m, TotalCost: c, Requests: 1})
		}
		return out, nil
	}, resetB.Add(10*time.Minute))

	require.Equal(t, 1, report.TotalCyclesInEpoch, "reset_at jitter across 10m boundary must merge into 1 cycle")
	require.Empty(t, report.ProtectedModelDriftWarning, "stale dip must not trigger false protected model drift warning")
	require.Len(t, report.Cycles, 1)
	require.InDelta(t, 45.0, report.Cycles[0].EndPct, 0.01, "expired trailing 0% sample must be stripped")
	require.InDelta(t, 1000.0, report.EstimatedFullCycleUSD, 5.0, "full cycle USD must match paid spend / deltaPct")
	require.NotNil(t, report.GlobalR2)
	require.Greater(t, *report.GlobalR2, 0.99)

	byModel := make(map[string]TeamQuotaFitModelResult)
	for _, m := range report.Models {
		byModel[m.Model] = m
	}
	require.InDelta(t, 0.10, byModel["gpt-6.2-astra"].PctPerUSD, 0.002)
}

func TestTeamQuotaFitDenseIntegerStepsAndPriorShrinkage(t *testing.T) {
	cfg := DefaultTeamQuotaConfig()
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	resetAt := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	ck := BuildTeamQuotaCycleKey(resetAt)

	// 模拟真实线上每 15 分钟跳 1% 的密集整数采样（共 20% 进度，附带偶发极小额模型和随机量化噪声）
	samples := []TeamQuotaSample{
		{ID: 1, AccountID: 17, EpochID: 1, CycleKey: ck, ResetAt: resetAt, UsedPercent: 0, WindowMinutes: 10080, PlanType: "pro", ObservedAt: t0},
	}
	type tx struct {
		at    time.Time
		model string
		cost  float64
	}
	var txs []tx
	for step := 1; step <= 20; step++ {
		at := t0.Add(time.Duration(step) * 15 * time.Minute)
		samples = append(samples, TeamQuotaSample{
			ID: int64(step + 1), AccountID: 17, EpochID: 1, CycleKey: ck, ResetAt: resetAt,
			UsedPercent: float64(step), WindowMinutes: 10080, PlanType: "pro", ObservedAt: at,
		})
		// 主力模型每 1% 约 $10（真实 0.10 %/USD），夹杂轻微截断波动
		cost := 10.0
		if step%2 == 0 {
			cost = 10.5
		} else {
			cost = 9.5
		}
		txs = append(txs, tx{at: at.Add(-5 * time.Minute), model: "gpt-6.2-astra", cost: cost})
		// 第 5 步偶发一笔 $0.30 小模型，验证不会因极小消费引发系数爆炸或因整周期消耗误判置信度
		if step == 5 {
			txs = append(txs, tx{at: at.Add(-3 * time.Minute), model: "gpt-5.2-rare", cost: 0.30})
		}
	}

	report := ComputeTeamQuotaFitReport(cfg, samples, map[string]float64{
		"gpt-6.2-astra": 200.0,
		"gpt-5.2-rare":  100.0, // 模拟采样前已有 $100 消费，但拟合区间内仅 $0.30
	}, func(from, to time.Time) ([]TeamQuotaIntervalModelSpend, error) {
		agg := make(map[string]float64)
		for _, item := range txs {
			if !item.at.Before(from) && item.at.Before(to) {
				agg[item.model] += item.cost
			}
		}
		var out []TeamQuotaIntervalModelSpend
		for m, c := range agg {
			out = append(out, TeamQuotaIntervalModelSpend{Model: m, TotalCost: c, Requests: 1})
		}
		return out, nil
	}, t0.Add(6*time.Hour))

	require.NotNil(t, report.GlobalR2, "dense integer 1% steps must still yield a valid R2")
	require.Greater(t, *report.GlobalR2, 0.90, "R2 must not collapse to negative on constant 1% integer ticks")
	byModel := make(map[string]TeamQuotaFitModelResult)
	for _, m := range report.Models {
		byModel[m.Model] = m
	}
	require.InDelta(t, 0.10, byModel["gpt-6.2-astra"].PctPerUSD, 0.005)
	require.Equal(t, "high", byModel["gpt-6.2-astra"].Confidence)
	// gpt-5.2-rare 区间内仅出现 1 次且消费 $0.30，必须维持 low/fallback 且拟合值不爆炸
	require.Equal(t, "low", byModel["gpt-5.2-rare"].Confidence)
	require.Equal(t, "fallback", byModel["gpt-5.2-rare"].EffectiveSource)
	require.Less(t, byModel["gpt-5.2-rare"].FittedPctPerUSD, 0.25)
}

func TestTeamQuotaRecordSampleGuardsExpiredWindowAndMinorDip(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	resetAt := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

	settingRepo := newMemTeamQuotaSettingRepo()
	repo := newMemTeamQuotaRepo(nil)
	svc := NewTeamQuotaService(settingRepo, &memTeamQuotaAccountRepo{}, nil, repo)
	svc.nowFn = func() time.Time { return now }
	cfg := DefaultTeamQuotaConfig()
	ck := BuildTeamQuotaCycleKey(resetAt)

	// 1. 正常写入 31%
	svc.recordSampleFromAccountView(ctx, &cfg, &TeamQuotaAccountView{
		ID: 17, Window7dValid: true, Window7dMinutes: 10080, Reset7dAt: &resetAt, CycleKey: ck, Used7dPercent: 31, UpdatedAt: &now,
	})
	require.Len(t, repo.samples, 1)

	// 2. 同周期流式旧头回退至 30% -> 必须被拒绝
	t1 := now.Add(time.Minute)
	svc.nowFn = func() time.Time { return t1 }
	svc.recordSampleFromAccountView(ctx, &cfg, &TeamQuotaAccountView{
		ID: 17, Window7dValid: true, Window7dMinutes: 10080, Reset7dAt: &resetAt, CycleKey: ck, Used7dPercent: 30, UpdatedAt: &t1,
	})
	require.Len(t, repo.samples, 1, "minor backward dip in same cycle must be ignored")

	// 3. 窗口过期后（now >= resetAt）归零快照 -> 必须被拒绝写入旧周期
	tExpired := resetAt.Add(2 * time.Minute)
	svc.nowFn = func() time.Time { return tExpired }
	svc.recordSampleFromAccountView(ctx, &cfg, &TeamQuotaAccountView{
		ID: 17, Window7dValid: true, Window7dMinutes: 10080, Reset7dAt: &resetAt, CycleKey: ck, Used7dPercent: 0, UpdatedAt: &tExpired,
	})
	require.Len(t, repo.samples, 1, "expired window 0% sample must not be written into old cycle")

	// 4. 周期内真实使用重置卡骤降至 0%（仍在 resetAt 之前）-> 正常记录
	tResetCard := now.Add(2 * time.Hour)
	svc.nowFn = func() time.Time { return tResetCard }
	svc.recordSampleFromAccountView(ctx, &cfg, &TeamQuotaAccountView{
		ID: 17, Window7dValid: true, Window7dMinutes: 10080, Reset7dAt: &resetAt, CycleKey: ck, Used7dPercent: 0, UpdatedAt: &tResetCard,
	})
	require.Len(t, repo.samples, 2, "genuine reset-credit drop from 31% to 0% should be recorded")
}
