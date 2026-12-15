package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const teamQuotaResetCreditsProbeInterval = 30 * time.Minute

type teamQuotaResetWishRecord struct {
	CycleKey  string    `json:"cycle_key"`
	Count     int       `json:"count"`
	UserIDs   []int64   `json:"user_ids,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// persistQuotaUsageSnapshot 将 /wham/usage 与 /wham/rate-limit-reset-credits 完整探测结果同步到账号 Extra，
// 确保 7d 进度、附加积分与可用重置卡列表（含过期时间）始终新鲜。
func (s *TeamQuotaService) persistQuotaUsageSnapshot(ctx context.Context, acc *Account, usage *OpenAIQuotaUsage, now time.Time) {
	if s == nil || s.accountRepo == nil || acc == nil || usage == nil {
		return
	}
	updates := buildOpenAIAutoResetUsageUpdates(usage, now)
	if updates == nil {
		updates = make(map[string]any)
	}
	if planType := strings.TrimSpace(usage.PlanType); planType != "" {
		updates["chatgpt_plan_type"] = planType
	}
	if usage.Credits != nil {
		updates[openaiQuotaCreditsKey] = openAICreditsSnapshot{
			Credits:   usage.Credits,
			FetchedAt: usage.FetchedAt,
		}
	}
	if usage.RateLimitResetCredits != nil && (usage.RateLimitResetCredits.AvailableCount == 0 || len(usage.RateLimitResetCredits.Credits) > 0) {
		updates[openaiQuotaResetCreditsKey] = usage.RateLimitResetCredits
	}
	if len(updates) == 0 {
		return
	}
	_ = s.accountRepo.UpdateExtra(ctx, acc.ID, updates)
	mergeAccountExtra(acc, updates)
	s.mu.Lock()
	s.lastResetCreditsProbe = now
	s.mu.Unlock()
}

func (s *TeamQuotaService) loadResetWishState(ctx context.Context, cycleKey string, viewerUserID int64) TeamQuotaResetWishState {
	state := TeamQuotaResetWishState{CycleKey: cycleKey}
	if s == nil || s.settingRepo == nil || cycleKey == "" {
		return state
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyTeamQuotaResetWish)
	if err != nil || strings.TrimSpace(raw) == "" {
		return state
	}
	var rec teamQuotaResetWishRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return state
	}
	if rec.CycleKey != cycleKey {
		// 周期切换后自动归零
		return state
	}
	state.Count = rec.Count
	if !rec.UpdatedAt.IsZero() {
		ts := rec.UpdatedAt.UTC()
		state.UpdatedAt = &ts
	}
	for _, uid := range rec.UserIDs {
		if uid == viewerUserID {
			state.MyWished = true
			break
		}
	}
	return state
}

// RecordResetWish 记录一次「祈愿重置」点击（仅表达重置意愿，不消耗上游重置卡；随 7d 周期自动归零）。
func (s *TeamQuotaService) RecordResetWish(ctx context.Context, actorUserID int64, isAdmin bool) (*TeamQuotaResetWishState, error) {
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled && !isAdmin {
		return nil, ErrTeamQuotaDisabled
	}
	snap, err := s.getOrBuildEvalSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	if snap.Account == nil || snap.Account.CycleKey == "" {
		return nil, ErrTeamQuotaNoAccount
	}

	s.wishMu.Lock()
	defer s.wishMu.Unlock()

	cycleKey := snap.Account.CycleKey
	var rec teamQuotaResetWishRecord
	if s.settingRepo != nil {
		if raw, gErr := s.settingRepo.GetValue(ctx, SettingKeyTeamQuotaResetWish); gErr == nil && strings.TrimSpace(raw) != "" {
			_ = json.Unmarshal([]byte(raw), &rec)
		}
	}
	if rec.CycleKey != cycleKey {
		rec = teamQuotaResetWishRecord{CycleKey: cycleKey}
	}
	rec.Count++
	rec.UpdatedAt = s.now()

	seen := false
	for _, uid := range rec.UserIDs {
		if uid == actorUserID {
			seen = true
			break
		}
	}
	if !seen && actorUserID > 0 {
		rec.UserIDs = append(rec.UserIDs, actorUserID)
	}

	if s.settingRepo != nil {
		data, err := json.Marshal(rec)
		if err != nil {
			return nil, err
		}
		if err := s.settingRepo.Set(ctx, SettingKeyTeamQuotaResetWish, string(data)); err != nil {
			return nil, err
		}
	}

	ts := rec.UpdatedAt.UTC()
	return &TeamQuotaResetWishState{
		CycleKey:  rec.CycleKey,
		Count:     rec.Count,
		MyWished:  true,
		UpdatedAt: &ts,
	}, nil
}

// NormalizeTeamQuotaUsageWindow 规范化用量分析时间窗参数，默认返回当前重置周期 reset。
func NormalizeTeamQuotaUsageWindow(raw string) TeamQuotaUsageWindow {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1d", "today":
		return TeamQuotaUsageWindow1d
	case "24h":
		return TeamQuotaUsageWindow24h
	case "7d":
		return TeamQuotaUsageWindow7d
	case "30d":
		return TeamQuotaUsageWindow30d
	default:
		return TeamQuotaUsageWindowReset
	}
}

func resolveTeamQuotaWindowBounds(
	window TeamQuotaUsageWindow,
	account *TeamQuotaAccountView,
	now time.Time,
	loc *time.Location,
) (from, to time.Time, granularity string) {
	nowCN := now.In(loc)
	to = now.UTC().Add(time.Minute)
	switch window {
	case TeamQuotaUsageWindow1d:
		startCN := time.Date(nowCN.Year(), nowCN.Month(), nowCN.Day(), 0, 0, 0, 0, loc)
		return startCN.UTC(), to, "hour"
	case TeamQuotaUsageWindow24h:
		startCN := nowCN.Truncate(time.Hour).Add(-23 * time.Hour)
		return startCN.UTC(), to, "hour"
	case TeamQuotaUsageWindow7d:
		startCN := time.Date(nowCN.Year(), nowCN.Month(), nowCN.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -6)
		return startCN.UTC(), to, "day"
	case TeamQuotaUsageWindow30d:
		startCN := time.Date(nowCN.Year(), nowCN.Month(), nowCN.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -29)
		return startCN.UTC(), to, "day"
	default: // TeamQuotaUsageWindowReset
		start := now.UTC().Add(-teamQuotaCycleDuration)
		if account != nil && !account.CycleStartedAt.IsZero() {
			start = account.CycleStartedAt.UTC()
		}
		// 若本周期超过 72 小时则仍按小时展示至多 168 桶，前端图表自适应刻度
		return start, to, "hour"
	}
}

// GetUsageWindow 返回完整平移自旧「额度与用量」的多时间窗分析（5 时间窗、汇总卡、Token 趋势图、成员与模型明细）。
func (s *TeamQuotaService) GetUsageWindow(
	ctx context.Context,
	viewerUserID int64,
	isAdmin bool,
	rawWindow string,
	includeExcluded bool,
) (*TeamQuotaUsageWindowResponse, error) {
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled && !isAdmin {
		return nil, ErrTeamQuotaDisabled
	}
	snap, err := s.getOrBuildEvalSnapshot(ctx)
	if err != nil {
		return nil, err
	}

	window := NormalizeTeamQuotaUsageWindow(rawWindow)
	loc, locErr := time.LoadLocation("Asia/Shanghai")
	if locErr != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := s.now()
	from, to, granularity := resolveTeamQuotaWindowBounds(window, snap.Account, now, loc)

	var usageRows []TeamQuotaUserModelUsage
	var trendRows []TeamQuotaTrendBucketRow
	if snap.Account != nil && s.repo != nil {
		if rows, uErr := s.repo.QueryUserModelUsage(ctx, snap.Account.ID, from, to); uErr == nil {
			usageRows = rows
		}
		if rows, tErr := s.repo.QueryUserTrendBuckets(ctx, snap.Account.ID, from, to, granularity); tErr == nil {
			trendRows = rows
		}
	}

	showEmails := isAdmin || cfg.ShowMemberEmails
	showExcluded := isAdmin && includeExcluded

	// 成员基础标签与过滤集合
	visibleMembers := make(map[int64]TeamQuotaMemberRow, len(snap.MembersOrdered))
	excludedHidden := 0
	aliasSeq := 0
	for _, m := range snap.MembersOrdered {
		if m.Excluded && !showExcluded {
			excludedHidden++
			continue
		}
		aliasSeq++
		cloned := m
		cloned.IsMe = m.UserID == viewerUserID
		if !showEmails && !cloned.IsMe {
			cloned.DisplayName = fmt.Sprintf("成员 #%d", aliasSeq)
			cloned.Email = ""
		}
		visibleMembers[cloned.UserID] = cloned
	}

	// 按用户聚合选定时间窗的用量和模型明细
	usageByUser := make(map[int64][]TeamQuotaUserModelUsage)
	for _, r := range usageRows {
		if _, ok := visibleMembers[r.UserID]; !ok {
			continue
		}
		usageByUser[r.UserID] = append(usageByUser[r.UserID], r)
	}

	users := make([]TeamQuotaWindowUserRow, 0, len(visibleMembers))
	summary := TeamQuotaUsageSummary{
		TotalUsers: len(visibleMembers),
	}

	calScale := snap.CycleCalibrationScale
	if calScale <= 0 || math.IsNaN(calScale) || math.IsInf(calScale, 0) {
		calScale = 1.0
	}

	for _, m := range snap.MembersOrdered {
		vm, ok := visibleMembers[m.UserID]
		if !ok {
			continue
		}
		var reqs, toks int64
		var stdCost, actCost float64
		userUsageRows := usageByUser[vm.UserID]
		models := make([]TeamQuotaWindowModelRow, 0, len(userUsageRows))

		rawModelPcts := make([]float64, len(userUsageRows))
		for j, mu := range userUsageRows {
			mName := strings.ToLower(strings.TrimSpace(mu.Model))
			if cfg.IsProtectedModel(mName) {
				continue
			}
			weight := cfg.FallbackPctPerUSD
			if w, exists := snap.EffectiveMap[mName]; exists {
				weight = w
			}
			rawModelPcts[j] = mu.TotalCost * weight
		}
		var calibratedResetModels []float64
		if window == TeamQuotaUsageWindowReset && vm.CycleUsedPct > 0 && len(userUsageRows) > 0 {
			calibratedResetModels = distributeRoundedPercentages(rawModelPcts, vm.CycleUsedPct)
		}

		for j, mu := range userUsageRows {
			mName := strings.ToLower(strings.TrimSpace(mu.Model))
			isProt := cfg.IsProtectedModel(mName)
			estPct := 0.0
			if !isProt {
				if window == TeamQuotaUsageWindowReset && j < len(calibratedResetModels) {
					estPct = calibratedResetModels[j]
				} else {
					estPct = teamQuotaRoundTo(rawModelPcts[j]*calScale, 2)
				}
			}
			cpm := 0.0
			if mu.Tokens > 0 {
				cpm = (mu.TotalCost / float64(mu.Tokens)) * 1_000_000.0
			}
			reqs += mu.Requests
			toks += mu.Tokens
			stdCost += mu.TotalCost
			actCost += mu.ActualCost
			models = append(models, TeamQuotaWindowModelRow{
				Model:                mName,
				Requests:             mu.Requests,
				Tokens:               mu.Tokens,
				StandardCost:         teamQuotaRoundTo(mu.TotalCost, 4),
				ActualCost:           teamQuotaRoundTo(mu.ActualCost, 4),
				CostPerMillionTokens: teamQuotaRoundTo(cpm, 4),
				EstimatedPct:         estPct,
				Protected:            isProt,
			})
		}
		sort.Slice(models, func(i, j int) bool {
			return models[i].StandardCost > models[j].StandardCost
		})

		userCPM := 0.0
		if toks > 0 {
			userCPM = (stdCost / float64(toks)) * 1_000_000.0
		}
		if reqs > 0 {
			summary.ActiveUsers++
		}
		summary.Requests += reqs
		summary.Tokens += toks
		summary.StandardCost += stdCost
		summary.ActualCost += actCost

		users = append(users, TeamQuotaWindowUserRow{
			UserID:               vm.UserID,
			DisplayName:          vm.DisplayName,
			Email:                vm.Email,
			Role:                 vm.Role,
			IsMe:                 vm.IsMe,
			Excluded:             vm.Excluded,
			Requests:             reqs,
			Tokens:               toks,
			StandardCost:         teamQuotaRoundTo(stdCost, 4),
			ActualCost:           teamQuotaRoundTo(actCost, 4),
			CostPerMillionTokens: teamQuotaRoundTo(userCPM, 4),
			BaseSharePct:         vm.BaseSharePct,
			NetTransferPct:       vm.NetTransferPct,
			LoanCarryoverPct:     vm.LoanCarryoverPct,
			EffectiveLimitPct:    vm.EffectiveLimitPct,
			CycleUsedPct:         vm.CycleUsedPct,
			ShareIdleEnabled:     vm.ShareIdleEnabled,
			IsOverCap:            vm.IsOverCap,
			IsRestrictedNow:      vm.IsRestrictedNow,
			Models:               models,
		})
	}

	summary.StandardCost = teamQuotaRoundTo(summary.StandardCost, 4)
	summary.ActualCost = teamQuotaRoundTo(summary.ActualCost, 4)
	if summary.Tokens > 0 {
		summary.CostPerMillionTokens = teamQuotaRoundTo((summary.StandardCost/float64(summary.Tokens))*1_000_000.0, 4)
	}

	// 按该时间窗标准费用降序、Tokens 降序排列
	sort.Slice(users, func(i, j int) bool {
		if users[i].Excluded != users[j].Excluded {
			return !users[i].Excluded
		}
		if users[i].StandardCost != users[j].StandardCost {
			return users[i].StandardCost > users[j].StandardCost
		}
		if users[i].Tokens != users[j].Tokens {
			return users[i].Tokens > users[j].Tokens
		}
		return users[i].UserID < users[j].UserID
	})

	// 构造连续时间桶趋势图（Asia/Shanghai 时区）
	buckets := buildContiguousBuckets(from, now, granularity, loc)
	bucketIdx := make(map[string]int, len(buckets))
	for i, b := range buckets {
		bucketIdx[b] = i
	}

	totalTokens := make([]int64, len(buckets))
	totalCost := make([]float64, len(buckets))
	seriesByUID := make(map[int64]*TeamQuotaTrendSeries)
	userTotalTokens := make(map[int64]int64)

	for _, tr := range trendRows {
		vm, ok := visibleMembers[tr.UserID]
		if !ok {
			continue
		}
		key := formatTrendBucketKey(tr.Bucket.In(loc), granularity)
		idx, ok := bucketIdx[key]
		if !ok {
			continue
		}
		ser, exists := seriesByUID[tr.UserID]
		if !exists {
			ser = &TeamQuotaTrendSeries{
				UserID:      vm.UserID,
				DisplayName: vm.DisplayName,
				Tokens:      make([]int64, len(buckets)),
				Cost:        make([]float64, len(buckets)),
			}
			seriesByUID[tr.UserID] = ser
		}
		ser.Tokens[idx] += tr.Tokens
		ser.Cost[idx] = teamQuotaRoundTo(ser.Cost[idx]+tr.TotalCost, 4)
		totalTokens[idx] += tr.Tokens
		totalCost[idx] = teamQuotaRoundTo(totalCost[idx]+tr.TotalCost, 4)
		userTotalTokens[tr.UserID] += tr.Tokens
	}

	series := make([]TeamQuotaTrendSeries, 0, len(seriesByUID))
	for _, ser := range seriesByUID {
		series = append(series, *ser)
	}
	sort.Slice(series, func(i, j int) bool {
		if userTotalTokens[series[i].UserID] != userTotalTokens[series[j].UserID] {
			return userTotalTokens[series[i].UserID] > userTotalTokens[series[j].UserID]
		}
		return series[i].UserID < series[j].UserID
	})

	return &TeamQuotaUsageWindowResponse{
		Window:   window,
		StartAt:  from,
		EndAt:    now,
		Timezone: "Asia/Shanghai",
		Summary:  summary,
		Trend: TeamQuotaTrendData{
			Granularity: granularity,
			Buckets:     buckets,
			Series:      series,
			TotalTokens: totalTokens,
			TotalCost:   totalCost,
		},
		Users:               users,
		ExcludedHiddenCount: excludedHidden,
		GeneratedAt:         now,
	}, nil
}

func formatTrendBucketKey(t time.Time, granularity string) string {
	if granularity == "day" {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02T15:00:00-07:00")
}

func buildContiguousBuckets(fromUTC, endUTC time.Time, granularity string, loc *time.Location) []string {
	start := fromUTC.In(loc)
	end := endUTC.In(loc)
	if start.After(end) {
		start = end
	}
	var buckets []string
	if granularity == "day" {
		cur := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
		endDay := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc)
		for !cur.After(endDay) && len(buckets) < 90 {
			buckets = append(buckets, cur.Format("2006-01-02"))
			cur = cur.AddDate(0, 0, 1)
		}
		return buckets
	}
	cur := time.Date(start.Year(), start.Month(), start.Day(), start.Hour(), 0, 0, 0, loc)
	endHour := time.Date(end.Year(), end.Month(), end.Day(), end.Hour(), 0, 0, 0, loc)
	// 防御极端跨度，最多生成 168 小时桶（7 天）
	if endHour.Sub(cur) > 168*time.Hour {
		cur = endHour.Add(-167 * time.Hour)
	}
	for !cur.After(endHour) && len(buckets) < 170 {
		buckets = append(buckets, cur.Format("2006-01-02T15:00:00-07:00"))
		cur = cur.Add(time.Hour)
	}
	return buckets
}

func sortResetCreditsAscending(src *OpenAIRateLimitResetCredits) *OpenAIRateLimitResetCredits {
	if src == nil {
		return nil
	}
	cp := &OpenAIRateLimitResetCredits{
		AvailableCount: src.AvailableCount,
	}
	if len(src.Credits) > 0 {
		cp.Credits = append([]OpenAIRateLimitResetCreditDetail(nil), src.Credits...)
		sort.Slice(cp.Credits, func(i, j int) bool {
			return cp.Credits[i].ExpiresAt < cp.Credits[j].ExpiresAt
		})
	}
	return cp
}

func clampPercentRemaining(used float64) float64 {
	return teamQuotaRoundTo(math.Max(0, math.Min(100, 100.0-used)), 2)
}
