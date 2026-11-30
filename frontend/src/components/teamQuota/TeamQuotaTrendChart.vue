<template>
  <div
    class="rounded-xl border border-gray-200/80 bg-gray-50/60 p-4 dark:border-dark-700 dark:bg-dark-900/40"
    data-testid="team-quota-trend-chart"
  >
    <!-- 顶部标题与指标切换 -->
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
          {{ t('teamQuota.board.trendTitle') }}
        </h3>
        <span
          v-if="trend"
          class="rounded bg-gray-200/80 px-2 py-0.5 text-[11px] font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300"
        >
          {{
            trend.granularity === 'day'
              ? t('teamQuota.board.trendGranularityDay')
              : t('teamQuota.board.trendGranularityHour')
          }}
        </span>
      </div>
      <div class="flex items-center gap-1 rounded-lg bg-gray-200/70 p-0.5 text-xs dark:bg-dark-800">
        <button
          type="button"
          class="rounded-md px-2.5 py-1 font-medium transition"
          :class="
            metric === 'tokens'
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white'
              : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'
          "
          data-testid="trend-metric-tokens"
          @click="metric = 'tokens'"
        >
          {{ t('teamQuota.board.trendMetricTokens') }}
        </button>
        <button
          type="button"
          class="rounded-md px-2.5 py-1 font-medium transition"
          :class="
            metric === 'cost'
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white'
              : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'
          "
          data-testid="trend-metric-cost"
          @click="metric = 'cost'"
        >
          {{ t('teamQuota.board.trendMetricCost') }}
        </button>
      </div>
    </div>

    <!-- 成员图例筛选器 -->
    <div v-if="seriesWithColor.length > 0" class="mt-3 flex flex-wrap items-center gap-1.5">
      <button
        v-if="hiddenUserIds.size > 0"
        type="button"
        class="rounded-full border border-gray-300 bg-white px-2.5 py-0.5 text-[11px] font-medium text-gray-700 hover:bg-gray-100 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200"
        @click="resetVisibility"
      >
        {{ t('teamQuota.board.trendAllMembers') }}
      </button>
      <button
        v-for="item in seriesWithColor"
        :key="item.user_id"
        type="button"
        class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition"
        :class="
          hiddenUserIds.has(item.user_id)
            ? 'border-gray-200 bg-transparent text-gray-400 line-through opacity-60 dark:border-dark-700 dark:text-gray-500'
            : 'border-gray-200/80 bg-white text-gray-800 shadow-2xs hover:border-gray-300 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200'
        "
        @click="toggleSeries(item.user_id)"
      >
        <span class="h-2 w-2 rounded-full" :style="{ backgroundColor: item.color }"></span>
        <span>{{ item.display_name }}</span>
      </button>
    </div>

    <!-- 图表区 -->
    <div v-if="loading && !trend" class="mt-4 flex h-52 items-center justify-center text-xs text-gray-400">
      {{ t('common.loading') }}
    </div>
    <div
      v-else-if="!hasAnyData"
      class="mt-4 flex h-44 items-center justify-center rounded-lg border border-dashed border-gray-200 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400"
    >
      {{ t('teamQuota.board.trendEmpty') }}
    </div>
    <div v-else class="relative mt-4 select-none" @mouseleave="hoveredIndex = null">
      <svg
        :viewBox="`0 0 ${VIEW_W} ${VIEW_H}`"
        class="h-56 w-full overflow-visible"
        role="img"
        :aria-label="t('teamQuota.board.trendTitle')"
      >
        <!-- Y 轴水平网格线与刻度 -->
        <g v-for="(tick, idx) in yTicks" :key="idx">
          <line
            :x1="PAD_L"
            :x2="VIEW_W - PAD_R"
            :y1="tick.y"
            :y2="tick.y"
            class="stroke-gray-200 dark:stroke-dark-700"
            stroke-width="1"
            :stroke-dasharray="idx === 0 ? undefined : '3 3'"
          />
          <text
            :x="PAD_L - 8"
            :y="tick.y + 3.5"
            text-anchor="end"
            class="fill-gray-400 text-[10px] tabular-nums dark:fill-gray-500"
          >
            {{ tick.label }}
          </text>
        </g>

        <!-- 悬停列高亮背景 -->
        <rect
          v-if="hoveredIndex !== null && bucketColumns[hoveredIndex]"
          :x="bucketColumns[hoveredIndex].slotX"
          :y="PAD_T"
          :width="bucketColumns[hoveredIndex].slotW"
          :height="PLOT_H"
          class="fill-primary-500/10 dark:fill-primary-400/10"
          rx="2"
        />

        <!-- 堆叠柱状条 -->
        <g v-for="(col, bIdx) in bucketColumns" :key="col.bucket">
          <rect
            v-for="seg in col.segments"
            :key="seg.userId"
            :x="col.barX"
            :y="seg.y"
            :width="col.barW"
            :height="seg.h"
            :fill="seg.color"
            :rx="col.barW >= 6 ? 1.5 : 0.5"
            class="transition-opacity duration-150"
            :opacity="hoveredIndex !== null && hoveredIndex !== bIdx ? 0.55 : 0.92"
          />
          <!-- 透明交互命中区 -->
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

        <!-- X 轴刻度标签 -->
        <g v-for="xt in xTicks" :key="xt.index">
          <text
            :x="xt.x"
            :y="VIEW_H - 6"
            text-anchor="middle"
            class="fill-gray-400 text-[10px] tabular-nums dark:fill-gray-500"
          >
            {{ xt.label }}
          </text>
        </g>
      </svg>

      <!-- 悬停明细浮层 -->
      <div
        v-if="hoveredDetail"
        class="pointer-events-none absolute top-2 z-10 min-w-44 rounded-lg border border-gray-200 bg-white/95 p-2.5 text-xs shadow-lg backdrop-blur dark:border-dark-600 dark:bg-dark-800/95"
        :class="hoveredDetail.alignRight ? 'right-3' : 'left-14'"
      >
        <div class="font-semibold text-gray-900 dark:text-white">{{ hoveredDetail.label }}</div>
        <div class="mt-1 flex items-center justify-between gap-4 border-b border-gray-100 pb-1 text-[11px] text-gray-500 dark:border-dark-700 dark:text-gray-400">
          <span>{{ formatTokens(hoveredDetail.totalTokens) }}</span>
          <span class="font-mono font-semibold text-gray-800 dark:text-gray-200">
            ${{ hoveredDetail.totalCost.toFixed(2) }}
          </span>
        </div>
        <div class="mt-1.5 space-y-1">
          <div
            v-for="row in hoveredDetail.items"
            :key="row.userId"
            class="flex items-center justify-between gap-3 text-[11px]"
          >
            <span class="inline-flex items-center gap-1.5 truncate text-gray-700 dark:text-gray-300">
              <span class="h-2 w-2 shrink-0 rounded-full" :style="{ backgroundColor: row.color }"></span>
              <span class="truncate">{{ row.name }}</span>
            </span>
            <span class="shrink-0 font-mono tabular-nums text-gray-900 dark:text-gray-100">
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
import type { TeamQuotaTrendData } from '@/api/teamQuota'

