package service

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// IsValidWeeklyWindowMinutes 判定上游返回的窗口分钟数是否为真正的 7d 周窗口。
// 显式拦截图片桥等端点返回的 24h (1440m) 瞬态窗口，避免污染周额度采样与拟合。
func IsValidWeeklyWindowMinutes(minutes int) bool {
	return minutes >= teamQuotaWeeklyWindowMinutesMin && minutes <= teamQuotaWeeklyWindowMinutesMax
}

// BuildTeamQuotaCycleKey 将 7d 重置时间按 10 分钟分桶生成稳定周期键，
// 避免上游 reset_after_seconds 轻微 ±60s 抖动把同一周期拆碎。
func BuildTeamQuotaCycleKey(resetAt time.Time) string {
	if resetAt.IsZero() {
		return ""
	}
	unix := resetAt.UTC().Unix()
	bucket := ((unix + teamQuotaCycleResetBucketSeconds/2) / teamQuotaCycleResetBucketSeconds) * teamQuotaCycleResetBucketSeconds
	return time.Unix(bucket, 0).UTC().Format("2006-01-02T15:04Z")
}

// EstimateCycleStart 从重置时间反推当前 7d 周期起点（早于重置时间 7 天）。
func EstimateCycleStart(resetAt time.Time, fallbackNow time.Time) time.Time {
	if !resetAt.IsZero() {
		return resetAt.UTC().Add(-teamQuotaCycleDuration)
	}
	return fallbackNow.UTC().Add(-teamQuotaCycleDuration)
}

const (
	// teamQuotaCycleMergeTolerance 允许上游 reset_after_seconds 轻微抖动跨过 10 分钟分桶边界时仍归入同一周期。
	teamQuotaCycleMergeTolerance = 2 * time.Hour
	// teamQuotaFitPriorLambda 先验中心化岭正则强度（等价于 $2 虚拟先验消费），抑制欠定/共线性/偶发小模型噪声爆炸。
	teamQuotaFitPriorLambda = 4.0
)

type teamQuotaFitInterval struct {
	CycleKey      string
	From          time.Time
	To            time.Time
	DeltaPct      float64
	ModelSpend    map[string]float64
	FreeSpend     float64
	RecencyWeight float64
}

type teamQuotaCycleGroup struct {
	CycleKey string
	EpochID  int64
	PlanType string
	ResetAt  time.Time
	Samples  []TeamQuotaSample
}

