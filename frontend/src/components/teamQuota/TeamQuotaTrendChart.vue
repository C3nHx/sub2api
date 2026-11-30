<template>
  <div
    class="relative overflow-hidden rounded-2xl border border-gray-200/80 bg-gradient-to-b from-white to-gray-50/70 p-5 shadow-sm dark:border-dark-700/80 dark:from-dark-800/80 dark:to-dark-900/60"
    data-testid="team-quota-trend-chart"
  >
    <!-- 顶部标题、图型切换（默认折线）与指标切换 -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2.5">
        <div class="flex h-8 w-8 items-center justify-center rounded-xl bg-primary-500/10 text-primary-600 dark:bg-primary-400/15 dark:text-primary-400">
          <Icon name="trendingUp" size="sm" :stroke-width="2" />
        </div>
        <div class="flex items-center gap-2">
          <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
            {{ t('teamQuota.board.trendTitle') }}
          </h3>
          <span
            v-if="trend"
            class="inline-flex items-center rounded-full bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300"
          >
            {{
              trend.granularity === 'day'
                ? t('teamQuota.board.trendGranularityDay')
                : t('teamQuota.board.trendGranularityHour')
            }}
          </span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <!-- 折线 / 堆叠 图型切换（默认折线） -->
        <div class="inline-flex items-center rounded-xl bg-gray-100 p-1 text-xs dark:bg-dark-900/80">
          <button
            type="button"
            class="rounded-lg px-2.5 py-1 font-medium transition-all duration-150"
            :class="
              chartType === 'line'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'
            "
            data-testid="trend-type-line"
            @click="chartType = 'line'"
          >
            {{ t('teamQuota.board.trendChartLine') }}
          </button>
          <button
            type="button"
            class="rounded-lg px-2.5 py-1 font-medium transition-all duration-150"
            :class="
              chartType === 'bar'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'
            "
            data-testid="trend-type-bar"
            @click="chartType = 'bar'"
          >
            {{ t('teamQuota.board.trendChartBar') }}
          </button>
        </div>

        <!-- Tokens / Cost 指标切换 -->
        <div class="inline-flex items-center rounded-xl bg-gray-100 p-1 text-xs dark:bg-dark-900/80">
          <button
            type="button"
            class="rounded-lg px-3 py-1 font-medium transition-all duration-150"
            :class="
              metric === 'tokens'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'
            "
            data-testid="trend-metric-tokens"
            @click="metric = 'tokens'"
          >
            {{ t('teamQuota.board.trendMetricTokens') }}
          </button>
          <button
            type="button"
            class="rounded-lg px-3 py-1 font-medium transition-all duration-150"
            :class="
              metric === 'cost'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'
            "
            data-testid="trend-metric-cost"
            @click="metric = 'cost'"
          >
            {{ t('teamQuota.board.trendMetricCost') }}
          </button>
        </div>
      </div>
    </div>

    <!-- 成员图例筛选条（支持点击显隐与悬停聚焦） -->
    <div v-if="seriesWithColor.length > 0" class="mt-3.5 flex flex-wrap items-center gap-1.5">
      <button
        v-if="hiddenUserIds.size > 0"
        type="button"
        class="inline-flex items-center gap-1 rounded-full border border-primary-300 bg-primary-50 px-2.5 py-1 text-[11px] font-medium text-primary-700 transition hover:bg-primary-100 dark:border-primary-700/70 dark:bg-primary-950/40 dark:text-primary-300"
        @click="resetVisibility"
      >
        {{ t('teamQuota.board.trendAllMembers') }}
      </button>
      <button
        v-for="item in seriesWithColor"
        :key="item.user_id"
        type="button"
        class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium transition-all duration-150"
        :class="
          hiddenUserIds.has(item.user_id)
            ? 'border-gray-200/80 bg-transparent text-gray-400 line-through opacity-50 dark:border-dark-700 dark:text-gray-500'
            : 'border-gray-200/80 bg-white/90 text-gray-700 shadow-sm hover:-translate-y-0.5 hover:border-gray-300 dark:border-dark-600/80 dark:bg-dark-800/90 dark:text-gray-200'
        "
        @click="toggleSeries(item.user_id)"
        @mouseenter="focusedUserId = item.user_id"
        @mouseleave="focusedUserId = null"
      >
        <span class="h-2 w-2 rounded-full" :style="{ backgroundColor: item.color }"></span>
        <span>{{ item.display_name }}</span>
        <span
          v-if="!hiddenUserIds.has(item.user_id) && item.sharePct > 0"
          class="font-mono text-[10px] text-gray-400 dark:text-gray-500"
        >
          {{ item.sharePct.toFixed(0) }}%
        </span>
      </button>
    </div>

    <!-- 图表主体 -->
    <div v-if="loading && !trend" class="mt-4 flex h-56 items-center justify-center">
      <div class="flex items-center gap-2 text-xs text-gray-400">
        <span class="h-2 w-2 animate-ping rounded-full bg-primary-500"></span>
        <span>{{ t('common.loading') }}</span>
      </div>
    </div>
    <div
      v-else-if="!hasAnyData"
      class="mt-4 flex h-48 flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-gray-200/90 bg-white/50 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-900/30 dark:text-gray-400"
    >
      <Icon name="trendingUp" size="lg" class="text-gray-300 dark:text-dark-600" />
      <span>{{ t('teamQuota.board.trendEmpty') }}</span>
    </div>
    <div v-else class="relative mt-4 select-none" @mouseleave="hoveredIndex = null">
      <svg
        :viewBox="`0 0 ${VIEW_W} ${VIEW_H}`"
        class="h-64 w-full overflow-visible"
        role="img"
        :aria-label="t('teamQuota.board.trendTitle')"
      >
        <!-- 渐变定义：折线柔光面积渐变 + 柱状渐变 -->
        <defs>
          <linearGradient
            v-for="item in seriesWithColor"
            :key="`area-${item.user_id}`"
            :id="`tq-area-grad-${item.user_id}`"
            x1="0"
            y1="0"
            x2="0"
            y2="1"
          >
            <stop offset="0%" :stop-color="item.color" stop-opacity="0.22" />
            <stop offset="100%" :stop-color="item.color" stop-opacity="0.0" />
          </linearGradient>
          <linearGradient
            v-for="item in seriesWithColor"
            :key="`bar-${item.user_id}`"
            :id="`tq-bar-grad-${item.user_id}`"
            x1="0"
            y1="0"
            x2="0"
            y2="1"
          >
            <stop offset="0%" :stop-color="item.color" stop-opacity="1" />
            <stop offset="100%" :stop-color="item.color" stop-opacity="0.72" />
          </linearGradient>
        </defs>

        <!-- Y 轴水平虚线网格与刻度 -->
        <g v-for="(tick, idx) in yTicks" :key="idx">
          <line
            :x1="PAD_L"
            :x2="VIEW_W - PAD_R"
            :y1="tick.y"
            :y2="tick.y"
            :class="idx === 0 ? 'stroke-gray-200 dark:stroke-dark-600' : 'stroke-gray-200/75 dark:stroke-dark-700/80'"
            stroke-width="1"
            :stroke-dasharray="idx === 0 ? undefined : '4 4'"
          />
          <text
            :x="PAD_L - 10"
            :y="tick.y + 3.5"
            text-anchor="end"
            class="fill-gray-400 text-[10px] font-medium tabular-nums dark:fill-gray-500"
          >
            {{ tick.label }}
          </text>
        </g>

        <!-- 模式 A：平滑多折线面积图（默认） -->
        <g v-if="chartType === 'line'" data-testid="trend-line-layer">
          <!-- 悬停垂直准星线 -->
          <line
            v-if="hoveredIndex !== null && bucketCenters[hoveredIndex] != null"
            :x1="bucketCenters[hoveredIndex]"
            :x2="bucketCenters[hoveredIndex]"
            :y1="PAD_T"
            :y2="PAD_T + PLOT_H"
            class="stroke-primary-400/70 dark:stroke-primary-400/50"
            stroke-width="1.25"
            stroke-dasharray="3 3"
          />

          <!-- 柔和面积填充 -->
          <path
            v-for="ser in lineSeriesPaths"
            :key="`area-${ser.userId}`"
            :d="ser.areaPath"
            :fill="`url(#tq-area-grad-${ser.userId})`"
            class="transition-opacity duration-200"
            :opacity="lineSeriesOpacity(ser.userId, true)"
          />

          <!-- 平滑单调三次折线 -->
          <path
            v-for="ser in lineSeriesPaths"
            :key="`line-${ser.userId}`"
            :d="ser.linePath"
            fill="none"
            :stroke="ser.color"
            :stroke-width="focusedUserId === ser.userId ? 3 : 2.25"
            stroke-linecap="round"
            stroke-linejoin="round"
            class="transition-all duration-200"
            :opacity="lineSeriesOpacity(ser.userId, false)"
          />

          <!-- 桶数较少（<= 24）时展示轻量节点，或仅 1 个桶时确保可见 -->
          <g v-if="bucketCount <= 24">
            <template v-for="ser in lineSeriesPaths" :key="`pts-${ser.userId}`">
              <circle
                v-for="(pt, pIdx) in ser.points"
                :key="pIdx"
                v-show="pt.val > 0 || bucketCount === 1"
                :cx="pt.x"
                :cy="pt.y"
                :r="hoveredIndex === pIdx ? 4.5 : 2.2"
                :fill="ser.color"
                class="stroke-white transition-all duration-150 dark:stroke-dark-800"
                :stroke-width="hoveredIndex === pIdx ? 2 : 1"
                :opacity="lineSeriesOpacity(ser.userId, false)"
              />
            </template>
          </g>

          <!-- 悬停激活的高亮光环数据点（所有桶数通用） -->
          <g v-if="hoveredIndex !== null">
            <template v-for="ser in lineSeriesPaths" :key="`hover-pt-${ser.userId}`">
              <circle
                v-if="ser.points[hoveredIndex]"
                :cx="ser.points[hoveredIndex].x"
                :cy="ser.points[hoveredIndex].y"
                r="5"
                :fill="ser.color"
                class="stroke-white dark:stroke-dark-800"
                stroke-width="2.2"
                :opacity="lineSeriesOpacity(ser.userId, false)"
              />
            </template>
          </g>

          <!-- 透明交互命中热区 -->
          <rect
            v-for="(col, bIdx) in hitColumns"
            :key="`hit-line-${bIdx}`"
            :x="col.x"
            :y="PAD_T"
            :width="col.w"
            :height="PLOT_H"
            fill="transparent"
            class="cursor-crosshair"
            @mouseenter="hoveredIndex = bIdx"
          />
        </g>

        <!-- 模式 B：成员堆叠柱状图 -->
        <g v-else data-testid="trend-bar-layer">
          <g v-if="hoveredIndex !== null && bucketColumns[hoveredIndex]">
            <rect
              :x="bucketColumns[hoveredIndex].slotX"
              :y="PAD_T"
              :width="bucketColumns[hoveredIndex].slotW"
              :height="PLOT_H"
              class="fill-primary-500/10 dark:fill-primary-400/10"
              rx="4"
            />
            <line
              :x1="bucketColumns[hoveredIndex].slotX + bucketColumns[hoveredIndex].slotW / 2"
              :x2="bucketColumns[hoveredIndex].slotX + bucketColumns[hoveredIndex].slotW / 2"
              :y1="PAD_T"
              :y2="PAD_T + PLOT_H"
              class="stroke-primary-400/60 dark:stroke-primary-400/40"
              stroke-width="1"
              stroke-dasharray="3 3"
            />
          </g>

          <g v-for="(col, bIdx) in bucketColumns" :key="col.bucket">
            <rect
              v-for="seg in col.segments"
              :key="seg.userId"
              :x="col.barX"
              :y="seg.y"
              :width="col.barW"
              :height="seg.h"
              :fill="`url(#tq-bar-grad-${seg.userId})`"
              :rx="col.barW >= 8 ? 3 : col.barW >= 4 ? 1.5 : 0.75"
              class="transition-opacity duration-150"
              :opacity="hoveredIndex !== null && hoveredIndex !== bIdx ? 0.38 : 0.96"
            />
            <rect
              :x="col.slotX"
              :y="PAD_T"
              :width="col.slotW"
              :height="PLOT_H"
              fill="transparent"
              class="cursor-pointer"
              @mouseenter="hoveredIndex = bIdx"
            />
          </g>
        </g>

        <!-- X 轴刻度标签 -->
        <g v-for="xt in xTicks" :key="xt.index">
          <text
            :x="xt.x"
            :y="VIEW_H - 6"
            text-anchor="middle"
            class="fill-gray-400 text-[10px] font-medium tabular-nums dark:fill-gray-500"
          >
            {{ xt.label }}
          </text>
        </g>
      </svg>

      <!-- 毛玻璃悬停明细浮层 -->
      <div
        v-if="hoveredDetail"
        class="pointer-events-none absolute top-2 z-20 min-w-52 rounded-xl border border-gray-200/90 bg-white/95 p-3 text-xs shadow-xl backdrop-blur-md dark:border-dark-600/80 dark:bg-dark-800/95"
        :class="hoveredDetail.alignRight ? 'right-3' : 'left-16'"
      >
        <div class="flex items-center justify-between gap-3">
          <span class="font-semibold text-gray-900 dark:text-white">{{ hoveredDetail.label }}</span>
          <span class="rounded-md bg-primary-50 px-1.5 py-0.5 font-mono text-[11px] font-semibold text-primary-700 dark:bg-primary-950/60 dark:text-primary-300">
            ${{ hoveredDetail.totalCost.toFixed(2) }}
          </span>
        </div>
        <div class="mt-1 border-b border-gray-100 pb-1.5 text-[11px] text-gray-500 dark:border-dark-700 dark:text-gray-400">
          {{ t('teamQuota.board.summaryTokens') }}:
          <strong class="font-mono font-semibold text-gray-800 dark:text-gray-200">{{ formatTokens(hoveredDetail.totalTokens) }}</strong>
        </div>
        <div v-if="hoveredDetail.items.length > 0" class="mt-2 space-y-1.5">
          <div
            v-for="row in hoveredDetail.items"
            :key="row.userId"
            class="flex items-center justify-between gap-4 text-[11px]"
          >
            <span class="inline-flex items-center gap-1.5 truncate text-gray-700 dark:text-gray-300">
              <span class="h-2 w-2 shrink-0 rounded-full" :style="{ backgroundColor: row.color }"></span>
              <span class="truncate font-medium">{{ row.name }}</span>
            </span>
            <span class="shrink-0 font-mono font-medium tabular-nums text-gray-900 dark:text-gray-100">
              {{ metric === 'tokens' ? formatTokens(row.tokens) : `$${row.cost.toFixed(2)}` }}
            </span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { TeamQuotaTrendData } from '@/api/teamQuota'

