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
					"codex_7d_used_percent":   68.0,
					"codex_7d_window_minutes": 10080,
					"codex_7d_reset_at":       resetAt.Format(time.RFC3339),
					"codex_usage_updated_at":  now.Format(time.RFC3339),
				},
			},
		},
	}
	settingRepo := newMemTeamQuotaSettingRepo()
	repo := newMemTeamQuotaRepo(users)
	// 默认兜底权重 0.08 %/USD：Alice 花 $275 -> 22.0%（超 20% 均分线）；Bob 花 $50 -> 4.0%
	repo.usage = []TeamQuotaUserModelUsage{
		{UserID: 1, Model: "gpt-6.2-astra", Requests: 30, Tokens: 100000, TotalCost: 275.0, ActualCost: 275.0},
		{UserID: 2, Model: "gpt-6.2-astra", Requests: 10, Tokens: 20000, TotalCost: 50.0, ActualCost: 50.0},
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

	// 4. 测试闲置共享池：Alice 花到 $350 (28% > 25%) 再次被拦；Carol 开启闲置共享（保留 5%，贡献 15%）后立即放行！
	repo.usage[0].TotalCost = 350.0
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