// groupSamplesByCycle 按有效 7d 窗口与相近 reset_at 归组（合并 10 分钟分桶边界抖动），
// 并剔除窗口过期瞬间误写入旧周期末尾的 0% 脏样本。
func groupSamplesByCycle(samples []TeamQuotaSample) []teamQuotaCycleGroup {
	if len(samples) == 0 {
		return nil
	}
	valid := make([]TeamQuotaSample, 0, len(samples))
	for _, s := range samples {
		if !IsValidWeeklyWindowMinutes(s.WindowMinutes) {
			continue
		}
		key := strings.TrimSpace(s.CycleKey)
		if key == "" {
			key = BuildTeamQuotaCycleKey(s.ResetAt)
		}
		if key == "" {
			continue
		}
		s.CycleKey = key
		valid = append(valid, s)
	}
	if len(valid) == 0 {
		return nil
	}

	// 先按 ResetAt 升序（无 ResetAt 则按 CycleKey）排列，便于把相近 ResetAt 合并为同一周期
	sort.Slice(valid, func(i, j int) bool {
		if !valid[i].ResetAt.Equal(valid[j].ResetAt) {
			return valid[i].ResetAt.Before(valid[j].ResetAt)
		}
		if valid[i].CycleKey != valid[j].CycleKey {
			return valid[i].CycleKey < valid[j].CycleKey
		}
		return valid[i].ObservedAt.Before(valid[j].ObservedAt)
	})

	groups := make([]teamQuotaCycleGroup, 0, 8)
	for _, s := range valid {
		merged := false
		for i := len(groups) - 1; i >= 0; i-- {
			g := &groups[i]
			sameKey := g.CycleKey == s.CycleKey
			closeReset := !g.ResetAt.IsZero() && !s.ResetAt.IsZero() && absDuration(s.ResetAt.Sub(g.ResetAt)) <= teamQuotaCycleMergeTolerance
			if sameKey || closeReset {
				g.Samples = append(g.Samples, s)
				if s.ResetAt.After(g.ResetAt) {
					g.ResetAt = s.ResetAt
				}
				if s.PlanType != "" {
					g.PlanType = s.PlanType
				}
				merged = true
				break
			}
			// 由于已按 ResetAt 升序，更早的组差距只会更大
			if !g.ResetAt.IsZero() && !s.ResetAt.IsZero() && s.ResetAt.Sub(g.ResetAt) > teamQuotaCycleMergeTolerance {
				break
			}
		}
		if !merged {
			groups = append(groups, teamQuotaCycleGroup{
				CycleKey: s.CycleKey,
				EpochID:  s.EpochID,
				PlanType: s.PlanType,
				ResetAt:  s.ResetAt,
				Samples:  []TeamQuotaSample{s},
			})
		}
	}

	out := make([]teamQuotaCycleGroup, 0, len(groups))
	for i := range groups {
		grp := &groups[i]
		sort.Slice(grp.Samples, func(a, b int) bool {
			if grp.Samples[a].ObservedAt.Equal(grp.Samples[b].ObservedAt) {
				return grp.Samples[a].ID < grp.Samples[b].ID
			}
			return grp.Samples[a].ObservedAt.Before(grp.Samples[b].ObservedAt)
		})
		// 剔除周期过期后残留写入旧 cycle_key 末尾的 0% 脏样本（如 85% -> 0% 且 ObservedAt >= ResetAt - 1m）
		grp.Samples = trimExpiredZeroTailSamples(grp.Samples, grp.ResetAt)
		if len(grp.Samples) == 0 {
			continue
		}
		// 统一使用组内最新 ResetAt 对应的规范 CycleKey
		if !grp.ResetAt.IsZero() {
			grp.CycleKey = BuildTeamQuotaCycleKey(grp.ResetAt)
		}
		out = append(out, *grp)
	}

	// 按周期重置时间升序（最新周期在末尾）
	sort.Slice(out, func(i, j int) bool {
		if out[i].ResetAt.Equal(out[j].ResetAt) {
			return out[i].CycleKey < out[j].CycleKey
		}
		return out[i].ResetAt.Before(out[j].ResetAt)
	})
	return out
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// trimExpiredZeroTailSamples 清除旧周期在 reset_at 之后被误写入的 0% 尾部脏样本。
func trimExpiredZeroTailSamples(samples []TeamQuotaSample, resetAt time.Time) []TeamQuotaSample {
	if len(samples) <= 1 || resetAt.IsZero() {
		return samples
	}
	cutoff := resetAt.UTC().Add(-time.Minute)
	end := len(samples)
	for end > 1 {
		last := samples[end-1]
		prev := samples[end-2]
		if last.UsedPercent <= 0.01 && prev.UsedPercent >= 0.5 && !last.ObservedAt.Before(cutoff) {
			end--
			continue
		}
		break
	}
	return samples[:end]
}

// isConfirmedMidCycleReset 判断某条骤降样本是否为真实的周期内重置（例如使用重置卡），
// 而非并发流式响应头乱序导致的瞬时小幅回退（例如 31% -> 30% -> 31%）。
func isConfirmedMidCycleReset(samples []TeamQuotaSample, idx int, anchorPct float64) bool {
	cur := samples[idx]
	// 必须从较高水位（>=10%）骤降至接近 0%（<=5%）
	if anchorPct < 10.0 || cur.UsedPercent > 5.0 || anchorPct-cur.UsedPercent < 10.0 {
		return false
	}
	// 若紧随其后的样本立即弹回旧高水位附近，说明只是乱序脏头，不是重置
	if idx+1 < len(samples) && samples[idx+1].UsedPercent >= anchorPct-2.0 {
		return false
	}
	return true
}

// chooseCycleMinIntervalDuration 根据周期采样跨度自适应选择最小切分时间窗，
// 把高频 1% 整数跳变合并为更具信噪比且 DeltaPct 自然波动的回归区间。
func chooseCycleMinIntervalDuration(samples []TeamQuotaSample) time.Duration {
	if len(samples) < 2 {
		return 0
	}
	span := samples[len(samples)-1].ObservedAt.Sub(samples[0].ObservedAt)
	// 若样本本身非常稀疏（平均间隔 >= 45 分钟），保留原有样本切分（兼容测试及稀疏轮询）
	avgGap := span / time.Duration(len(samples)-1)
	if avgGap >= 45*time.Minute {
		return 0
	}
	if span >= 12*time.Hour {
		return time.Hour
	}
	if span >= 2*time.Hour {
		return 30 * time.Minute
	}
	// 短时间高频突发（如 1.5h 内连跳 10+ 次 1%）也合并为 10 分钟窗口，压低截断与竞态噪声
	if len(samples) >= 8 && span >= 30*time.Minute {
		return 10 * time.Minute
	}
	return 0
}

// ComputeTeamQuotaFitReport 基于当前纪元的滚动近 N 个周期计算先验中心化非负最小二乘（NNLS）模型消耗系数。
// intervalLoader 按 (from, to) 加载该区间内分模型美元消耗，方便单测与真实 DB 解耦。
func ComputeTeamQuotaFitReport(
	cfg TeamQuotaConfig,
	samples []TeamQuotaSample,
	currentCycleModelSpend map[string]float64,
	intervalLoader func(from, to time.Time) ([]TeamQuotaIntervalModelSpend, error),
	now time.Time,
) *TeamQuotaFitReport {
	cfg = cfg.Normalize()
	report := &TeamQuotaFitReport{
		EpochID:            cfg.CurrentEpoch,
		EpochLabel:         cfg.EpochLabel,
		RollingCycles:      cfg.RollingCycles,
		Models:             []TeamQuotaFitModelResult{},
		Cycles:             []TeamQuotaFitCycleSummary{},
		UncalibratedModels: []TeamQuotaUncalibratedModel{},
		ComputedAt:         now.UTC(),
	}

	groups := groupSamplesByCycle(samples)
	report.TotalCyclesInEpoch = len(groups)

	// 仅取最近 rollingCycles 个周期参与滚动拟合，避免跨档位或陈旧历史污染系数。
	fitStartIdx := 0
	if len(groups) > cfg.RollingCycles {
		fitStartIdx = len(groups) - cfg.RollingCycles
	}

	allIntervals := make([]teamQuotaFitInterval, 0, 64)
	cycleSummaries := make([]TeamQuotaFitCycleSummary, 0, len(groups))
	cycleIntervalsMap := make(map[string][]teamQuotaFitInterval, len(groups))

	// 用于统计各模型在参与拟合周期内的回归区间总消耗与出现区间数
	modelFitSpend := make(map[string]float64)
	modelIntervalCount := make(map[string]int)
	protectedTotalSpend := make(map[string]float64)
	unexplainedWithFreeCount := 0
	unexplainedFreePctSum := 0.0

	usedCyclesCount := 0
	for idx, grp := range groups {
		usedInFit := idx >= fitStartIdx
		startSample := grp.Samples[0]
		endSample := grp.Samples[len(grp.Samples)-1]
		cycleStart := EstimateCycleStart(grp.ResetAt, startSample.ObservedAt)
		if startSample.ObservedAt.Before(cycleStart) {
			cycleStart = startSample.ObservedAt
		}

		// 周期内区间构造：
		// 1) 单调高水位过滤并发流式乱序回退，绝不因 1%~2% 瞬时回退重置锚点制造假区间；
		// 2) 高频 1% 整数采样按自适应时间窗合并，压低整数截断与记账时序误差。
		var cycleIntervals []teamQuotaFitInterval
		var cyclePaidSpend, cycleFreeSpend, cycleCoveredDeltaPct float64
		highWaterPct := startSample.UsedPercent

		if len(grp.Samples) >= 2 && intervalLoader != nil {
			// 近期周期给予更高权重（线性衰减 0.6..1.0），使 Pro200→Pro100 等策略微调更快收敛
			recency := 1.0
			if usedInFit && len(groups)-fitStartIdx > 1 {
				pos := float64(idx - fitStartIdx)
				span := float64(len(groups) - fitStartIdx - 1)
				recency = 0.6 + 0.4*(pos/span)
			}
			minIntervalDur := chooseCycleMinIntervalDuration(grp.Samples)

			recordSegment := func(fromSample, toSample TeamQuotaSample) {
				delta := toSample.UsedPercent - fromSample.UsedPercent
				if delta < 0.5 || !toSample.ObservedAt.After(fromSample.ObservedAt) {
					return
				}
				spends, err := intervalLoader(fromSample.ObservedAt, toSample.ObservedAt)
				if err != nil {
					return
				}
				paidMap := make(map[string]float64)
				var paidSum, freeSum float64
				for _, sp := range spends {
					m := strings.ToLower(strings.TrimSpace(sp.Model))
					if m == "" || sp.TotalCost <= 0 {
						continue
					}
					if cfg.IsProtectedModel(m) {
						freeSum += sp.TotalCost
						if usedInFit {
							protectedTotalSpend[m] += sp.TotalCost
						}
					} else {
						paidMap[m] += sp.TotalCost
						paidSum += sp.TotalCost
					}
				}
				cyclePaidSpend += paidSum
				cycleFreeSpend += freeSum
				cycleCoveredDeltaPct += delta

				// 仅在存在非保底付费消耗时进入回归矩阵，避免保底模型共线性污染
				if paidSum >= 0.01 {
					iv := teamQuotaFitInterval{
						CycleKey:      grp.CycleKey,
						From:          fromSample.ObservedAt,
						To:            toSample.ObservedAt,
						DeltaPct:      delta,
						ModelSpend:    paidMap,
						FreeSpend:     freeSum,
						RecencyWeight: recency,
					}
					cycleIntervals = append(cycleIntervals, iv)
					if usedInFit {
						allIntervals = append(allIntervals, iv)
						for m, cost := range paidMap {
							modelFitSpend[m] += cost
							modelIntervalCount[m]++
						}
					}
				} else if usedInFit && freeSum >= 5.0 && delta >= 1.0 {
					// 关键诊断：没有任何主力模型消耗、只有保底模型消耗，但周额度仍显著上升
					unexplainedWithFreeCount++
					unexplainedFreePctSum += delta
				}
			}

			anchor := grp.Samples[0]
			var pendingHigh *TeamQuotaSample
			for j := 1; j < len(grp.Samples); j++ {
				cur := grp.Samples[j]
				if cur.UsedPercent > highWaterPct {
					highWaterPct = cur.UsedPercent
				}
				if cur.UsedPercent < anchor.UsedPercent-0.5 {
					if isConfirmedMidCycleReset(grp.Samples, j, anchor.UsedPercent) {
						// 先结清重置前的未闭合上升尾段，再将锚点重置到新起点
						if pendingHigh != nil && pendingHigh.UsedPercent-anchor.UsedPercent >= 0.5 {
							recordSegment(anchor, *pendingHigh)
						}
						anchor = cur
						pendingHigh = nil
					}
					// 瞬时乱序小幅回退直接忽略，不移动 anchor
					continue
				}
				delta := cur.UsedPercent - anchor.UsedPercent
				if delta < 0.5 {
					continue
				}
				// 跟踪当前有效最高点，避免被后续乱序旧样本遮蔽
				if pendingHigh == nil || cur.UsedPercent >= pendingHigh.UsedPercent {
					cp := cur
					pendingHigh = &cp
				}
				elapsed := cur.ObservedAt.Sub(anchor.ObservedAt)
				isLast := j == len(grp.Samples)-1
				// 满足时间间隔条件、单段增幅显著（>=3%）或已到末尾时结清区间
				if minIntervalDur == 0 || elapsed >= minIntervalDur || delta >= 3.0 || isLast {
					target := cur
					if pendingHigh != nil && pendingHigh.UsedPercent > target.UsedPercent {
						target = *pendingHigh
					}
					recordSegment(anchor, target)
					anchor = target
					pendingHigh = nil
				}
			}
			// 若最后仍有未结清的上升尾段（例如末尾遇到乱序回退被跳过），补齐结清
			if pendingHigh != nil && pendingHigh.UsedPercent-anchor.UsedPercent >= 0.5 {
				recordSegment(anchor, *pendingHigh)
			}
		}

		// 若尚未采集到有效多点区间（例如刚部署仅 1 条样本），回退加载 [cycleStart, endSample] 付费消耗，
		// 此时消耗对应的是 0% -> endPct 的完整进度，分母必须用 endPct 而非 end - start。
		displayTotalSpend := cyclePaidSpend + cycleFreeSpend
		effectiveEndPct := math.Max(endSample.UsedPercent, highWaterPct)
		estFullUSD := 0.0
		if cycleCoveredDeltaPct >= 1.0 && cyclePaidSpend > 0 {
			// 仅用非保底付费消耗除以对应区间的实际增量，彻底消除免费模型虚高与回退分母错配
			estFullUSD = cyclePaidSpend / (cycleCoveredDeltaPct / 100.0)
		} else if intervalLoader != nil && effectiveEndPct >= 1.0 {
			if spends, err := intervalLoader(cycleStart, endSample.ObservedAt.Add(time.Second)); err == nil {
				var fbPaid, fbFree float64
				for _, sp := range spends {
					m := strings.ToLower(strings.TrimSpace(sp.Model))
					if m == "" || sp.TotalCost <= 0 {
						continue
					}
					if cfg.IsProtectedModel(m) {
						fbFree += sp.TotalCost
						if usedInFit && protectedTotalSpend[m] == 0 {
							protectedTotalSpend[m] += sp.TotalCost
						}
					} else {
						fbPaid += sp.TotalCost
					}
				}
				if displayTotalSpend == 0 {
					displayTotalSpend = fbPaid + fbFree
				}
				if fbPaid > 0 {
					estFullUSD = fbPaid / (effectiveEndPct / 100.0)
				}
			}
		}

		deltaPct := cycleCoveredDeltaPct
		if deltaPct == 0 {
			deltaPct = math.Max(0, effectiveEndPct-startSample.UsedPercent)
		}

		if usedInFit && len(cycleIntervals) > 0 {
			usedCyclesCount++
		}
		cycleIntervalsMap[grp.CycleKey] = cycleIntervals
		cycleSummaries = append(cycleSummaries, TeamQuotaFitCycleSummary{
			CycleKey:        grp.CycleKey,
			EpochID:         grp.EpochID,
			PlanType:        grp.PlanType,
			StartAt:         startSample.ObservedAt,
			ResetAt:         grp.ResetAt,
			SampleCount:     len(grp.Samples),
			StartPct:        teamQuotaRoundTo(startSample.UsedPercent, 2),
			EndPct:          teamQuotaRoundTo(effectiveEndPct, 2),
			DeltaPct:        teamQuotaRoundTo(deltaPct, 2),
			TotalSpendUSD:   teamQuotaRoundTo(displayTotalSpend, 2),
			EstFullCycleUSD: teamQuotaRoundTo(estFullUSD, 2),
			UsedInFit:       usedInFit,
		})
	}

	report.UsedCycles = usedCyclesCount
	report.IntervalCount = len(allIntervals)

	// 收集全部参与回归的付费模型（按区间总消耗降序排列，保证求解顺序确定性）
	fitModels := make([]string, 0, len(modelFitSpend))
	for m := range modelFitSpend {
		fitModels = append(fitModels, m)
	}
	sort.Slice(fitModels, func(i, j int) bool {
		if modelFitSpend[fitModels[i]] == modelFitSpend[fitModels[j]] {
			return fitModels[i] < fitModels[j]
		}
		return modelFitSpend[fitModels[i]] > modelFitSpend[fitModels[j]]
	})

	fittedWeights := make(map[string]float64, len(fitModels))
	hasFitted := make(map[string]bool, len(fitModels))
	if len(allIntervals) >= 2 && len(fitModels) > 0 {
		// 计算经验平均消耗率作为先验中心，避免欠定/共线性时系数极化（暴涨或归零）
		priorRate := computePooledIntervalRate(allIntervals, cfg.FallbackPctPerUSD)

		// 构造加权回归矩阵 A (n x k) 与目标向量 y (n)
		n := len(allIntervals)
		k := len(fitModels)
		A := make([][]float64, n)
		y := make([]float64, n)
		modelIdx := make(map[string]int, k)
		for j, m := range fitModels {
			modelIdx[m] = j
		}
		for i, iv := range allIntervals {
			sqrtW := math.Sqrt(iv.RecencyWeight)
			row := make([]float64, k)
			for m, spend := range iv.ModelSpend {
				if j, ok := modelIdx[m]; ok {
					row[j] = spend * sqrtW
				}
			}
			A[i] = row
			y[i] = iv.DeltaPct * sqrtW
		}

		// 求解先验中心化的投影坐标下降 NNLS（纯 Go，零外部依赖）
		w := solveProjectedNNLSWithPrior(A, y, priorRate, teamQuotaFitPriorLambda, 2000)
		for j, m := range fitModels {
			if !math.IsNaN(w[j]) && !math.IsInf(w[j], 0) && w[j] >= 0 {
				fittedWeights[m] = w[j]
				hasFitted[m] = true
			}
		}

		// 计算全局 R²（在参与拟合的滚动窗口内）
		if r2, ok := computeIntervalsR2(allIntervals, fittedWeights); ok {
			rounded := teamQuotaRoundTo(r2, 4)
			report.GlobalR2 = &rounded
		}
	}

	// 回填单周期 R² 以及估算当前纪元 100% 满血周容量（取最近有效周期的中位值）
	var recentFullUSDs []float64
	for i := range cycleSummaries {
		cs := &cycleSummaries[i]
		if ivs := cycleIntervalsMap[cs.CycleKey]; len(ivs) >= 2 && len(fittedWeights) > 0 {
			if r2, ok := computeIntervalsR2(ivs, fittedWeights); ok {
				rounded := teamQuotaRoundTo(r2, 4)
				cs.R2 = &rounded
			}
		}
		if cs.UsedInFit && cs.DeltaPct >= 5.0 && cs.EstFullCycleUSD > 0 {
			recentFullUSDs = append(recentFullUSDs, cs.EstFullCycleUSD)
		}
	}
	if len(recentFullUSDs) > 0 {
		sort.Float64s(recentFullUSDs)
		mid := len(recentFullUSDs) / 2
		if len(recentFullUSDs)%2 == 1 {
			report.EstimatedFullCycleUSD = teamQuotaRoundTo(recentFullUSDs[mid], 2)
		} else {
			report.EstimatedFullCycleUSD = teamQuotaRoundTo((recentFullUSDs[mid-1]+recentFullUSDs[mid])/2.0, 2)
		}
	} else if len(cycleSummaries) > 0 {
		// 尚不足 5% 进度时退回最新周期粗估
		last := cycleSummaries[len(cycleSummaries)-1]
		report.EstimatedFullCycleUSD = last.EstFullCycleUSD
	}

	// 周期按最新在前展示
	for i, j := 0, len(cycleSummaries)-1; i < j; i, j = i+1, j-1 {
		cycleSummaries[i], cycleSummaries[j] = cycleSummaries[j], cycleSummaries[i]
	}
	report.Cycles = cycleSummaries

	// 组装全部模型视图（包含拟合模型、手动覆写模型、当前周期新模型及保底模型）
	allModelSet := make(map[string]struct{})
	for _, m := range fitModels {
		allModelSet[m] = struct{}{}
	}
	for m := range cfg.ModelWeightsOverride {
		allModelSet[strings.ToLower(strings.TrimSpace(m))] = struct{}{}
	}
	for m := range currentCycleModelSpend {
		allModelSet[strings.ToLower(strings.TrimSpace(m))] = struct{}{}
	}
	for m := range protectedTotalSpend {
		allModelSet[m] = struct{}{}
	}

	modelList := make([]string, 0, len(allModelSet))
	for m := range allModelSet {
		if m != "" {
			modelList = append(modelList, m)
		}
	}

	results := make([]TeamQuotaFitModelResult, 0, len(modelList))
	for _, m := range modelList {
		fitSpend := modelFitSpend[m]
		displaySpend := fitSpend
		if cur := currentCycleModelSpend[m]; cur > displaySpend {
			displaySpend = cur
		}
		if protSpend := protectedTotalSpend[m]; protSpend > displaySpend {
			displaySpend = protSpend
		}
		ivCount := modelIntervalCount[m]
		isProtected := cfg.IsProtectedModel(m)

		fitted := fittedWeights[m]
		effective := cfg.FallbackPctPerUSD
		source := "fallback"
		confidence := "low"

		if isProtected {
			effective = 0
			fitted = 0
			source = "protected"
			confidence = "protected"
		} else if override, ok := cfg.ModelWeightsOverride[m]; ok {
			effective = override
			source = "override"
			confidence = classifyFitConfidence(fitSpend, ivCount)
			if confidence == "low" {
				confidence = "high"
			}
		} else if hasFitted[m] {
			// 置信度必须严格依据参与回归区间的真实消费 fitSpend，避免未采样消耗虚抬置信度
			confidence = classifyFitConfidence(fitSpend, ivCount)
			if confidence == "high" || confidence == "medium" {
				effective = fitted
				source = "fitted"
			}
		}

		usdPer1Pct := 0.0
		if effective > 0 {
			usdPer1Pct = 1.0 / effective
		}

		results = append(results, TeamQuotaFitModelResult{
			Model:           m,
			PctPerUSD:       teamQuotaRoundTo(effective, 6),
			USDPer1Pct:      teamQuotaRoundTo(usdPer1Pct, 2),
			FittedPctPerUSD: teamQuotaRoundTo(fitted, 6),
			EffectiveSource: source,
			TotalSpendUSD:   teamQuotaRoundTo(displaySpend, 2),
			Intervals:       ivCount,
			Confidence:      confidence,
			Protected:       isProtected,
		})

		// 新模型漂移提醒：非保底、未手动覆写、拟合置信度低，且当前周期消耗已超告警阈值
		if !isProtected && source == "fallback" {
			curSpend := currentCycleModelSpend[m]
			if curSpend >= cfg.NewModelAlertUSD {
				report.UncalibratedModels = append(report.UncalibratedModels, TeamQuotaUncalibratedModel{
					Model:             m,
					CycleSpendUSD:     teamQuotaRoundTo(curSpend, 2),
					FallbackPctPerUSD: teamQuotaRoundTo(cfg.FallbackPctPerUSD, 6),
				})
			}
		}
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Protected != results[j].Protected {
			return !results[i].Protected
		}
		if results[i].TotalSpendUSD == results[j].TotalSpendUSD {
			return results[i].Model < results[j].Model
		}
		return results[i].TotalSpendUSD > results[j].TotalSpendUSD
	})
	report.Models = results

	sort.Slice(report.UncalibratedModels, func(i, j int) bool {
		return report.UncalibratedModels[i].CycleSpendUSD > report.UncalibratedModels[j].CycleSpendUSD
	})

	if unexplainedWithFreeCount >= 2 || unexplainedFreePctSum >= 3.0 {
		report.ProtectedModelDriftWarning = fmt.Sprintf(
			"检测到 %d 个仅含保底模型调用的区间仍产生 %.1f%% 周额度增长，疑似上游调整了保底模型计费策略，请复核「保底模型规则」。",
			unexplainedWithFreeCount, unexplainedFreePctSum,
		)
	}

	return report
}