const props = defineProps<{
  trend: TeamQuotaTrendData | null
  loading?: boolean
  colorMap?: Record<number, string>
}>()

const { t } = useI18n()

// 与排行榜头像保持一致的成员色板
const PALETTE = [
  '#14b8a6',
  '#6366f1',
  '#f59e0b',
  '#ec4899',
  '#0ea5e9',
  '#8b5cf6',
  '#10b981',
  '#f97316',
  '#06b6d4',
  '#ef4444'
]

const VIEW_W = 820
const VIEW_H = 248
const PAD_L = 56
const PAD_R = 16
const PAD_T = 16
const PAD_B = 28
const PLOT_W = VIEW_W - PAD_L - PAD_R
const PLOT_H = VIEW_H - PAD_T - PAD_B

const chartType = ref<'line' | 'bar'>('line')
const metric = ref<'tokens' | 'cost'>('tokens')
const hiddenUserIds = ref<Set<number>>(new Set())
const hoveredIndex = ref<number | null>(null)
const focusedUserId = ref<number | null>(null)

watch(
  () => props.trend,
  () => {
    hoveredIndex.value = null
  }
)

const seriesWithColor = computed(() => {
  const list = props.trend?.series ?? []
  let grandTotal = 0
  const sums = list.map((ser) => {
    const arr = metric.value === 'tokens' ? ser.tokens : ser.cost
    const s = arr.reduce((acc, v) => acc + (v || 0), 0)
    grandTotal += s
    return s
  })
  return list.map((ser, idx) => ({
    ...ser,
    color: props.colorMap?.[ser.user_id] || PALETTE[idx % PALETTE.length],
    total: sums[idx],
    sharePct: grandTotal > 0 ? (sums[idx] / grandTotal) * 100 : 0
  }))
})

