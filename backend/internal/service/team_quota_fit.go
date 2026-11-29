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

// groupSamplesByCycle 按 cycle_key 归组并按时间升序排列。
func groupSamplesByCycle(samples []TeamQuotaSample) []teamQuotaCycleGroup {
	if len(samples) == 0 {
		return nil
	}
	byKey := make(map[string]*teamQuotaCycleGroup)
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
		grp, ok := byKey[key]
		if !ok {
			grp = &teamQuotaCycleGroup{
				CycleKey: key,
				EpochID:  s.EpochID,
				PlanType: s.PlanType,
				ResetAt:  s.ResetAt,
			}
			byKey[key] = grp
		}
		grp.Samples = append(grp.Samples, s)
		if s.ResetAt.After(grp.ResetAt) {
			grp.ResetAt = s.ResetAt
		}
		if s.PlanType != "" {
			grp.PlanType = s.PlanType
		}
	}

	out := make([]teamQuotaCycleGroup, 0, len(byKey))
	for _, grp := range byKey {
		sort.Slice(grp.Samples, func(i, j int) bool {
			return grp.Samples[i].ObservedAt.Before(grp.Samples[j].ObservedAt)
		})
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

// ComputeTeamQuotaFitReport 基于当前纪元的滚动近 N 个周期计算非负最小二乘（NNLS）模型消耗系数。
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

	// 用于统计各模型在参与拟合周期内的总消耗与出现区间数
	modelTotalSpend := make(map[string]float64)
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

		// 周期内区间构造：只在 used_percent 严格上升（Δ >= 0.5%）时形成有效回归区间
		var cycleIntervals []teamQuotaFitInterval
		var cycleTotalSpend float64
		if len(grp.Samples) >= 2 && intervalLoader != nil {
			// 近期周期给予更高权重（线性衰减 0.6..1.0），使 Pro200→Pro100 等策略微调更快收敛
			recency := 1.0
			if usedInFit && len(groups)-fitStartIdx > 1 {
				pos := float64(idx - fitStartIdx)
				span := float64(len(groups) - fitStartIdx - 1)
				recency = 0.6 + 0.4*(pos/span)
			}

			anchor := grp.Samples[0]
			for j := 1; j < len(grp.Samples); j++ {
				cur := grp.Samples[j]
				if cur.UsedPercent < anchor.UsedPercent-0.5 {
					// 异常回退，重置锚点
					anchor = cur
					continue
				}
				delta := cur.UsedPercent - anchor.UsedPercent
				if delta < 0.5 {
					continue
				}
				spends, err := intervalLoader(anchor.ObservedAt, cur.ObservedAt)
				if err != nil {
					anchor = cur
					continue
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
				cycleTotalSpend += paidSum + freeSum

				// 仅在存在非保底付费消耗时进入回归矩阵，避免保底模型共线性污染
				if paidSum >= 0.01 {
					iv := teamQuotaFitInterval{
						CycleKey:      grp.CycleKey,
						From:          anchor.ObservedAt,
						To:            cur.ObservedAt,
						DeltaPct:      delta,
						ModelSpend:    paidMap,
						FreeSpend:     freeSum,
						RecencyWeight: recency,
					}
					cycleIntervals = append(cycleIntervals, iv)
					if usedInFit {
						allIntervals = append(allIntervals, iv)
						for m, cost := range paidMap {
							modelTotalSpend[m] += cost
							modelIntervalCount[m]++
						}
					}
				} else if usedInFit && freeSum >= 5.0 && delta >= 1.0 {
					// 关键诊断：没有任何主力模型消耗、只有保底模型消耗，但周额度仍显著上升
					unexplainedWithFreeCount++
					unexplainedFreePctSum += delta
				}
				anchor = cur
			}
		}

		// 若尚未采集到多个区间，尝试加载整周期总消耗用于展示
		if cycleTotalSpend == 0 && intervalLoader != nil {
			if spends, err := intervalLoader(cycleStart, endSample.ObservedAt.Add(time.Second)); err == nil {
				for _, sp := range spends {
					if sp.TotalCost > 0 {
						cycleTotalSpend += sp.TotalCost
					}
				}
			}
		}

		deltaPct := math.Max(0, endSample.UsedPercent-startSample.UsedPercent)
		estFullUSD := 0.0
		if deltaPct >= 1.0 && cycleTotalSpend > 0 {
			estFullUSD = cycleTotalSpend / (deltaPct / 100.0)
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
			EndPct:          teamQuotaRoundTo(endSample.UsedPercent, 2),
			DeltaPct:        teamQuotaRoundTo(deltaPct, 2),
			TotalSpendUSD:   teamQuotaRoundTo(cycleTotalSpend, 2),
			EstFullCycleUSD: teamQuotaRoundTo(estFullUSD, 2),
			UsedInFit:       usedInFit,
		})
	}

	report.UsedCycles = usedCyclesCount
	report.IntervalCount = len(allIntervals)

	// 收集全部参与回归的付费模型（按总消耗降序排列，保证求解顺序确定性）
	fitModels := make([]string, 0, len(modelTotalSpend))
	for m := range modelTotalSpend {
		fitModels = append(fitModels, m)
	}
	sort.Slice(fitModels, func(i, j int) bool {
		if modelTotalSpend[fitModels[i]] == modelTotalSpend[fitModels[j]] {
			return fitModels[i] < fitModels[j]
		}
		return modelTotalSpend[fitModels[i]] > modelTotalSpend[fitModels[j]]
	})

	fittedWeights := make(map[string]float64, len(fitModels))
	if len(allIntervals) >= 2 && len(fitModels) > 0 {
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

		// 求解带轻微 L2 正则的投影坐标下降 NNLS（纯 Go，零外部依赖）
		w := solveProjectedNNLS(A, y, 1e-6, 400)
		for j, m := range fitModels {
			if w[j] > 0 && !math.IsNaN(w[j]) && !math.IsInf(w[j], 0) {
				fittedWeights[m] = w[j]
			}
		}

		// 计算全局 R²（在参与拟合的滚动窗口内）
		if r2, ok := computeIntervalsR2(allIntervals, fittedWeights); ok {
			rounded := teamQuotaRoundTo(r2, 4)
			report.GlobalR2 = &rounded
		}
	}

	// 回填单周期 R² 以及估算当前纪元 100% 满血周容量（取最近有效周期的中位/加权值）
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
		spend := modelTotalSpend[m]
		if cur := currentCycleModelSpend[m]; cur > spend {
			spend = cur
		}
		if protSpend := protectedTotalSpend[m]; protSpend > spend {
			spend = protSpend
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
			confidence = classifyFitConfidence(spend, ivCount)
			if confidence == "low" {
				confidence = "high"
			}
		} else if fitted > 0 {
			confidence = classifyFitConfidence(spend, ivCount)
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
			TotalSpendUSD:   teamQuotaRoundTo(spend, 2),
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
	n := len(A)
	if n == 0 {
		return nil
	}
	k := len(A[0])
	if k == 0 {
		return nil
	}

	// 预计算 Gram 矩阵 G = A^T A + lambda I 与 b = A^T y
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
	}
	for j := 0; j < k; j++ {
		for l := 0; l < j; l++ {
			G[j][l] = G[l][j]
		}
	}

	w := make([]float64, k)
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
		if maxDiff < 1e-9 {
			break
		}
	}
	return w
}

func computeIntervalsR2(intervals []teamQuotaFitInterval, weights map[string]float64) (float64, bool) {
	if len(intervals) < 2 {
		return 0, false
	}
	var meanY float64
	for _, iv := range intervals {
		meanY += iv.DeltaPct
	}
	meanY /= float64(len(intervals))

	var ssRes, ssTot float64
	for _, iv := range intervals {
		pred := 0.0
		for m, spend := range iv.ModelSpend {
			pred += spend * weights[m]
		}
		diff := iv.DeltaPct - pred
		ssRes += diff * diff
		dev := iv.DeltaPct - meanY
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

func teamQuotaRoundTo(val float64, decimals int) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	pow := math.Pow(10, float64(decimals))
	return math.Round(val*pow) / pow
}