// computePooledIntervalRate 计算所有拟合区间的加权总体消耗率 (%/USD)，用作岭正则的先验中心。
func computePooledIntervalRate(intervals []teamQuotaFitInterval, fallback float64) float64 {
	var sumDelta, sumSpend float64
	for _, iv := range intervals {
		w := iv.RecencyWeight
		if w <= 0 {
			w = 1.0
		}
		var paid float64
		for _, cost := range iv.ModelSpend {
			paid += cost
		}
		if paid <= 0 || iv.DeltaPct <= 0 {
			continue
		}
		sumDelta += w * iv.DeltaPct
		sumSpend += w * paid
	}
	if sumSpend > 0 && sumDelta > 0 {
		return sumDelta / sumSpend
	}
	if fallback > 0 {
		return fallback
	}
	return teamQuotaDefaultFallbackPctPerUSD
}

func classifyFitConfidence(spendUSD float64, intervals int) string {
	if intervals >= 5 && spendUSD >= 20.0 {
		return "high"
	}
	if intervals >= 2 && spendUSD >= 5.0 {
		return "medium"
	}
	return "low"
}

// solveProjectedNNLS 使用带微小岭正则的坐标下降法求解 min_{w>=0} ||A w - y||^2 + lambda ||w||^2。
func solveProjectedNNLS(A [][]float64, y []float64, lambda float64, maxIter int) []float64 {
	return solveProjectedNNLSWithPrior(A, y, 0, lambda, maxIter)
}