const visibleSeries = computed(() =>
  seriesWithColor.value.filter((ser) => !hiddenUserIds.value.has(ser.user_id))
)

const bucketCount = computed(() => props.trend?.buckets?.length ?? 0)

// 堆叠模式按各桶总和求最大值，折线模式按单序列峰值求最大值，避免曲线被压扁
const maxValue = computed(() => {
  const count = bucketCount.value
  if (count === 0) return 0
  if (chartType.value === 'bar') {
    let max = 0
    for (let i = 0; i < count; i++) {
      let sum = 0
      for (const ser of visibleSeries.value) {
        const arr = metric.value === 'tokens' ? ser.tokens : ser.cost
        sum += arr[i] || 0
      }
      if (sum > max) max = sum
    }
    return max
  }
  let max = 0
  for (const ser of visibleSeries.value) {
    const arr = metric.value === 'tokens' ? ser.tokens : ser.cost
    for (let i = 0; i < count; i++) {
      const v = arr[i] || 0
      if (v > max) max = v
    }
  }
  return max
})

const hasAnyData = computed(() => bucketCount.value > 0 && maxValue.value > 0)

const yAxisMax = computed(() => niceCeiling(maxValue.value))

const yTicks = computed(() => {
  const top = yAxisMax.value
  const steps = 3
  const out: { y: number; label: string }[] = []
  for (let i = 0; i <= steps; i++) {
    const val = (top * i) / steps
    const y = PAD_T + PLOT_H - (PLOT_H * i) / steps
    out.push({
      y,
      label: metric.value === 'tokens' ? formatTokens(val) : formatCostTick(val)
    })
  }
  return out
})