const props = defineProps<{
  trend: TeamQuotaTrendData | null
  loading?: boolean
}>()

const { t } = useI18n()

// 成员配色表（兼顾浅色与深色模式对比度）
const PALETTE = [
  '#6366f1',
  '#10b981',
  '#f59e0b',
  '#ec4899',
  '#06b6d4',
  '#8b5cf6',
  '#ef4444',
  '#14b8a6',
  '#f97316',
  '#3b82f6'
]

const VIEW_W = 800
const VIEW_H = 220
const PAD_L = 54
const PAD_R = 14
const PAD_T = 12
const PAD_B = 26
const PLOT_W = VIEW_W - PAD_L - PAD_R
const PLOT_H = VIEW_H - PAD_T - PAD_B

const metric = ref<'tokens' | 'cost'>('tokens')
const hiddenUserIds = ref<Set<number>>(new Set())
const hoveredIndex = ref<number | null>(null)

// 切换窗口时重置悬停态
watch(
  () => props.trend,
  () => {
    hoveredIndex.value = null
  }
)

const seriesWithColor = computed(() => {
  const list = props.trend?.series ?? []
  return list.map((ser, idx) => ({
    ...ser,
    color: PALETTE[idx % PALETTE.length]
  }))
})

const visibleSeries = computed(() =>
  seriesWithColor.value.filter((ser) => !hiddenUserIds.value.has(ser.user_id))
)

const bucketCount = computed(() => props.trend?.buckets?.length ?? 0)

const bucketTotals = computed(() => {
  const count = bucketCount.value
  const totals = new Array<number>(count).fill(0)
  for (const ser of visibleSeries.value) {
    const arr = metric.value === 'tokens' ? ser.tokens : ser.cost
    for (let i = 0; i < count; i++) {
      totals[i] += arr[i] || 0
    }
  }
  return totals
})

const maxValue = computed(() => {
  let max = 0
  for (const v of bucketTotals.value) {
    if (v > max) max = v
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

const bucketColumns = computed(() => {
  const buckets = props.trend?.buckets ?? []
  const count = buckets.length
  if (count === 0) return []
  const slotW = PLOT_W / count
  const barW = Math.max(1.5, Math.min(28, slotW * (count > 48 ? 0.78 : 0.64)))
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
      const h = Math.max(1, yBottom - yTop)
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
  const slotW = PLOT_W / count
  const granularity = props.trend?.granularity ?? 'hour'

  const out: { index: number; x: number; label: string }[] = []
  for (let i = 0; i < count; i += step) {
    out.push({
      index: i,
      x: PAD_L + i * slotW + slotW / 2,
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
  // 格式：2026-12-03T14:00:00+08:00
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