// solveProjectedNNLSWithPrior 求解先验中心化的非负岭回归：
// min_{w>=0} ||A w - y||^2 + lambda ||w - prior||^2。
// 当某些模型样本极少或共线时，系数会平滑收缩至经验平均率 prior，避免极化为 0 或异常暴涨。
func solveProjectedNNLSWithPrior(A [][]float64, y []float64, prior float64, lambda float64, maxIter int) []float64 {
	n := len(A)
	if n == 0 {
		return nil
	}
	k := len(A[0])
	if k == 0 {
		return nil
	}
	if prior < 0 || math.IsNaN(prior) || math.IsInf(prior, 0) {
		prior = 0
	}
	if lambda < 0 || math.IsNaN(lambda) || math.IsInf(lambda, 0) {
		lambda = 1e-6
	}

	// 预计算 Gram 矩阵 G = A^T A + lambda I 与 b = A^T y + lambda * prior * 1
	G := make([][]float64, k)
	b := make([]float64, k)
	for j := 0; j < k; j++ {
		G[j] = make([]float64, k)
		for i := 0; i < n; i++ {
			aij := A[i][j]
			if aij == 0 {
				continue
			}
			b[j] += aij * y[i]
			for l := j; l < k; l++ {
				G[j][l] += aij * A[i][l]
			}
		}
		G[j][j] += lambda
		b[j] += lambda * prior
	}
	for j := 0; j < k; j++ {
		for l := 0; l < j; l++ {
			G[j][l] = G[l][j]
		}
	}

	w := make([]float64, k)
	for j := 0; j < k; j++ {
		w[j] = prior
	}
	for iter := 0; iter < maxIter; iter++ {
		maxDiff := 0.0
		for j := 0; j < k; j++ {
			denom := G[j][j]
			if denom <= 1e-12 {
				continue
			}
			dot := 0.0
			for l := 0; l < k; l++ {
				if l == j {
					continue
				}
				dot += G[j][l] * w[l]
			}
			next := (b[j] - dot) / denom
			if next < 0 {
				next = 0
			}
			diff := math.Abs(next - w[j])
			if diff > maxDiff {
				maxDiff = diff
			}
			w[j] = next
		}
		if maxDiff < 1e-10 {
			break
		}
	}
	return w
}