// 折线模式下各时间桶的水平中心坐标
const bucketCenters = computed(() => {
  const count = bucketCount.value
  if (count === 0) return []
  if (count === 1) return [PAD_L + PLOT_W / 2]
  const step = PLOT_W / (count - 1)
  return Array.from({ length: count }, (_, i) => PAD_L + i * step)
})

const hitColumns = computed(() => {
  const centers = bucketCenters.value
  const count = centers.length
  if (count === 0) return []
  if (count === 1) return [{ x: PAD_L, w: PLOT_W }]
  const half = PLOT_W / (count - 1) / 2
  return centers.map((cx, idx) => {
    const left = idx === 0 ? PAD_L : cx - half
    const right = idx === count - 1 ? PAD_L + PLOT_W : cx + half
    return { x: left, w: Math.max(1, right - left) }
  })
})

// 单调三次 Hermite 插值（Fritsch-Carlson），平滑且绝不会下穿 X 轴产生虚假负值
function buildMonotonePath(pts: { x: number; y: number }[], baselineY: number): { linePath: string; areaPath: string } {
  const n = pts.length
  if (n === 0) return { linePath: '', areaPath: '' }
  if (n === 1) {
    const p = pts[0]
    return {
      linePath: `M ${p.x.toFixed(2)} ${p.y.toFixed(2)}`,
      areaPath: ''
    }
  }

  const dx: number[] = []
  const m: number[] = []
  for (let i = 0; i < n - 1; i++) {
    const d = pts[i + 1].x - pts[i].x
    dx.push(d)
    m.push(d !== 0 ? (pts[i + 1].y - pts[i].y) / d : 0)
  }

  const t: number[] = new Array(n).fill(0)
  t[0] = m[0]
  t[n - 1] = m[n - 2]
  for (let i = 1; i < n - 1; i++) {
    if (m[i - 1] * m[i] <= 0) {
      t[i] = 0
    } else {
      t[i] = (m[i - 1] + m[i]) / 2
    }
  }

  // 单调性约束缩放，彻底防止过冲
  for (let i = 0; i < n - 1; i++) {
    if (Math.abs(m[i]) < 1e-9) {
      t[i] = 0
      t[i + 1] = 0
    } else {
      const a = t[i] / m[i]
      const b = t[i + 1] / m[i]
      const h = Math.hypot(a, b)
      if (h > 3) {
        const s = 3 / h
        t[i] = s * a * m[i]
        t[i + 1] = s * b * m[i]
      }
    }
  }

  const clampY = (y: number) => Math.max(PAD_T, Math.min(baselineY, y))
  let d = `M ${pts[0].x.toFixed(2)} ${pts[0].y.toFixed(2)}`
  for (let i = 0; i < n - 1; i++) {
    const segDx = dx[i]
    const cp1x = pts[i].x + segDx / 3
    const cp1y = clampY(pts[i].y + (t[i] * segDx) / 3)
    const cp2x = pts[i + 1].x - segDx / 3
    const cp2y = clampY(pts[i + 1].y - (t[i + 1] * segDx) / 3)
    d += ` C ${cp1x.toFixed(2)} ${cp1y.toFixed(2)}, ${cp2x.toFixed(2)} ${cp2y.toFixed(2)}, ${pts[i + 1].x.toFixed(2)} ${pts[i + 1].y.toFixed(2)}`
  }

  const area = `${d} L ${pts[n - 1].x.toFixed(2)} ${baselineY.toFixed(2)} L ${pts[0].x.toFixed(2)} ${baselineY.toFixed(2)} Z`
  return { linePath: d, areaPath: area }
}