func computeIntervalsR2(intervals []teamQuotaFitInterval, weights map[string]float64) (float64, bool) {
	if len(intervals) < 2 {
		return 0, false
	}

	// 1. 先计算加权均值中心化 R²（与加权 NNLS 目标保持一致）
	var sumW, meanY float64
	for _, iv := range intervals {
		w := iv.RecencyWeight
		if w <= 0 {
			w = 1.0
		}
		sumW += w
		meanY += w * iv.DeltaPct
	}
	if sumW <= 0 {
		return 0, false
	}
	meanY /= sumW

	var ssRes, ssTot float64
	for _, iv := range intervals {
		w := iv.RecencyWeight
		if w <= 0 {
			w = 1.0
		}
		pred := 0.0
		for m, spend := range iv.ModelSpend {
			pred += spend * weights[m]
		}
		diff := iv.DeltaPct - pred
		ssRes += w * diff * diff
		dev := iv.DeltaPct - meanY
		ssTot += w * dev * dev
	}

	// 2. 若区间 DeltaPct 几乎全为相同的整数步长（如全是 1.0%），导致方差退化（Var < 0.05），
	// 改用按周期累计进度的 R² 评估拟合曲线与真实累计曲线的一致性，避免出现无意义的负无穷 R²。
	varianceY := ssTot / sumW
	if varianceY < 0.05 {
		return computeCumulativeIntervalsR2(intervals, weights)
	}

	r2 := 1.0 - ssRes/ssTot
	if math.IsNaN(r2) || math.IsInf(r2, 0) {
		return 0, false
	}
	return r2, true
}

func computeCumulativeIntervalsR2(intervals []teamQuotaFitInterval, weights map[string]float64) (float64, bool) {
	if len(intervals) < 2 {
		return 0, false
	}
	obs := make([]float64, 0, len(intervals))
	preds := make([]float64, 0, len(intervals))
	var curCycle string
	var cumObs, cumPred float64
	for _, iv := range intervals {
		if iv.CycleKey != curCycle {
			curCycle = iv.CycleKey
			cumObs = 0
			cumPred = 0
		}
		cumObs += iv.DeltaPct
		for m, spend := range iv.ModelSpend {
			cumPred += spend * weights[m]
		}
		obs = append(obs, cumObs)
		preds = append(preds, cumPred)
	}
	var meanObs float64
	for _, v := range obs {
		meanObs += v
	}
	meanObs /= float64(len(obs))
	var ssRes, ssTot float64
	for i := range obs {
		diff := obs[i] - preds[i]
		ssRes += diff * diff
		dev := obs[i] - meanObs
		ssTot += dev * dev
	}
	if ssTot <= 1e-12 {
		return 0, false
	}
	r2 := 1.0 - ssRes/ssTot
	if math.IsNaN(r2) || math.IsInf(r2, 0) {
		return 0, false
	}
	return r2, true
}

// distributeRoundedPercentages 按最大余数法将原始值缩放到 targetTotal（保留 2 位小数），
// 确保四舍五入后的各项之和精确等于 targetTotal（守恒校准）。
func distributeRoundedPercentages(raw []float64, targetTotal float64) []float64 {
	n := len(raw)
	out := make([]float64, n)
	if n == 0 {
		return out
	}
	var sumRaw float64
	for _, v := range raw {
		if v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
			sumRaw += v
		}
	}
	if sumRaw <= 0 || targetTotal <= 0 || math.IsNaN(targetTotal) || math.IsInf(targetTotal, 0) {
		return out
	}

	targetUnits := int64(math.Round(targetTotal * 100.0))
	if targetUnits <= 0 {
		return out
	}

	type remItem struct {
		idx int
		rem float64
		val float64
	}
	floors := make([]int64, n)
	rems := make([]remItem, 0, n)
	var sumFloor int64
	for i, v := range raw {
		if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		scaledUnits := (v / sumRaw) * float64(targetUnits)
		fl := int64(math.Floor(scaledUnits))
		floors[i] = fl
		sumFloor += fl
		rems = append(rems, remItem{idx: i, rem: scaledUnits - float64(fl), val: v})
	}

	leftover := targetUnits - sumFloor
	sort.Slice(rems, func(i, j int) bool {
		if math.Abs(rems[i].rem-rems[j].rem) > 1e-12 {
			return rems[i].rem > rems[j].rem
		}
		if rems[i].val != rems[j].val {
			return rems[i].val > rems[j].val
		}
		return rems[i].idx < rems[j].idx
	})
	for i := int64(0); i < leftover && int(i) < len(rems); i++ {
		floors[rems[i].idx]++
	}
	for i := 0; i < n; i++ {
		out[i] = float64(floors[i]) / 100.0
	}
	return out
}

func teamQuotaRoundTo(val float64, decimals int) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	pow := math.Pow(10, float64(decimals))
	return math.Round(val*pow) / pow
}