const lineSeriesPaths = computed(() => {
  const centers = bucketCenters.value
  const top = yAxisMax.value || 1
  const baselineY = PAD_T + PLOT_H

  return visibleSeries.value.map((ser) => {
    const arr = metric.value === 'tokens' ? ser.tokens : ser.cost
    const points = centers.map((x, idx) => {
      const val = arr[idx] || 0
      const y = baselineY - (val / top) * PLOT_H
      return { x, y, val }
    })
    const { linePath, areaPath } = buildMonotonePath(points, baselineY)
    return {
      userId: ser.user_id,
      color: ser.color,
      points,
      linePath,
      areaPath
    }
  })
})

function lineSeriesOpacity(userId: number, isArea: boolean): number {
  if (focusedUserId.value !== null) {
    if (focusedUserId.value === userId) return isArea ? 0.95 : 1
    return isArea ? 0.08 : 0.2
  }
  return isArea ? 0.72 : 0.95
}

// 堆叠柱状模式列几何
const bucketColumns = computed(() => {
  const buckets = props.trend?.buckets ?? []
  const count = buckets.length
  if (count === 0) return []
  const slotW = PLOT_W / count
  const barW = Math.max(2, Math.min(30, slotW * (count > 48 ? 0.78 : 0.62)))
  const top = yAxisMax.value || 1

  return buckets.map((bucket, idx) => {
    const slotX = PAD_L + idx * slotW
    const barX = slotX + (slotW - barW) / 2
    let acc = 0
    const segments: { userId: number; y: number; h: number; color: string }[] = []

    for (const ser of visibleSeries.value) {
      const val = (metric.value === 'tokens' ? ser.tokens[idx] : ser.cost[idx]) || 0
      if (val <= 0) continue
      const yBottom = PAD_T + PLOT_H - (acc / top) * PLOT_H
      acc += val
      const yTop = PAD_T + PLOT_H - (acc / top) * PLOT_H
      const h = Math.max(1.5, yBottom - yTop)
      segments.push({
        userId: ser.user_id,
        y: yBottom - h,
        h,
        color: ser.color
      })
    }

    return { bucket, slotX, slotW, barX, barW, segments }
  })
})

const xTicks = computed(() => {
  const buckets = props.trend?.buckets ?? []
  const count = buckets.length
  if (count === 0) return []
  const maxLabels = 7
  const step = Math.max(1, Math.ceil(count / maxLabels))
  const granularity = props.trend?.granularity ?? 'hour'
  const slotW = PLOT_W / count

  const out: { index: number; x: number; label: string }[] = []
  for (let i = 0; i < count; i += step) {
    const x = chartType.value === 'line' ? bucketCenters.value[i] : PAD_L + i * slotW + slotW / 2
    out.push({
      index: i,
      x,
      label: formatBucketTick(buckets[i], granularity, count > 30)
    })
  }
  return out
})

const hoveredDetail = computed(() => {
  const idx = hoveredIndex.value
  if (idx === null || !props.trend || idx < 0 || idx >= props.trend.buckets.length) {
    return null
  }
  let totalTokens = 0
  let totalCost = 0
  const items: { userId: number; name: string; color: string; tokens: number; cost: number }[] = []
  for (const ser of visibleSeries.value) {
    const tk = ser.tokens[idx] || 0
    const cs = ser.cost[idx] || 0
    if (tk <= 0 && cs <= 0) continue
    totalTokens += tk
    totalCost += cs
    items.push({
      userId: ser.user_id,
      name: ser.display_name,
      color: ser.color,
      tokens: tk,
      cost: cs
    })
  }
  items.sort((a, b) => (metric.value === 'tokens' ? b.tokens - a.tokens : b.cost - a.cost))
  return {
    label: formatBucketTooltip(props.trend.buckets[idx], props.trend.granularity),
    totalTokens,
    totalCost,
    items,
    alignRight: idx < props.trend.buckets.length / 2
  }
})

function toggleSeries(userId: number) {
  const next = new Set(hiddenUserIds.value)
  if (next.has(userId)) {
    next.delete(userId)
  } else {
    next.add(userId)
  }
  hiddenUserIds.value = next
}

function resetVisibility() {
  hiddenUserIds.value = new Set()
}

function niceCeiling(v: number): number {
  if (!Number.isFinite(v) || v <= 0) return 1
  const exp = Math.floor(Math.log10(v))
  const base = Math.pow(10, exp)
  const frac = v / base
  if (frac <= 1.2) return 1.2 * base
  if (frac <= 1.5) return 1.5 * base
  if (frac <= 2) return 2 * base
  if (frac <= 3) return 3 * base
  if (frac <= 5) return 5 * base
  if (frac <= 8) return 8 * base
  return 10 * base
}

function formatTokens(v: number): string {
  const n = Math.max(0, Number(v) || 0)
  if (n >= 1_000_000_000) return `${(n / 1_000_000_000).toFixed(2)}B`
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(0)}K`
  return String(Math.round(n))
}

function formatCostTick(v: number): string {
  const n = Math.max(0, Number(v) || 0)
  if (n >= 100) return `$${Math.round(n)}`
  if (n >= 10) return `$${n.toFixed(1)}`
  return `$${n.toFixed(2)}`
}

function formatBucketTick(raw: string, granularity: 'hour' | 'day', multiDay: boolean): string {
  if (granularity === 'day') {
    return raw.length >= 10 ? raw.slice(5, 10) : raw
  }
  if (raw.length >= 16) {
    return multiDay ? `${raw.slice(5, 10)} ${raw.slice(11, 13)}h` : raw.slice(11, 16)
  }
  return raw
}

function formatBucketTooltip(raw: string, granularity: 'hour' | 'day'): string {
  if (granularity === 'day') return raw
  if (raw.length >= 16) return `${raw.slice(0, 10)} ${raw.slice(11, 16)}`
  return raw
}
</script>
