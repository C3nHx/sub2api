<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- 未启用提示 -->
      <div
        v-if="!loading && overview && !overview.enabled && !overview.is_admin"
        class="flex items-start gap-3.5 rounded-2xl border border-amber-300/80 bg-gradient-to-r from-amber-50 to-orange-50/60 p-5 shadow-sm dark:border-amber-700/50 dark:from-amber-950/40 dark:to-orange-950/20"
        data-testid="team-quota-disabled"
      >
        <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-amber-500/15 text-amber-600 dark:text-amber-400">
          <Icon name="exclamationTriangle" size="md" :stroke-width="2" />
        </div>
        <div>
          <h2 class="text-base font-semibold text-amber-900 dark:text-amber-200">
            {{ t('teamQuota.disabledTitle') }}
          </h2>
          <p class="mt-1 text-sm text-amber-800/90 dark:text-amber-300/90">
            {{ t('teamQuota.disabledDesc') }}
          </p>
        </div>
      </div>

      <!-- 顶部主面板：环境光感 Header + 12 列 Bento 额度总览 -->
      <div class="card relative overflow-hidden p-6">
        <!-- 顶部克制环境光晕 -->
        <div class="pointer-events-none absolute -right-24 -top-24 h-64 w-64 rounded-full bg-primary-500/10 blur-3xl dark:bg-primary-400/10"></div>
        <div class="pointer-events-none absolute -bottom-24 left-1/3 h-48 w-48 rounded-full bg-indigo-500/5 blur-3xl dark:bg-indigo-400/10"></div>

        <!-- 顶部标题与控制栏 -->
        <div class="relative flex flex-wrap items-center justify-between gap-4">
          <div class="flex items-start gap-3.5">
            <div class="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-primary-500 to-cyan-600 text-white shadow-md shadow-primary-500/25">
              <Icon name="bolt" size="md" :stroke-width="2" />
            </div>
            <div class="space-y-1">
              <div class="flex flex-wrap items-center gap-2">
                <h1 class="text-xl font-bold tracking-tight text-gray-900 dark:text-white">
                  {{ t('teamQuota.title') }}
                </h1>
                <span
                  v-if="overview"
                  class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold"
                  :class="modeBadgeClass(overview.mode)"
                  data-testid="team-quota-mode-badge"
                >
                  <span class="h-1.5 w-1.5 rounded-full bg-current"></span>
                  {{ t(`teamQuota.modes.${overview.mode}`) }}
                </span>
                <span
                  v-if="overview?.tail_guard_active"
                  class="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-semibold text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
                >
                  <span class="h-1.5 w-1.5 animate-pulse rounded-full bg-rose-500"></span>
                  {{ t('teamQuota.account.tailGuardActiveBadge') }}
                </span>
                <span
                  v-if="overview?.account?.plan_type"
                  class="inline-flex items-center rounded-md border border-gray-200/80 bg-gray-50 px-2 py-0.5 font-mono text-[11px] font-semibold uppercase tracking-wide text-gray-700 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200"
                >
                  {{ overview.account.plan_type }}
                </span>
              </div>
              <p class="text-sm text-gray-500 dark:text-gray-400">
                {{ modeDescription }}
              </p>
            </div>
          </div>

          <!-- 右侧操作按钮组 -->
          <div class="flex flex-wrap items-center gap-2.5">
            <!-- 60s 自动刷新滑动开关 -->
            <label
              class="inline-flex cursor-pointer select-none items-center gap-2 rounded-xl border border-gray-200/90 bg-white/80 px-3 py-1.5 text-xs font-medium text-gray-700 shadow-sm transition hover:border-gray-300 dark:border-dark-600 dark:bg-dark-800/80 dark:text-gray-200"
            >
              <input
                v-model="autoRefresh"
                type="checkbox"
                class="sr-only"
                data-testid="auto-refresh-toggle"
              />
              <span
                class="relative inline-flex h-4 w-7 shrink-0 items-center rounded-full transition-colors duration-200"
                :class="autoRefresh ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'"
              >
                <span
                  class="inline-block h-3 w-3 transform rounded-full bg-white shadow-sm transition-transform duration-200"
                  :class="autoRefresh ? 'translate-x-3.5' : 'translate-x-0.5'"
                ></span>
              </span>
              <span>{{ t('teamQuota.autoRefresh') }}</span>
            </label>

            <router-link
              v-if="overview?.is_admin"
              to="/admin/team-quota"
              class="btn btn-secondary btn-sm"
            >
              <Icon name="cog" size="sm" :stroke-width="1.8" />
              <span>{{ t('common.settings') }}</span>
            </router-link>

            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="refreshing || loading"
              data-testid="team-quota-refresh-btn"
              @click="handleRefresh"
            >
              <Icon
                name="refresh"
                size="sm"
                :stroke-width="2"
                :class="{ 'animate-spin': refreshing }"
              />
              <span>{{ refreshing ? t('teamQuota.refreshing') : t('teamQuota.refreshButton') }}</span>
            </button>
          </div>
        </div>

        <!-- 12 列不对称 Bento 额度仪表盘 -->
        <div v-if="overview?.account" class="relative mt-6 space-y-4">
          <div
            v-if="!overview.account.window_7d_valid"
            class="flex items-center gap-2.5 rounded-xl border border-amber-300/80 bg-amber-50/90 px-4 py-2.5 text-xs text-amber-800 dark:border-amber-700/60 dark:bg-amber-950/40 dark:text-amber-200"
          >
            <Icon name="exclamationTriangle" size="sm" class="shrink-0 text-amber-500" />
            <span>{{ t('teamQuota.account.windowInvalidWarning') }}</span>
          </div>

          <div class="grid grid-cols-1 gap-4 xl:grid-cols-12">
            <!-- 主焦点卡（5 列）：7d 周额度环形仪表盘 -->
            <div class="flex flex-col justify-between rounded-2xl border border-gray-200/80 bg-gradient-to-br from-white via-gray-50/60 to-primary-50/40 p-5 shadow-sm dark:border-dark-700/80 dark:from-dark-800/90 dark:via-dark-800/60 dark:to-primary-950/25 xl:col-span-5">
              <div class="flex items-center gap-5">
                <!-- SVG 渐变环形进度表 -->
                <div class="relative flex h-28 w-28 shrink-0 items-center justify-center">
                  <svg class="h-28 w-28 -rotate-90" viewBox="0 0 120 120">
                    <defs>
                      <linearGradient id="tq-ring-grad" x1="0%" y1="0%" x2="100%" y2="100%">
                        <stop offset="0%" :stop-color="ringGradientStops.start" />
                        <stop offset="100%" :stop-color="ringGradientStops.end" />
                      </linearGradient>
                    </defs>
                    <circle
                      cx="60"
                      cy="60"
                      r="48"
                      fill="none"
                      stroke-width="10"
                      class="stroke-gray-200/80 dark:stroke-dark-700"
                    />
                    <circle
                      cx="60"
                      cy="60"
                      r="48"
                      fill="none"
                      stroke="url(#tq-ring-grad)"
                      stroke-width="10"
                      stroke-linecap="round"
                      :stroke-dasharray="RING_CIRCUMFERENCE"
                      :stroke-dashoffset="ringDashOffset"
                      class="transition-all duration-700 ease-out"
                    />
                  </svg>
                  <div class="absolute inset-0 flex flex-col items-center justify-center text-center">
                    <span class="text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:text-gray-500">
                      {{ t('teamQuota.account.remainingPct') }}
                    </span>
                    <span
                      class="text-xl font-extrabold leading-tight tracking-tight tabular-nums"
                      :class="remainingTextClass(remaining7dPct)"
                      data-testid="team-quota-7d-remaining"
                    >
                      {{ formatPct(remaining7dPct) }}
                    </span>
                  </div>
                </div>

                <!-- 右侧主数据读数 -->
                <div class="min-w-0 flex-1 space-y-2.5">
                  <div>
                    <div class="truncate text-base font-bold text-gray-900 dark:text-white">
                      {{ overview.account.name }}
                    </div>
                    <div class="text-xs text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.account.weeklyTitle') }}
                    </div>
                  </div>

                  <div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
                    <div>
                      <span class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.account.usedPct') }}</span>
                      <span
                        class="ml-1.5 text-lg font-bold tabular-nums"
                        :class="percentTextClass(overview.account.used_7d_percent)"
                        data-testid="team-quota-7d-percent"
                      >
                        {{ formatPct(overview.account.used_7d_percent) }}
                      </span>
                    </div>
                    <div v-if="overview.fit && overview.fit.estimated_full_cycle_usd > 0">
                      <span class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.account.estCapacity') }}</span>
                      <span class="ml-1 font-mono text-sm font-bold text-emerald-600 dark:text-emerald-400">
                        ${{ overview.fit.estimated_full_cycle_usd.toFixed(0) }}
                      </span>
                    </div>
                  </div>

                  <div class="h-2 w-full overflow-hidden rounded-full bg-gray-200/80 dark:bg-dark-700">
                    <div
                      class="h-full rounded-full transition-all duration-700"
                      :class="percentBarClass(overview.account.used_7d_percent)"
                      :style="{ width: `${clampPct(overview.account.used_7d_percent)}%` }"
                    ></div>
                  </div>
                </div>
              </div>

              <!-- 底部重置倒计时与观测时间 -->
              <div class="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-gray-200/70 pt-3 text-xs dark:border-dark-700/80">
                <div v-if="overview.account.reset_7d_at" class="flex items-center gap-1.5 text-gray-600 dark:text-gray-300">
                  <Icon name="clock" size="xs" class="text-primary-500" />
                  <span>{{ t('teamQuota.account.resetAt') }}</span>
                  <strong class="font-semibold tabular-nums text-gray-900 dark:text-white">
                    {{ formatShanghaiTime(overview.account.reset_7d_at) }}
                  </strong>
                  <span
                    v-if="overview.account.remaining_7d_seconds > 0"
                    class="rounded-full bg-primary-500/15 px-2 py-0.5 font-mono text-[11px] font-semibold text-primary-700 dark:bg-primary-400/15 dark:text-primary-300"
                  >
                    {{ formatDuration(overview.account.remaining_7d_seconds) }}
                  </span>
                </div>
                <span v-if="overview.account.updated_at" class="text-[11px] tabular-nums text-gray-400 dark:text-gray-500">
                  {{ t('teamQuota.account.updatedAt') }} {{ formatShanghaiTime(overview.account.updated_at) }}
                </span>
              </div>
            </div>

            <!-- 中间卡（4 列）：可用重置卡票券库 & 祈愿重置 -->
            <div
              class="flex flex-col justify-between rounded-2xl border border-indigo-200/75 bg-gradient-to-br from-indigo-50/70 via-white to-violet-50/60 p-5 shadow-sm dark:border-indigo-500/25 dark:from-indigo-950/40 dark:via-dark-800/75 dark:to-violet-950/30 xl:col-span-4"
              data-testid="reset-credits-card"
            >
              <div>
                <div class="flex items-start justify-between gap-3">
                  <div class="flex items-center gap-2.5">
                    <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-500/15 text-indigo-600 dark:bg-indigo-400/20 dark:text-indigo-300">
                      <Icon name="sparkles" size="sm" :stroke-width="2" />
                    </div>
                    <div>
                      <div class="text-sm font-semibold text-gray-900 dark:text-white">
                        {{ t('teamQuota.account.resetCreditsTitle') }}
                      </div>
                      <div class="text-[11px] text-indigo-600/80 dark:text-indigo-300/80">
                        Reset Credits
                      </div>
                    </div>
                  </div>
                  <div class="flex items-baseline gap-1 rounded-xl bg-white/85 px-3 py-1 shadow-sm ring-1 ring-indigo-200/70 dark:bg-dark-900/70 dark:ring-indigo-500/30">
                    <span
                      class="text-2xl font-extrabold leading-none tabular-nums text-indigo-600 dark:text-indigo-300"
                      data-testid="reset-credits-count"
                    >
                      {{ overview.account.reset_credits != null ? overview.account.reset_credits.available_count : '—' }}
                    </span>
                    <span class="text-xs font-medium text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.account.resetCreditsUnit') }}
                    </span>
                  </div>
                </div>

                <!-- 每张重置卡票券列表 -->
                <div v-if="resetCreditItems.length > 0" class="mt-3.5 max-h-28 space-y-1.5 overflow-y-auto pr-0.5">
                  <div
                    v-for="(item, idx) in resetCreditItems"
                    :key="`${item.expiresAt}-${idx}`"
                    class="flex items-center justify-between gap-2 rounded-xl border bg-white/85 px-3 py-1.5 text-[11px] shadow-sm dark:bg-dark-900/60"
                    :class="
                      item.expiringSoon
                        ? 'border-amber-300/80 dark:border-amber-600/50'
                        : 'border-indigo-100/90 dark:border-indigo-800/40'
                    "
                    :data-testid="`reset-credit-item-${idx}`"
                  >
                    <span class="inline-flex items-center gap-1.5 tabular-nums text-gray-700 dark:text-gray-200">
                      <span
                        class="h-2 w-2 shrink-0 rounded-full"
                        :class="item.expiringSoon ? 'animate-pulse bg-amber-500' : 'bg-indigo-500'"
                      ></span>
                      <span>{{ t('teamQuota.account.resetCreditExpiry', { time: item.formatted }) }}</span>
                    </span>
                    <span
                      v-if="item.daysLeft !== null"
                      class="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold"
                      :class="
                        item.expiringSoon
                          ? 'bg-amber-100 text-amber-800 dark:bg-amber-900/50 dark:text-amber-300'
                          : 'bg-indigo-100/80 text-indigo-700 dark:bg-indigo-900/50 dark:text-indigo-300'
                      "
                    >
                      {{
                        item.expiringSoon
                          ? t('teamQuota.account.resetCreditExpiringSoon', { days: item.daysLeft })
                          : t('teamQuota.account.resetCreditDaysLeft', { days: item.daysLeft })
                      }}
                    </span>
                  </div>
                </div>
                <div
                  v-else
                  class="mt-3.5 rounded-xl border border-dashed border-indigo-200/80 bg-white/50 px-3 py-2.5 text-xs text-gray-500 dark:border-indigo-800/40 dark:bg-dark-900/30 dark:text-gray-400"
                >
                  {{
                    overview.account.reset_credits == null
                      ? t('teamQuota.account.resetCreditsUnknown')
                      : t('teamQuota.account.resetCreditsEmpty')
                  }}
                </div>
              </div>

              <!-- 祈愿重置操作坞（不消耗重置卡） -->
              <div class="mt-3.5 rounded-xl bg-white/85 p-2.5 ring-1 ring-indigo-200/60 dark:bg-dark-900/60 dark:ring-indigo-500/20">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <span
                    class="inline-flex items-center gap-1.5 text-xs font-semibold text-indigo-800 dark:text-indigo-200"
                    data-testid="reset-wish-count"
                  >
                    <Icon name="fire" size="xs" class="text-indigo-500 dark:text-indigo-400" />
                    {{ t('teamQuota.account.wishCountLabel', { count: resetWishCount }) }}
                  </span>
                  <button
                    type="button"
                    class="inline-flex items-center gap-1.5 rounded-lg bg-gradient-to-r from-indigo-500 to-violet-500 px-3 py-1.5 text-xs font-semibold text-white shadow-sm shadow-indigo-500/25 transition hover:from-indigo-600 hover:to-violet-600 active:scale-95 disabled:opacity-50"
                    :disabled="wishing"
                    data-testid="reset-wish-btn"
                    @click="handleResetWish"
                  >
                    <Icon name="sparkles" size="xs" :stroke-width="2" />
                    <span>{{ myWished ? t('teamQuota.account.wishButtonWished') : t('teamQuota.account.wishButton') }}</span>
                  </button>
                </div>
                <p class="mt-1.5 text-[11px] leading-snug text-gray-500 dark:text-gray-400">
                  {{ t('teamQuota.account.wishHint') }}
                </p>
              </div>
            </div>

            <!-- 右侧双层状态小卡（3 列）：5h 短窗 + 附加积分余额 -->
            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:col-span-3 xl:grid-cols-1">
              <!-- 上卡：5h 短窗状态 -->
              <div class="flex flex-col justify-between rounded-2xl border border-gray-200/80 bg-gray-50/70 p-4 dark:border-dark-700/80 dark:bg-dark-800/50">
                <div class="flex items-center justify-between gap-2">
                  <div class="flex items-center gap-2">
                    <div class="flex h-8 w-8 items-center justify-center rounded-xl bg-sky-500/15 text-sky-600 dark:bg-sky-400/15 dark:text-sky-400">
                      <Icon name="clock" size="sm" :stroke-width="2" />
                    </div>
                    <span class="text-xs font-semibold text-gray-800 dark:text-gray-200">
                      {{ t('teamQuota.account.fiveHourTitle') }}
                    </span>
                  </div>
                  <span
                    v-if="overview.account.five_hour_active"
                    class="font-mono text-sm font-bold tabular-nums"
                    :class="remainingTextClass(remaining5hPct)"
                  >
                    {{ formatPct(remaining5hPct) }}
                  </span>
                </div>

                <template v-if="overview.account.five_hour_active">
                  <div class="mt-3 h-2 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                    <div
                      class="h-full rounded-full bg-gradient-to-r from-sky-400 to-cyan-500 transition-all duration-300"
                      :style="{ width: `${clampPct(overview.account.used_5h_percent)}%` }"
                    ></div>
                  </div>
                  <div class="mt-1.5 flex items-center justify-between text-[11px] text-gray-500 dark:text-gray-400">
                    <span>{{ t('teamQuota.account.usedPct') }} {{ formatPct(overview.account.used_5h_percent) }}</span>
                    <span v-if="overview.account.reset_5h_at">{{ formatShanghaiTime(overview.account.reset_5h_at) }}</span>
                  </div>
                </template>
                <div v-else class="mt-3 flex items-center gap-2 rounded-xl bg-emerald-500/10 px-3 py-2 text-xs text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
                  <Icon name="checkCircle" size="xs" class="shrink-0" />
                  <span class="leading-snug">{{ t('teamQuota.account.fiveHourInactive') }}</span>
                </div>
              </div>

              <!-- 下卡：附加积分余额 -->
              <div class="flex flex-col justify-between rounded-2xl border border-emerald-200/70 bg-gradient-to-br from-emerald-50/60 via-white to-teal-50/40 p-4 dark:border-emerald-800/40 dark:from-emerald-950/30 dark:via-dark-800/70 dark:to-teal-950/20">
                <div class="flex items-center gap-2">
                  <div class="flex h-8 w-8 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-600 dark:bg-emerald-400/20 dark:text-emerald-400">
                    <Icon name="creditCard" size="sm" :stroke-width="2" />
                  </div>
                  <span class="text-xs font-semibold text-gray-700 dark:text-gray-300">
                    {{ t('teamQuota.account.creditsBalance') }}
                  </span>
                </div>
                <div class="mt-3 flex items-baseline justify-between gap-2">
                  <span
                    class="font-mono text-2xl font-extrabold tracking-tight tabular-nums text-emerald-700 dark:text-emerald-300"
                    data-testid="team-quota-credits-balance"
                  >
                    {{ formatCreditBalance(overview.account.credits) }}
                  </span>
                  <span class="text-[11px] font-medium text-emerald-600/70 dark:text-emerald-400/70">Credits</span>
                </div>
              </div>
            </div>
          </div>

          <!-- 保底免限额模型规则条 -->
          <div
            v-if="overview.protected_model_patterns.length > 0"
            class="flex flex-wrap items-center gap-2 rounded-xl border border-emerald-200/60 bg-emerald-50/40 px-3.5 py-2 text-xs dark:border-emerald-900/40 dark:bg-emerald-950/20"
          >
            <Icon name="shield" size="xs" class="text-emerald-600 dark:text-emerald-400" />
            <span class="font-medium text-emerald-800 dark:text-emerald-300">
              {{ t('teamQuota.account.protectedModelsLabel') }}
            </span>
            <div class="flex flex-wrap items-center gap-1.5">
              <span
                v-for="pat in overview.protected_model_patterns"
                :key="pat"
                class="rounded-md bg-white/90 px-2 py-0.5 font-mono text-[11px] font-medium text-emerald-700 shadow-sm ring-1 ring-emerald-200/80 dark:bg-dark-800/80 dark:text-emerald-300 dark:ring-emerald-800/50"
              >
                {{ pat }}
              </span>
            </div>
          </div>
        </div>

        <div
          v-else-if="!loading"
          class="relative mt-6 flex flex-col items-center justify-center rounded-2xl border border-dashed border-gray-300 p-8 text-center dark:border-dark-600"
        >
          <Icon name="cloud" size="xl" class="text-gray-300 dark:text-dark-600" />
          <p class="mt-2 font-semibold text-gray-800 dark:text-gray-200">{{ t('teamQuota.noAccountTitle') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('teamQuota.noAccountDesc') }}</p>
        </div>
      </div>

      <!-- 我的本周期额度 + 车队闲置共享池 -->
      <div v-if="overview?.me && !overview.me.excluded" class="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <!-- 我的配额卡片（8 列） -->
        <div class="card flex flex-col justify-between p-5 xl:col-span-8">
          <div>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2.5">
                <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-primary-500/15 text-primary-600 dark:bg-primary-400/15 dark:text-primary-400">
                  <Icon name="userCircle" size="sm" :stroke-width="2" />
                </div>
                <div>
                  <h2 class="text-sm font-semibold text-gray-900 dark:text-white">
                    {{ t('teamQuota.me.title') }}
                  </h2>
                  <p class="text-[11px] text-gray-500 dark:text-gray-400">
                    {{ overview.me.display_name }}
                  </p>
                </div>
              </div>
              <div class="flex items-center gap-2">
                <span
                  v-if="overview.me.is_restricted_now"
                  class="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-semibold text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
                >
                  <Icon name="shield" size="xs" />
                  {{ t('teamQuota.me.restrictedBadge') }}
                </span>
                <span
                  class="inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-bold tabular-nums"
                  :class="
                    overview.me.remaining_pct > 2
                      ? 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200/80 dark:bg-emerald-950/50 dark:text-emerald-300 dark:ring-emerald-800/50'
                      : 'bg-amber-50 text-amber-700 ring-1 ring-amber-200/80 dark:bg-amber-950/50 dark:text-amber-300 dark:ring-amber-800/50'
                  "
                >
                  {{ t('teamQuota.me.remaining') }} {{ formatPct(overview.me.remaining_pct) }}
                </span>
              </div>
            </div>

            <!-- 个人进度条可视化 -->
            <div class="mt-4">
              <div class="mb-1.5 flex items-baseline justify-between text-xs">
                <span class="text-gray-500 dark:text-gray-400">
                  {{ t('teamQuota.me.used') }}
                  <strong class="ml-1 font-semibold tabular-nums text-gray-900 dark:text-white">
                    {{ formatPct(overview.me.cycle_used_pct) }}
                  </strong>
                </span>
                <span class="text-gray-500 dark:text-gray-400">
                  {{ t('teamQuota.me.effectiveLimit') }}
                  <strong class="ml-1 font-semibold tabular-nums text-primary-600 dark:text-primary-400">
                    {{ formatPct(overview.me.effective_limit_pct) }}
                  </strong>
                </span>
              </div>
              <div class="h-2.5 w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                <div
                  class="h-full rounded-full transition-all duration-500"
                  :class="overview.me.is_over_cap ? 'bg-gradient-to-r from-rose-500 to-orange-500' : 'bg-gradient-to-r from-primary-500 to-cyan-500'"
                  :style="{ width: `${memberBarWidth(overview.me)}%` }"
                ></div>
              </div>
            </div>

            <!-- 四栏精简构成指标 -->
            <div class="mt-4 grid grid-cols-2 gap-2.5 sm:grid-cols-4">
              <div class="rounded-xl bg-gray-50/90 px-3.5 py-2.5 dark:bg-dark-900/50">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.baseShare') }}</div>
                <div class="mt-0.5 text-base font-bold tabular-nums text-gray-900 dark:text-white">
                  {{ formatPct(overview.me.base_share_pct) }}
                </div>
              </div>
              <div class="rounded-xl bg-gray-50/90 px-3.5 py-2.5 dark:bg-dark-900/50">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.transfers') }}</div>
                <div class="mt-0.5 text-base font-bold tabular-nums" :class="signedClass(overview.me.net_transfer_pct)">
                  {{ formatSignedPct(overview.me.net_transfer_pct) }}
                </div>
              </div>
              <div class="rounded-xl bg-gray-50/90 px-3.5 py-2.5 dark:bg-dark-900/50">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.carryover') }}</div>
                <div class="mt-0.5 text-base font-bold tabular-nums" :class="signedClass(overview.me.loan_carryover_pct)">
                  {{ formatSignedPct(overview.me.loan_carryover_pct) }}
                </div>
              </div>
              <div class="rounded-xl bg-primary-50/60 px-3.5 py-2.5 ring-1 ring-primary-200/60 dark:bg-primary-950/30 dark:ring-primary-800/40">
                <div class="text-[11px] text-primary-700/80 dark:text-primary-300/80">{{ t('teamQuota.me.effectiveLimit') }}</div>
                <div class="mt-0.5 text-base font-bold tabular-nums text-primary-700 dark:text-primary-300">
                  {{ formatPct(overview.me.effective_limit_pct) }}
                </div>
              </div>
            </div>
          </div>

          <!-- 个人闲置共享滑动开关坞 -->
          <div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-gray-100 pt-4 dark:border-dark-700/80">
            <label class="flex cursor-pointer items-start gap-3">
              <input
                v-model="sharePrefForm.share_idle_enabled"
                type="checkbox"
                class="sr-only"
                data-testid="share-idle-toggle"
              />
              <span
                class="relative mt-0.5 inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors duration-200"
                :class="sharePrefForm.share_idle_enabled ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'"
              >
                <span
                  class="inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-sm transition-transform duration-200"
                  :class="sharePrefForm.share_idle_enabled ? 'translate-x-4' : 'translate-x-0.5'"
                ></span>
              </span>
              <span class="space-y-0.5">
                <span class="block text-sm font-medium text-gray-900 dark:text-gray-100">
                  {{ t('teamQuota.me.idleShareLabel') }}
                </span>
                <span class="block text-xs text-gray-500 dark:text-gray-400">
                  {{ t('teamQuota.me.idleShareHint') }}
                </span>
              </span>
            </label>

            <div class="flex items-center gap-2">
              <label class="text-xs font-medium text-gray-600 dark:text-gray-400">
                {{ t('teamQuota.me.reserveLabel') }}
              </label>
              <input
                v-model.number="sharePrefForm.reserve_pct"
                type="number"
                min="0"
                max="100"
                step="1"
                class="input w-20 py-1.5 text-center font-mono text-xs"
              />
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="savingSharePref"
                data-testid="save-share-pref-btn"
                @click="handleSaveSharePref"
              >
                {{ savingSharePref ? t('common.saving') : t('teamQuota.me.saveSharePref') }}
              </button>
            </div>
          </div>
        </div>

        <!-- 车队闲置共享池卡片（4 列） -->
        <div class="card flex flex-col justify-between p-5 xl:col-span-4">
          <div>
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2.5">
                <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-teal-500/15 text-teal-600 dark:bg-teal-400/15 dark:text-teal-400">
                  <Icon name="users" size="sm" :stroke-width="2" />
                </div>
                <div>
                  <h2 class="text-sm font-semibold text-gray-900 dark:text-white">
                    {{ t('teamQuota.idlePool.title') }}
                  </h2>
                  <p class="text-[11px] text-gray-500 dark:text-gray-400">
                    {{ t('teamQuota.idlePool.sharingMembers', { count: overview.idle_pool.sharing_members }) }}
                  </p>
                </div>
              </div>
              <span
                v-if="overview.idle_pool.remaining_pool_pct > 0"
                class="rounded-full bg-emerald-500/15 px-2.5 py-0.5 font-mono text-xs font-bold text-emerald-700 dark:text-emerald-300"
              >
                +{{ formatPct(overview.idle_pool.remaining_pool_pct) }}
              </span>
            </div>

            <div
              v-if="overview.idle_pool.tail_release_active"
              class="mt-3 flex items-center gap-2 rounded-xl bg-emerald-50 px-3 py-2 text-xs font-medium text-emerald-700 ring-1 ring-emerald-200/80 dark:bg-emerald-950/40 dark:text-emerald-300 dark:ring-emerald-800/50"
            >
              <span class="h-2 w-2 shrink-0 animate-pulse rounded-full bg-emerald-500"></span>
              <span>{{ t('teamQuota.idlePool.tailReleaseActive', { hours: overview.idle_pool.tail_release_hours }) }}</span>
            </div>

            <!-- 池水位条 -->
            <div class="mt-4">
              <div class="h-2.5 w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                <div
                  class="h-full rounded-full bg-gradient-to-r from-emerald-500 to-teal-400 transition-all duration-500"
                  :style="{
                    width: `${
                      overview.idle_pool.total_pool_pct > 0
                        ? clampPct((overview.idle_pool.remaining_pool_pct / overview.idle_pool.total_pool_pct) * 100)
                        : 0
                    }%`
                  }"
                ></div>
              </div>
            </div>
          </div>

          <div class="mt-4 grid grid-cols-3 gap-2 text-center">
            <div class="rounded-xl bg-gray-50/90 px-2.5 py-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.idlePool.total') }}</div>
              <div class="mt-1 text-base font-bold tabular-nums text-gray-900 dark:text-white">
                {{ formatPct(overview.idle_pool.total_pool_pct) }}
              </div>
            </div>
            <div class="rounded-xl bg-gray-50/90 px-2.5 py-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.idlePool.used') }}</div>
              <div class="mt-1 text-base font-bold tabular-nums text-amber-600 dark:text-amber-400">
                {{ formatPct(overview.idle_pool.used_pool_pct) }}
              </div>
            </div>
            <div class="rounded-xl bg-emerald-50/70 px-2.5 py-3 dark:bg-emerald-950/30">
              <div class="text-[11px] text-emerald-700/80 dark:text-emerald-300/80">{{ t('teamQuota.idlePool.remaining') }}</div>
              <div class="mt-1 text-base font-bold tabular-nums text-emerald-600 dark:text-emerald-400">
                {{ formatPct(overview.idle_pool.remaining_pool_pct) }}
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 待审批借调申请横幅 -->
      <div
        v-if="overview && overview.pending_incoming.length > 0"
        class="relative overflow-hidden rounded-2xl border border-primary-300/80 bg-gradient-to-r from-primary-50/90 via-white to-cyan-50/60 p-4 shadow-sm dark:border-primary-600/50 dark:from-primary-950/40 dark:via-dark-800/80 dark:to-cyan-950/30"
        data-testid="pending-incoming-banner"
      >
        <div class="flex items-center gap-2 text-sm font-semibold text-primary-900 dark:text-primary-200">
          <div class="flex h-7 w-7 items-center justify-center rounded-lg bg-primary-500/15 text-primary-600 dark:text-primary-400">
            <Icon name="bell" size="sm" :stroke-width="2" />
          </div>
          <span>{{ t('teamQuota.transfers.pendingBannerTitle', { count: overview.pending_incoming.length }) }}</span>
        </div>
        <div class="mt-3 space-y-2">
          <div
            v-for="req in overview.pending_incoming"
            :key="req.id"
            class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-primary-200/60 bg-white/95 px-4 py-3 text-sm shadow-sm dark:border-dark-700 dark:bg-dark-800/95"
          >
            <div class="flex items-center gap-3">
              <div
                class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-xs font-bold text-white"
                :style="{ backgroundColor: memberColor(req.to_user_id) }"
              >
                {{ memberInitial(req.to_label) }}
              </div>
              <div class="space-y-0.5">
                <div class="flex flex-wrap items-center gap-2 font-medium text-gray-900 dark:text-white">
                  <span>{{ req.to_label }} 申请借调</span>
                  <span class="rounded-md bg-primary-500/15 px-2 py-0.5 font-mono text-sm font-bold text-primary-700 dark:text-primary-300">
                    {{ formatPct(req.amount_pct) }}
                  </span>
                  <span class="rounded-full bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                    {{ req.kind === 'loan' ? t('teamQuota.transfers.kindBadgeLoan') : t('teamQuota.transfers.kindBadgeGift') }}
                  </span>
                </div>
                <div v-if="req.note" class="text-xs text-gray-500 dark:text-gray-400">{{ req.note }}</div>
              </div>
            </div>
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="respondingId === req.id"
                :data-testid="`accept-transfer-${req.id}`"
                @click="handleRespondTransfer(req.id, 'accept')"
              >
                <Icon name="check" size="xs" :stroke-width="2.5" />
                <span>{{ t('teamQuota.transfers.acceptBtn') }}</span>
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="respondingId === req.id"
                :data-testid="`reject-transfer-${req.id}`"
                @click="handleRespondTransfer(req.id, 'reject')"
              >
                {{ t('teamQuota.transfers.rejectBtn') }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- 主工作区卡片（胶囊 Tab 栏 + 5 档时间窗分析 + 趋势图 + 成员排行表） -->
      <div v-if="overview" class="card overflow-hidden">
        <!-- 顶部导航条 -->
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 bg-gray-50/50 px-5 py-3.5 dark:border-dark-700/80 dark:bg-dark-900/40">
          <!-- 胶囊分段主 Tabs -->
          <div class="inline-flex flex-wrap items-center gap-1 rounded-xl bg-gray-200/60 p-1 dark:bg-dark-800">
            <button
              v-for="tab in tabs"
              :key="tab.key"
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-sm font-medium transition-all duration-150"
              :class="
                activeTab === tab.key
                  ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                  : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'
              "
              :data-testid="`tab-${tab.key}`"
              @click="activeTab = tab.key"
            >
              <Icon :name="tab.icon" size="sm" :stroke-width="1.8" />
              <span>{{ tab.label }}</span>
              <span
                v-if="tab.badge"
                class="inline-flex min-w-4 items-center justify-center rounded-full bg-rose-500 px-1.5 py-0.5 text-[10px] font-bold text-white"
              >
                {{ tab.badge }}
              </span>
            </button>
          </div>

          <!-- 5 档时间窗切换 + 排除账号控制 -->
          <div v-if="activeTab === 'board'" class="flex flex-wrap items-center gap-2.5">
            <div class="inline-flex items-center gap-0.5 rounded-xl bg-gray-200/60 p-1 text-xs dark:bg-dark-800">
              <button
                v-for="win in usageWindows"
                :key="win.key"
                type="button"
                class="rounded-lg px-2.5 py-1 font-medium transition-all duration-150"
                :class="
                  selectedWindow === win.key
                    ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300'
                    : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'
                "
                :data-testid="`usage-window-${win.key}`"
                @click="selectUsageWindow(win.key)"
              >
                {{ win.label }}
              </button>
            </div>

            <!-- 管理员排除账号切换开关 -->
            <label
              v-if="overview.is_admin && (excludedHiddenCount > 0 || showExcluded)"
              class="inline-flex cursor-pointer select-none items-center gap-2 rounded-xl border border-gray-200/90 bg-white px-2.5 py-1 text-xs font-medium text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300"
            >
              <input
                v-model="showExcluded"
                type="checkbox"
                class="sr-only"
                data-testid="show-excluded-toggle"
                @change="handleToggleExcluded"
              />
              <span
                class="relative inline-flex h-4 w-7 shrink-0 items-center rounded-full transition-colors duration-200"
                :class="showExcluded ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'"
              >
                <span
                  class="inline-block h-3 w-3 transform rounded-full bg-white shadow-sm transition-transform duration-200"
                  :class="showExcluded ? 'translate-x-3.5' : 'translate-x-0.5'"
                ></span>
              </span>
              <span>{{ t('teamQuota.board.showExcludedToggle', { count: excludedHiddenCount }) }}</span>
            </label>
            <span
              v-else-if="excludedHiddenCount > 0"
              class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-1 text-[11px] font-medium text-gray-500 dark:bg-dark-800 dark:text-gray-400"
              data-testid="excluded-hidden-hint"
            >
              <Icon name="eyeOff" size="xs" />
              {{ t('teamQuota.board.excludedHiddenHint', { count: excludedHiddenCount }) }}
            </span>
          </div>
        </div>

        <!-- Tab 1: 用量分析与排行 -->
        <div v-if="activeTab === 'board'" class="space-y-5 p-6">
          <!-- 时间范围 + 5 枚彩色图标 KPI 卡片 -->
          <div class="space-y-3">
            <div v-if="usageWindow" class="flex items-center gap-1.5 text-xs text-gray-500 dark:text-gray-400">
              <Icon name="calendar" size="xs" class="text-primary-500" />
              <span>
                {{
                  t('teamQuota.board.windowRange', {
                    start: formatShanghaiTime(usageWindow.start_at),
                    end: formatShanghaiTime(usageWindow.end_at)
                  })
                }}
              </span>
            </div>

            <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5" data-testid="usage-summary-cards">
              <div class="group rounded-2xl border border-gray-200/80 bg-white p-4 shadow-sm transition hover:-translate-y-0.5 hover:border-primary-300/80 hover:shadow-md dark:border-dark-700/80 dark:bg-dark-800/60 dark:hover:border-primary-600/50">
                <div class="flex items-center gap-3">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-teal-500/15 text-teal-600 dark:bg-teal-400/15 dark:text-teal-400">
                    <Icon name="users" size="sm" :stroke-width="2" />
                  </div>
                  <div class="min-w-0">
                    <div class="truncate text-[11px] font-medium text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.board.summaryUsers') }}
                    </div>
                    <div class="mt-0.5 text-lg font-extrabold tracking-tight tabular-nums text-gray-900 dark:text-white">
                      {{ displayedSummary.active_users }}
                      <span class="text-xs font-medium text-gray-400">/ {{ displayedSummary.total_users }}</span>
                    </div>
                  </div>
                </div>
              </div>

              <div class="group rounded-2xl border border-gray-200/80 bg-white p-4 shadow-sm transition hover:-translate-y-0.5 hover:border-sky-300/80 hover:shadow-md dark:border-dark-700/80 dark:bg-dark-800/60 dark:hover:border-sky-600/50">
                <div class="flex items-center gap-3">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-sky-500/15 text-sky-600 dark:bg-sky-400/15 dark:text-sky-400">
                    <Icon name="chart" size="sm" :stroke-width="2" />
                  </div>
                  <div class="min-w-0">
                    <div class="truncate text-[11px] font-medium text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.board.summaryRequests') }}
                    </div>
                    <div class="mt-0.5 text-lg font-extrabold tracking-tight tabular-nums text-gray-900 dark:text-white">
                      {{ formatInt(displayedSummary.requests) }}
                    </div>
                  </div>
                </div>
              </div>

              <div class="group rounded-2xl border border-gray-200/80 bg-white p-4 shadow-sm transition hover:-translate-y-0.5 hover:border-indigo-300/80 hover:shadow-md dark:border-dark-700/80 dark:bg-dark-800/60 dark:hover:border-indigo-600/50">
                <div class="flex items-center gap-3">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-indigo-500/15 text-indigo-600 dark:bg-indigo-400/15 dark:text-indigo-400">
                    <Icon name="database" size="sm" :stroke-width="2" />
                  </div>
                  <div class="min-w-0">
                    <div class="truncate text-[11px] font-medium text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.board.summaryTokens') }}
                    </div>
                    <div class="mt-0.5 text-lg font-extrabold tracking-tight tabular-nums text-gray-900 dark:text-white">
                      {{ formatTokens(displayedSummary.tokens) }}
                    </div>
                  </div>
                </div>
              </div>

              <div class="group rounded-2xl border border-gray-200/80 bg-white p-4 shadow-sm transition hover:-translate-y-0.5 hover:border-violet-300/80 hover:shadow-md dark:border-dark-700/80 dark:bg-dark-800/60 dark:hover:border-violet-600/50">
                <div class="flex items-center gap-3">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-violet-500/15 text-violet-600 dark:bg-violet-400/15 dark:text-violet-400">
                    <Icon name="dollar" size="sm" :stroke-width="2" />
                  </div>
                  <div class="min-w-0">
                    <div class="truncate text-[11px] font-medium text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.board.summaryCost') }}
                    </div>
                    <div class="mt-0.5 font-mono text-lg font-extrabold tracking-tight tabular-nums text-violet-600 dark:text-violet-400">
                      ${{ displayedSummary.standard_cost.toFixed(2) }}
                    </div>
                  </div>
                </div>
              </div>

              <div class="group rounded-2xl border border-gray-200/80 bg-white p-4 shadow-sm transition hover:-translate-y-0.5 hover:border-emerald-300/80 hover:shadow-md dark:border-dark-700/80 dark:bg-dark-800/60 dark:hover:border-emerald-600/50">
                <div class="flex items-center gap-3">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-600 dark:bg-emerald-400/15 dark:text-emerald-400">
                    <Icon name="trendingUp" size="sm" :stroke-width="2" />
                  </div>
                  <div class="min-w-0">
                    <div class="truncate text-[11px] font-medium text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.board.summaryCpm') }}
                    </div>
                    <div class="mt-0.5 font-mono text-lg font-extrabold tracking-tight tabular-nums text-emerald-600 dark:text-emerald-400">
                      {{ formatCpm(displayedSummary.cost_per_million_tokens) }}
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- 按成员堆叠趋势图（颜色与下方排行榜头像保持一致） -->
          <TeamQuotaTrendChart
            :trend="usageWindow?.trend ?? null"
            :loading="usageLoading"
            :color-map="memberColorMap"
          />

          <!-- 成员用量与配额排行榜 -->
          <div class="overflow-x-auto rounded-2xl border border-gray-200/80 bg-white dark:border-dark-700/80 dark:bg-dark-900/30">
            <table class="min-w-full divide-y divide-gray-200/80 text-sm dark:divide-dark-700/80">
              <thead class="bg-gray-50/90 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:bg-dark-900/70 dark:text-gray-400">
                <tr>
                  <th class="px-5 py-3.5 text-left">{{ t('teamQuota.board.memberCol') }}</th>
                  <th class="px-4 py-3.5 text-left">{{ t('teamQuota.board.shareCol') }}</th>
                  <th class="px-4 py-3.5 text-left">{{ t('teamQuota.board.usedPctCol') }}</th>
                  <th class="px-4 py-3.5 text-right">{{ t('teamQuota.board.spendCol') }}</th>
                  <th class="px-4 py-3.5 text-right">{{ t('teamQuota.board.cpmCol') }}</th>
                  <th class="px-4 py-3.5 text-right">{{ t('teamQuota.board.requestsCol') }}</th>
                  <th class="px-4 py-3.5 text-right">{{ t('teamQuota.board.tokensCol') }}</th>
                  <th class="px-4 py-3.5 text-center">{{ t('teamQuota.board.statusCol') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-800/80">
                <tr v-if="displayedUsers.length === 0">
                  <td colspan="8" class="px-5 py-10 text-center text-sm text-gray-500 dark:text-gray-400">
                    {{ t('teamQuota.board.emptyMembers') }}
                  </td>
                </tr>
                <template v-for="(m, idx) in displayedUsers" :key="m.user_id">
                  <tr
                    class="transition-colors hover:bg-primary-50/30 dark:hover:bg-dark-800/60"
                    :class="m.is_me ? 'bg-primary-50/25 dark:bg-primary-950/15' : ''"
                    :data-testid="`member-row-${m.user_id}`"
                  >
                    <td class="px-5 py-4">
                      <div class="flex items-center gap-3">
                        <!-- 排名徽章 -->
                        <span
                          class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] font-bold tabular-nums"
                          :class="rankBadgeClass(idx)"
                        >
                          {{ idx + 1 }}
                        </span>
                        <!-- 成员首字母头像（与趋势图同色） -->
                        <div
                          class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-xs font-bold text-white shadow-sm"
                          :style="{ backgroundColor: memberColor(m.user_id) }"
                        >
                          {{ memberInitial(m.display_name) }}
                        </div>
                        <div class="min-w-0">
                          <div class="flex items-center gap-1.5">
                            <span class="truncate font-semibold text-gray-900 dark:text-white">{{ m.display_name }}</span>
                            <span
                              v-if="m.is_me"
                              class="rounded-md bg-primary-500/15 px-1.5 py-0.5 text-[10px] font-bold text-primary-700 dark:bg-primary-400/20 dark:text-primary-300"
                            >
                              {{ t('teamQuota.board.youBadge') }}
                            </span>
                          </div>
                          <div v-if="m.email" class="truncate text-xs text-gray-400 dark:text-gray-500">{{ m.email }}</div>
                        </div>
                      </div>
                    </td>

                    <td class="px-4 py-4 tabular-nums">
                      <template v-if="!m.excluded">
                        <span class="font-semibold text-gray-800 dark:text-gray-200">{{ formatPct(m.effective_limit_pct) }}</span>
                        <span
                          v-if="m.net_transfer_pct !== 0 || m.loan_carryover_pct !== 0"
                          class="ml-1 text-xs text-gray-400"
                        >
                          ({{ formatPct(m.base_share_pct) }})
                        </span>
                      </template>
                      <span v-else class="text-xs text-gray-400">—</span>
                    </td>

                    <td class="px-4 py-4">
                      <div class="flex items-center gap-2.5">
                        <div class="h-2 w-24 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                          <div
                            class="h-full rounded-full transition-all duration-500"
                            :class="m.is_over_cap ? 'bg-gradient-to-r from-rose-500 to-orange-500' : 'bg-gradient-to-r from-primary-500 to-cyan-500'"
                            :style="{ width: `${memberBarWidth(m)}%` }"
                          ></div>
                        </div>
                        <span class="font-mono text-xs font-bold tabular-nums text-gray-900 dark:text-white">
                          {{ formatPct(m.cycle_used_pct) }}
                        </span>
                      </div>
                    </td>

                    <td class="px-4 py-4 text-right font-mono text-sm font-bold tabular-nums text-gray-900 dark:text-white">
                      ${{ m.standard_cost.toFixed(2) }}
                    </td>
                    <td class="px-4 py-4 text-right font-mono text-xs tabular-nums text-emerald-600 dark:text-emerald-400">
                      {{ formatCpm(m.cost_per_million_tokens) }}
                    </td>
                    <td class="px-4 py-4 text-right font-mono text-xs tabular-nums text-gray-700 dark:text-gray-300">
                      {{ formatInt(m.requests) }}
                    </td>
                    <td class="px-4 py-4 text-right font-mono text-xs tabular-nums text-gray-700 dark:text-gray-300">
                      {{ formatTokens(m.tokens) }}
                    </td>

                    <td class="px-4 py-4 text-center">
                      <span
                        v-if="m.excluded"
                        class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-0.5 text-xs font-medium text-gray-500 dark:bg-dark-700 dark:text-gray-400"
                      >
                        {{ t('teamQuota.board.excludedBadge') }}
                      </span>
                      <span
                        v-else-if="m.is_restricted_now"
                        class="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-semibold text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-rose-500"></span>
                        {{ t('teamQuota.me.restrictedBadge') }}
                      </span>
                      <span
                        v-else-if="m.is_over_cap"
                        class="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2.5 py-0.5 text-xs font-semibold text-amber-700 dark:bg-amber-900/40 dark:text-amber-300"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-amber-500"></span>
                        {{ t('teamQuota.board.overCapBadge') }}
                      </span>
                      <span
                        v-else-if="m.share_idle_enabled"
                        class="inline-flex items-center gap-1 rounded-full bg-sky-100 px-2.5 py-0.5 text-xs font-semibold text-sky-700 dark:bg-sky-900/40 dark:text-sky-300"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-sky-500"></span>
                        {{ t('teamQuota.board.sharingBadge') }}
                      </span>
                      <span
                        v-else
                        class="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-emerald-500"></span>
                        {{ t('teamQuota.board.normalBadge') }}
                      </span>
                    </td>
                  </tr>

                  <!-- 分模型明细子行 -->
                  <tr v-if="m.models.length > 0" class="bg-gray-50/50 dark:bg-dark-900/35">
                    <td colspan="8" class="px-5 py-2.5 pl-14">
                      <div class="flex flex-wrap items-center gap-2 text-xs">
                        <span class="text-[11px] font-medium text-gray-400 dark:text-gray-500">
                          {{ t('teamQuota.board.modelBreakdown') }}
                        </span>
                        <span
                          v-for="mb in m.models.slice(0, 8)"
                          :key="mb.model"
                          class="inline-flex items-center gap-1.5 rounded-lg border border-gray-200/80 bg-white/95 px-2.5 py-1 font-mono text-[11px] text-gray-700 shadow-sm dark:border-dark-700 dark:bg-dark-800/90 dark:text-gray-200"
                        >
                          <span
                            class="h-1.5 w-1.5 rounded-full"
                            :class="mb.protected ? 'bg-emerald-500' : 'bg-primary-500'"
                          ></span>
                          <span class="font-medium">{{ mb.model }}</span>
                          <span class="text-gray-500 dark:text-gray-400">${{ mb.standard_cost.toFixed(2) }}</span>
                          <span v-if="mb.cost_per_million_tokens > 0" class="text-[10px] text-gray-400">
                            {{ formatCpm(mb.cost_per_million_tokens) }}/1M
                          </span>
                          <span
                            v-if="mb.protected"
                            class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-700 dark:text-emerald-300"
                          >
                            {{ t('teamQuota.board.protectedTag') }}
                          </span>
                          <span v-else-if="selectedWindow === 'reset'" class="font-semibold text-primary-600 dark:text-primary-400">
                            {{ formatPct(mb.estimated_pct) }}
                          </span>
                        </span>
                      </div>
                    </td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
        </div>

        <!-- Tab 2: 借调与赠送 -->
        <div v-else-if="activeTab === 'transfers'" class="space-y-6 p-6">
          <div class="rounded-2xl border border-gray-200/80 bg-gradient-to-br from-white to-gray-50/70 p-5 dark:border-dark-700/80 dark:from-dark-800/70 dark:to-dark-900/50">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2.5">
                <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-primary-500/15 text-primary-600 dark:bg-primary-400/15 dark:text-primary-400">
                  <Icon name="swap" size="sm" :stroke-width="2" />
                </div>
                <div>
                  <h3 class="text-base font-semibold text-gray-900 dark:text-white">
                    {{ t('teamQuota.transfers.createTitle') }}
                  </h3>
                  <p class="text-xs text-gray-500 dark:text-gray-400">
                    {{ t('teamQuota.transfers.maxAdvanceHint', { max: overview.max_borrow_advance_pct }) }}
                  </p>
                </div>
              </div>
            </div>

            <div class="mt-5 grid grid-cols-1 gap-5 md:grid-cols-2">
              <!-- 方向：卡片式单选 -->
              <div>
                <label class="mb-2 block text-xs font-semibold text-gray-700 dark:text-gray-300">方向</label>
                <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  <label
                    class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 text-xs transition"
                    :class="
                      transferForm.direction === 'send'
                        ? 'border-primary-500 bg-primary-50/70 ring-1 ring-primary-500/40 dark:border-primary-400 dark:bg-primary-950/30'
                        : 'border-gray-200 bg-white hover:border-gray-300 dark:border-dark-600 dark:bg-dark-800/70'
                    "
                  >
                    <input v-model="transferForm.direction" type="radio" value="send" class="mt-0.5 text-primary-600" />
                    <span class="font-medium leading-snug text-gray-800 dark:text-gray-200">
                      {{ t('teamQuota.transfers.directionSend') }}
                    </span>
                  </label>
                  <label
                    class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 text-xs transition"
                    :class="
                      transferForm.direction === 'request'
                        ? 'border-primary-500 bg-primary-50/70 ring-1 ring-primary-500/40 dark:border-primary-400 dark:bg-primary-950/30'
                        : 'border-gray-200 bg-white hover:border-gray-300 dark:border-dark-600 dark:bg-dark-800/70'
                    "
                  >
                    <input v-model="transferForm.direction" type="radio" value="request" class="mt-0.5 text-primary-600" />
                    <span class="font-medium leading-snug text-gray-800 dark:text-gray-200">
                      {{ t('teamQuota.transfers.directionRequest') }}
                    </span>
                  </label>
                </div>
              </div>

              <!-- 结算方式：卡片式单选 -->
              <div>
                <label class="mb-2 block text-xs font-semibold text-gray-700 dark:text-gray-300">
                  {{ t('teamQuota.transfers.kindLabel') }}
                </label>
                <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  <label
                    class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 text-xs transition"
                    :class="
                      transferForm.kind === 'loan'
                        ? 'border-primary-500 bg-primary-50/70 ring-1 ring-primary-500/40 dark:border-primary-400 dark:bg-primary-950/30'
                        : 'border-gray-200 bg-white hover:border-gray-300 dark:border-dark-600 dark:bg-dark-800/70'
                    "
                  >
                    <input v-model="transferForm.kind" type="radio" value="loan" class="mt-0.5 text-primary-600" />
                    <span class="font-medium leading-snug text-gray-800 dark:text-gray-200">
                      {{ t('teamQuota.transfers.kindLoan') }}
                    </span>
                  </label>
                  <label
                    class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 text-xs transition"
                    :class="
                      transferForm.kind === 'gift'
                        ? 'border-primary-500 bg-primary-50/70 ring-1 ring-primary-500/40 dark:border-primary-400 dark:bg-primary-950/30'
                        : 'border-gray-200 bg-white hover:border-gray-300 dark:border-dark-600 dark:bg-dark-800/70'
                    "
                  >
                    <input v-model="transferForm.kind" type="radio" value="gift" class="mt-0.5 text-primary-600" />
                    <span class="font-medium leading-snug text-gray-800 dark:text-gray-200">
                      {{ t('teamQuota.transfers.kindGift') }}
                    </span>
                  </label>
                </div>
              </div>

              <div>
                <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
                  {{ t('teamQuota.transfers.targetMember') }}
                </label>
                <select v-model.number="transferForm.target_user_id" class="input w-full" data-testid="transfer-target-select">
                  <option :value="0">{{ t('teamQuota.transfers.selectMember') }}</option>
                  <option v-for="m in otherActiveMembers" :key="m.user_id" :value="m.user_id">
                    {{ m.display_name }}（剩余 {{ formatPct(m.remaining_pct) }}）
                  </option>
                </select>
              </div>

              <div>
                <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
                  {{ t('teamQuota.transfers.amountLabel') }}
                </label>
                <input
                  v-model.number="transferForm.amount_pct"
                  type="number"
                  min="0.5"
                  max="100"
                  step="0.5"
                  class="input w-full font-mono"
                  data-testid="transfer-amount-input"
                />
              </div>

              <div class="md:col-span-2">
                <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
                  {{ t('teamQuota.transfers.noteLabel') }}
                </label>
                <input
                  v-model="transferForm.note"
                  type="text"
                  maxlength="200"
                  class="input w-full"
                  :placeholder="t('teamQuota.transfers.notePlaceholder')"
                />
              </div>
            </div>

            <div class="mt-5 flex justify-end">
              <button
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="creatingTransfer || transferForm.target_user_id <= 0 || transferForm.amount_pct <= 0"
                data-testid="submit-transfer-btn"
                @click="handleCreateTransfer"
              >
                <Icon name="arrowRight" size="xs" :stroke-width="2" />
                <span>
                  {{
                    creatingTransfer
                      ? t('common.submitting')
                      : transferForm.direction === 'send'
                        ? t('teamQuota.transfers.submitSend')
                        : t('teamQuota.transfers.submitRequest')
                  }}
                </span>
              </button>
            </div>
          </div>

          <!-- 本周期划转流水 -->
          <div>
            <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('teamQuota.transfers.historyTitle') }}
            </h3>
            <div
              v-if="overview.transfers.length === 0"
              class="mt-3 flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-gray-200 py-10 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400"
            >
              <Icon name="gift" size="lg" class="text-gray-300 dark:text-dark-600" />
              <span>{{ t('teamQuota.transfers.emptyHistory') }}</span>
            </div>
            <div v-else class="mt-3 divide-y divide-gray-100 rounded-2xl border border-gray-200/80 bg-white dark:divide-dark-800 dark:border-dark-700/80 dark:bg-dark-900/30">
              <div
                v-for="tr in overview.transfers"
                :key="tr.id"
                class="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 text-sm transition hover:bg-gray-50/70 dark:hover:bg-dark-800/50"
              >
                <div class="space-y-1">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="font-semibold text-gray-900 dark:text-white">{{ tr.from_label }}</span>
                    <Icon name="arrowRight" size="xs" class="text-gray-400" />
                    <span class="font-semibold text-gray-900 dark:text-white">{{ tr.to_label }}</span>
                    <span class="rounded-md bg-primary-500/15 px-2 py-0.5 font-mono text-xs font-bold text-primary-700 dark:text-primary-300">
                      {{ formatPct(tr.amount_pct) }}
                    </span>
                    <span class="rounded-full bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                      {{ tr.kind === 'loan' ? t('teamQuota.transfers.kindBadgeLoan') : t('teamQuota.transfers.kindBadgeGift') }}
                    </span>
                  </div>
                  <div class="text-xs text-gray-400 dark:text-gray-500">
                    {{ formatShanghaiTime(tr.created_at) }}
                    <span v-if="tr.note" class="ml-2 text-gray-500 dark:text-gray-400">· {{ tr.note }}</span>
                  </div>
                </div>
                <div class="flex items-center gap-2">
                  <span class="inline-flex rounded-full px-2.5 py-0.5 text-xs font-semibold" :class="transferStatusClass(tr.status)">
                    {{ transferStatusLabel(tr.status) }}
                  </span>
                  <button
                    v-if="tr.status === 'pending' && overview.me && tr.initiated_by === overview.me.user_id"
                    type="button"
                    class="btn btn-secondary btn-xs"
                    :disabled="respondingId === tr.id"
                    @click="handleRespondTransfer(tr.id, 'cancel')"
                  >
                    {{ t('teamQuota.transfers.cancelBtn') }}
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Tab 3: 消耗系数拟合 -->
        <div v-else-if="activeTab === 'fit'" class="space-y-5 p-6">
          <template v-if="overview.fit">
            <!-- 拟合核心摘要胶囊 -->
            <div class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-indigo-200/70 bg-gradient-to-r from-indigo-50/70 via-white to-primary-50/40 p-4 dark:border-indigo-800/40 dark:from-indigo-950/35 dark:via-dark-800/70 dark:to-primary-950/25">
              <div class="space-y-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="inline-flex items-center gap-1.5 rounded-full bg-indigo-500/15 px-3 py-0.5 text-xs font-bold text-indigo-700 dark:bg-indigo-400/20 dark:text-indigo-300">
                    <Icon name="beaker" size="xs" />
                    {{ t('teamQuota.fit.epochBadge', { epoch: overview.fit.epoch_id, label: overview.fit.epoch_label }) }}
                  </span>
                  <span
                    v-if="overview.fit.global_r2 != null"
                    class="inline-flex rounded-full px-3 py-0.5 font-mono text-xs font-bold"
                    :class="r2BadgeClass(overview.fit.global_r2)"
                  >
                    {{ t('teamQuota.fit.globalR2') }}: {{ overview.fit.global_r2.toFixed(4) }}
                  </span>
                </div>
                <p class="text-xs text-gray-500 dark:text-gray-400">
                  {{
                    t('teamQuota.fit.rollingInfo', {
                      used: overview.fit.used_cycles,
                      rolling: overview.fit.rolling_cycles,
                      intervals: overview.fit.interval_count
                    })
                  }}
                </p>
              </div>
              <div v-if="overview.fit.estimated_full_cycle_usd > 0" class="text-right">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.account.estCapacity') }}</div>
                <div class="font-mono text-xl font-extrabold text-emerald-600 dark:text-emerald-400">
                  ${{ overview.fit.estimated_full_cycle_usd.toFixed(0) }}
                </div>
              </div>
            </div>

            <!-- 保底模型漂移警告 -->
            <div
              v-if="overview.fit.protected_model_drift_warning"
              class="flex items-start gap-2.5 rounded-2xl border border-rose-300 bg-rose-50/90 p-4 text-xs text-rose-800 dark:border-rose-700/60 dark:bg-rose-950/35 dark:text-rose-200"
            >
              <Icon name="exclamationCircle" size="sm" class="shrink-0 text-rose-500" />
              <span>{{ overview.fit.protected_model_drift_warning }}</span>
            </div>

            <!-- 未标定新模型告警 -->
            <div
              v-if="overview.fit.uncalibrated_models.length > 0"
              class="rounded-2xl border border-amber-300/80 bg-amber-50/80 p-4 dark:border-amber-700/60 dark:bg-amber-950/30"
              data-testid="uncalibrated-models-alert"
            >
              <div class="flex items-center gap-2 text-sm font-semibold text-amber-900 dark:text-amber-200">
                <Icon name="exclamationTriangle" size="sm" class="text-amber-500" />
                <span>{{ t('teamQuota.fit.uncalibratedTitle') }}</span>
              </div>
              <p class="mt-1 text-xs text-amber-800/90 dark:text-amber-300/90">
                {{
                  t('teamQuota.fit.uncalibratedDesc', {
                    fallback: overview.fit.uncalibrated_models[0].fallback_pct_per_usd
                  })
                }}
              </p>
              <div class="mt-2.5 flex flex-wrap gap-2">
                <span
                  v-for="um in overview.fit.uncalibrated_models"
                  :key="um.model"
                  class="rounded-lg bg-amber-100 px-2.5 py-1 font-mono text-xs font-semibold text-amber-900 dark:bg-amber-900/50 dark:text-amber-200"
                >
                  {{ um.model }} (${{ um.cycle_spend_usd.toFixed(2) }})
                </span>
              </div>
            </div>

            <!-- 模型系数表 -->
            <div v-if="overview.fit.models.length > 0" class="overflow-x-auto rounded-2xl border border-gray-200/80 dark:border-dark-700/80">
              <table class="min-w-full divide-y divide-gray-200/80 text-sm dark:divide-dark-700/80">
                <thead class="bg-gray-50/90 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:bg-dark-900/70 dark:text-gray-400">
                  <tr>
                    <th class="px-4 py-3 text-left">{{ t('teamQuota.fit.modelCol') }}</th>
                    <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.effectiveCol') }}</th>
                    <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.usdPer1PctCol') }}</th>
                    <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.fittedCol') }}</th>
                    <th class="px-4 py-3 text-center">{{ t('teamQuota.fit.sourceCol') }}</th>
                    <th class="px-4 py-3 text-center">{{ t('teamQuota.fit.confidenceCol') }}</th>
                    <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.spendCol') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
                  <tr v-for="row in overview.fit.models" :key="row.model" class="hover:bg-gray-50/60 dark:hover:bg-dark-800/50">
                    <td class="px-4 py-3 font-mono text-xs font-semibold text-gray-900 dark:text-white">{{ row.model }}</td>
                    <td class="px-4 py-3 text-right font-mono text-xs font-semibold tabular-nums text-gray-900 dark:text-gray-200">
                      {{ row.protected ? '0' : row.pct_per_usd.toFixed(4) }}
                    </td>
                    <td class="px-4 py-3 text-right font-mono text-xs tabular-nums text-gray-700 dark:text-gray-300">
                      {{ row.protected || row.usd_per_1pct <= 0 ? '∞' : `$${row.usd_per_1pct.toFixed(2)}` }}
                    </td>
                    <td class="px-4 py-3 text-right font-mono text-xs tabular-nums text-gray-500 dark:text-gray-400">
                      {{ row.fitted_pct_per_usd > 0 ? row.fitted_pct_per_usd.toFixed(4) : '—' }}
                    </td>
                    <td class="px-4 py-3 text-center">
                      <span class="rounded-full bg-gray-100 px-2.5 py-0.5 text-xs font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-300">
                        {{ fitSourceLabel(row.effective_source) }}
                      </span>
                    </td>
                    <td class="px-4 py-3 text-center">
                      <span class="rounded-full px-2.5 py-0.5 text-xs font-semibold" :class="confidenceClass(row.confidence)">
                        {{ fitConfidenceLabel(row.confidence) }}
                      </span>
                    </td>
                    <td class="px-4 py-3 text-right font-mono text-xs font-medium tabular-nums text-gray-700 dark:text-gray-300">
                      ${{ row.total_spend_usd.toFixed(2) }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>

            <!-- 周期历史表 -->
            <div>
              <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('teamQuota.fit.cyclesTitle') }}</h3>
              <div
                v-if="overview.fit.cycles.length === 0"
                class="mt-3 rounded-2xl border border-dashed border-gray-200 py-8 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400"
              >
                {{ t('teamQuota.fit.emptyFit') }}
              </div>
              <div v-else class="mt-3 overflow-x-auto rounded-2xl border border-gray-200/80 dark:border-dark-700/80">
                <table class="min-w-full divide-y divide-gray-200/80 text-xs dark:divide-dark-700/80">
                  <thead class="bg-gray-50/90 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:bg-dark-900/70 dark:text-gray-400">
                    <tr>
                      <th class="px-4 py-3 text-left">{{ t('teamQuota.fit.cycleCol') }}</th>
                      <th class="px-4 py-3 text-left">{{ t('teamQuota.fit.rangeCol') }}</th>
                      <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.cycleSpendCol') }}</th>
                      <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.estFullCol') }}</th>
                      <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.r2Col') }}</th>
                      <th class="px-4 py-3 text-right">{{ t('teamQuota.fit.samplesCol') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
                    <tr v-for="cy in overview.fit.cycles" :key="cy.cycle_key" class="hover:bg-gray-50/60 dark:hover:bg-dark-800/50">
                      <td class="px-4 py-3 font-mono text-gray-900 dark:text-white">
                        {{ cy.cycle_key }}
                        <span
                          v-if="cy.used_in_fit"
                          class="ml-1.5 rounded-full bg-indigo-100 px-2 py-0.5 text-[10px] font-semibold text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300"
                        >
                          {{ t('teamQuota.fit.inFitTag') }}
                        </span>
                      </td>
                      <td class="px-4 py-3 tabular-nums text-gray-700 dark:text-gray-300">
                        {{ formatPct(cy.start_pct) }} → {{ formatPct(cy.end_pct) }}
                      </td>
                      <td class="px-4 py-3 text-right font-mono font-medium tabular-nums text-gray-900 dark:text-gray-200">
                        ${{ cy.total_spend_usd.toFixed(2) }}
                      </td>
                      <td class="px-4 py-3 text-right font-mono font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
                        {{ cy.est_full_cycle_usd > 0 ? `$${cy.est_full_cycle_usd.toFixed(0)}` : '—' }}
                      </td>
                      <td class="px-4 py-3 text-right font-mono tabular-nums text-gray-700 dark:text-gray-300">
                        {{ cy.r2 != null ? cy.r2.toFixed(4) : '—' }}
                      </td>
                      <td class="px-4 py-3 text-right tabular-nums text-gray-500 dark:text-gray-400">
                        {{ cy.sample_count }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </template>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import TeamQuotaTrendChart from '@/components/teamQuota/TeamQuotaTrendChart.vue'
import { teamQuotaAPI } from '@/api'
import type {
  TeamQuotaCredits,
  TeamQuotaMode,
  TeamQuotaOverviewResponse,
  TeamQuotaTransferKind,
  TeamQuotaTransferStatus,
  TeamQuotaUsageSummary,
  TeamQuotaUsageWindow,
  TeamQuotaUsageWindowResponse,
  TeamQuotaWindowUserRow
} from '@/api/teamQuota'
import { useAppStore } from '@/stores'

const { t } = useI18n()
const appStore = useAppStore()

// 与趋势图共享的成员色板，保证头像与柱状条颜色一一对应
const MEMBER_PALETTE = [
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

const RING_CIRCUMFERENCE = 2 * Math.PI * 48

const loading = ref(false)
const usageLoading = ref(false)
const refreshing = ref(false)
const wishing = ref(false)
const savingSharePref = ref(false)
const creatingTransfer = ref(false)
const respondingId = ref<number | null>(null)

const overview = ref<TeamQuotaOverviewResponse | null>(null)
const usageWindow = ref<TeamQuotaUsageWindowResponse | null>(null)
const activeTab = ref<'board' | 'transfers' | 'fit'>('board')
const selectedWindow = ref<TeamQuotaUsageWindow>('reset')
const showExcluded = ref(false)
const autoRefresh = ref(false)
let autoRefreshTimer: ReturnType<typeof setInterval> | null = null

const sharePrefForm = ref({
  share_idle_enabled: false,
  reserve_pct: 5
})

const transferForm = ref<{
  direction: 'send' | 'request'
  target_user_id: number
  amount_pct: number
  kind: TeamQuotaTransferKind
  note: string
}>({
  direction: 'send',
  target_user_id: 0,
  amount_pct: 5,
  kind: 'loan',
  note: ''
})

const tabs = computed(() => {
  const pendingCount = overview.value?.pending_incoming.length ?? 0
  const uncalibratedCount = overview.value?.fit?.uncalibrated_models.length ?? 0
  return [
    { key: 'board' as const, icon: 'chartBar' as const, label: t('teamQuota.tabs.board'), badge: 0 },
    { key: 'transfers' as const, icon: 'swap' as const, label: t('teamQuota.tabs.transfers'), badge: pendingCount },
    { key: 'fit' as const, icon: 'beaker' as const, label: t('teamQuota.tabs.fit'), badge: uncalibratedCount }
  ]
})

const usageWindows = computed(() => [
  { key: 'reset' as TeamQuotaUsageWindow, label: t('teamQuota.board.windowReset') },
  { key: '1d' as TeamQuotaUsageWindow, label: t('teamQuota.board.window1d') },
  { key: '24h' as TeamQuotaUsageWindow, label: t('teamQuota.board.window24h') },
  { key: '7d' as TeamQuotaUsageWindow, label: t('teamQuota.board.window7d') },
  { key: '30d' as TeamQuotaUsageWindow, label: t('teamQuota.board.window30d') }
])

const remaining7dPct = computed(() => {
  const acc = overview.value?.account
  if (!acc) return 0
  if (typeof acc.remaining_7d_percent === 'number' && Number.isFinite(acc.remaining_7d_percent)) {
    return clampPct(acc.remaining_7d_percent)
  }
  return clampPct(100 - acc.used_7d_percent)
})

const ringDashOffset = computed(() => RING_CIRCUMFERENCE * (1 - remaining7dPct.value / 100))

const ringGradientStops = computed(() => {
  const rem = remaining7dPct.value
  if (rem <= 15) return { start: '#f43f5e', end: '#f97316' }
  if (rem <= 40) return { start: '#f59e0b', end: '#eab308' }
  return { start: '#14b8a6', end: '#10b981' }
})

const remaining5hPct = computed(() => {
  const acc = overview.value?.account
  if (!acc) return 0
  if (typeof acc.remaining_5h_percent === 'number' && Number.isFinite(acc.remaining_5h_percent)) {
    return clampPct(acc.remaining_5h_percent)
  }
  return clampPct(100 - acc.used_5h_percent)
})

const resetCreditItems = computed(() => {
  const credits = overview.value?.account?.reset_credits?.credits ?? []
  const nowMs = Date.now()
  return credits
    .filter((c) => Boolean(c.expires_at))
    .map((c) => {
      const iso = c.expires_at as string
      const d = new Date(iso)
      const daysLeft = Number.isNaN(d.getTime())
        ? null
        : Math.max(0, Math.ceil((d.getTime() - nowMs) / 86_400_000))
      return {
        expiresAt: iso,
        formatted: formatShanghaiTime(iso, true),
        daysLeft,
        expiringSoon: daysLeft !== null && daysLeft <= 7
      }
    })
})

const resetWishCount = computed(() => overview.value?.reset_wish?.count ?? 0)
const myWished = computed(() => overview.value?.reset_wish?.my_wished ?? false)

const excludedHiddenCount = computed(() => {
  if (usageWindow.value) return usageWindow.value.excluded_hidden_count ?? 0
  return overview.value?.excluded_hidden_count ?? 0
})

const displayedUsers = computed<TeamQuotaWindowUserRow[]>(() => {
  if (usageWindow.value) {
    return usageWindow.value.users
  }
  const members = overview.value?.members ?? []
  return members.map((m) => ({
    user_id: m.user_id,
    display_name: m.display_name,
    email: m.email,
    role: m.role,
    is_me: m.is_me,
    excluded: m.excluded,
    requests: m.cycle_requests,
    tokens: m.cycle_tokens,
    standard_cost: m.cycle_total_cost,
    actual_cost: m.cycle_total_cost,
    cost_per_million_tokens: m.cycle_tokens > 0 ? (m.cycle_total_cost / m.cycle_tokens) * 1_000_000 : 0,
    base_share_pct: m.base_share_pct,
    net_transfer_pct: m.net_transfer_pct,
    loan_carryover_pct: m.loan_carryover_pct,
    effective_limit_pct: m.effective_limit_pct,
    cycle_used_pct: m.cycle_used_pct,
    share_idle_enabled: m.share_idle_enabled,
    is_over_cap: m.is_over_cap,
    is_restricted_now: m.is_restricted_now,
    models: m.models.map((mb) => ({
      model: mb.model,
      requests: mb.requests,
      tokens: mb.tokens,
      standard_cost: mb.total_cost,
      actual_cost: mb.total_cost,
      cost_per_million_tokens: mb.tokens > 0 ? (mb.total_cost / mb.tokens) * 1_000_000 : 0,
      estimated_pct: mb.estimated_pct,
      protected: mb.protected
    }))
  }))
})

// 按成员顺序生成稳定色板映射，供趋势图与排行榜头像共用
const memberColorMap = computed<Record<number, string>>(() => {
  const map: Record<number, string> = {}
  const orderedIds: number[] = []
  for (const ser of usageWindow.value?.trend?.series ?? []) {
    if (!orderedIds.includes(ser.user_id)) orderedIds.push(ser.user_id)
  }
  for (const u of displayedUsers.value) {
    if (!orderedIds.includes(u.user_id)) orderedIds.push(u.user_id)
  }
  orderedIds.forEach((uid, idx) => {
    map[uid] = MEMBER_PALETTE[idx % MEMBER_PALETTE.length]
  })
  return map
})

const displayedSummary = computed<TeamQuotaUsageSummary>(() => {
  if (usageWindow.value) {
    return usageWindow.value.summary
  }
  const users = displayedUsers.value
  let activeUsers = 0
  let requests = 0
  let tokens = 0
  let standardCost = 0
  for (const u of users) {
    if (u.requests > 0) activeUsers++
    requests += u.requests
    tokens += u.tokens
    standardCost += u.standard_cost
  }
  return {
    active_users: activeUsers,
    total_users: users.length,
    requests,
    tokens,
    standard_cost: standardCost,
    actual_cost: standardCost,
    cost_per_million_tokens: tokens > 0 ? (standardCost / tokens) * 1_000_000 : 0
  }
})

const otherActiveMembers = computed(() => {
  if (!overview.value) return []
  return overview.value.members.filter((m) => !m.is_me && !m.excluded)
})

const modeDescription = computed(() => {
  if (!overview.value) return t('teamQuota.description')
  if (overview.value.mode === 'tail_guard') {
    return t('teamQuota.modes.tailGuardDesc', { threshold: overview.value.tail_guard_threshold_pct })
  }
  if (overview.value.mode === 'equal') {
    return t('teamQuota.modes.equalDesc')
  }
  return t('teamQuota.modes.observeDesc')
})

function memberColor(userId: number): string {
  return memberColorMap.value[userId] || MEMBER_PALETTE[Math.abs(userId) % MEMBER_PALETTE.length]
}

function memberInitial(name?: string): string {
  const s = (name || '?').trim()
  return s ? s.slice(0, 1).toUpperCase() : '?'
}

function rankBadgeClass(idx: number): string {
  if (idx === 0) return 'bg-amber-100 text-amber-700 ring-1 ring-amber-300/80 dark:bg-amber-900/50 dark:text-amber-300 dark:ring-amber-600/50'
  if (idx === 1) return 'bg-slate-200/80 text-slate-700 ring-1 ring-slate-300/80 dark:bg-slate-700 dark:text-slate-200 dark:ring-slate-500/50'
  if (idx === 2) return 'bg-orange-100 text-orange-700 ring-1 ring-orange-300/70 dark:bg-orange-950/60 dark:text-orange-300 dark:ring-orange-700/50'
  return 'bg-gray-100 text-gray-500 dark:bg-dark-800 dark:text-gray-400'
}

function syncFormsFromOverview(data: TeamQuotaOverviewResponse) {
  if (data.me) {
    sharePrefForm.value.share_idle_enabled = data.me.share_idle_enabled
    sharePrefForm.value.reserve_pct = data.me.reserve_pct
  }
}

async function loadOverview() {
  loading.value = true
  try {
    const data = await teamQuotaAPI.getOverview(showExcluded.value)
    overview.value = data
    syncFormsFromOverview(data)
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    loading.value = false
  }
}

async function loadUsageWindow() {
  usageLoading.value = true
  try {
    usageWindow.value = await teamQuotaAPI.getUsageWindow(selectedWindow.value, showExcluded.value)
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    usageLoading.value = false
  }
}

async function selectUsageWindow(win: TeamQuotaUsageWindow) {
  if (selectedWindow.value === win && usageWindow.value?.window === win) return
  selectedWindow.value = win
  await loadUsageWindow()
}

async function handleToggleExcluded() {
  await Promise.all([loadOverview(), loadUsageWindow()])
}

async function handleRefresh() {
  refreshing.value = true
  try {
    const data = await teamQuotaAPI.refresh()
    if (showExcluded.value && data.is_admin) {
      await loadOverview()
    } else {
      overview.value = data
      syncFormsFromOverview(data)
    }
    await loadUsageWindow()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    refreshing.value = false
  }
}

async function handleResetWish() {
  wishing.value = true
  try {
    const state = await teamQuotaAPI.recordResetWish()
    if (overview.value) {
      overview.value = { ...overview.value, reset_wish: state }
    }
    appStore.showSuccess(t('teamQuota.account.wishSuccess', { count: state.count }))
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    wishing.value = false
  }
}

async function handleSaveSharePref() {
  savingSharePref.value = true
  try {
    await teamQuotaAPI.updateSharePreference({
      share_idle_enabled: sharePrefForm.value.share_idle_enabled,
      reserve_pct: Number(sharePrefForm.value.reserve_pct) || 0
    })
    appStore.showSuccess(t('teamQuota.me.sharePrefSaved'))
    await Promise.all([loadOverview(), loadUsageWindow()])
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    savingSharePref.value = false
  }
}

async function handleCreateTransfer() {
  creatingTransfer.value = true
  try {
    await teamQuotaAPI.createTransfer({
      direction: transferForm.value.direction,
      target_user_id: transferForm.value.target_user_id,
      amount_pct: Number(transferForm.value.amount_pct),
      kind: transferForm.value.kind,
      note: transferForm.value.note.trim()
    })
    appStore.showSuccess(t('teamQuota.transfers.createdSuccess'))
    transferForm.value.note = ''
    await Promise.all([loadOverview(), loadUsageWindow()])
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    creatingTransfer.value = false
  }
}

async function handleRespondTransfer(id: number, action: 'accept' | 'reject' | 'cancel') {
  respondingId.value = id
  try {
    await teamQuotaAPI.respondTransfer(id, { action })
    appStore.showSuccess(t('teamQuota.transfers.respondedSuccess'))
    await Promise.all([loadOverview(), loadUsageWindow()])
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    respondingId.value = null
  }
}

watch(autoRefresh, (enabled) => {
  if (autoRefreshTimer) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
  if (enabled) {
    autoRefreshTimer = setInterval(() => {
      if (!loading.value && !refreshing.value) {
        void Promise.all([loadOverview(), loadUsageWindow()])
      }
    }, 60_000)
  }
})

function clampPct(v: number): number {
  return Math.max(0, Math.min(100, Number.isFinite(v) ? v : 0))
}

function formatPct(v: number): string {
  return `${(Number.isFinite(v) ? v : 0).toFixed(1)}%`
}

function formatSignedPct(v: number): string {
  const n = Number.isFinite(v) ? v : 0
  if (Math.abs(n) < 0.05) return '0.0%'
  return `${n > 0 ? '+' : ''}${n.toFixed(1)}%`
}

function formatInt(v: number): string {
  return (v || 0).toLocaleString('en-US')
}

function formatTokens(v: number): string {
  const n = v || 0
  if (n >= 1_000_000_000) return `${(n / 1_000_000_000).toFixed(2)}B`
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return String(n)
}

function formatCpm(v: number): string {
  if (!Number.isFinite(v) || v <= 0) return '—'
  return `$${v.toFixed(2)}`
}

function formatCreditBalance(credits?: TeamQuotaCredits | null): string {
  if (!credits) return '—'
  if (credits.unlimited) return t('teamQuota.account.creditsUnlimited')
  if (!credits.balance) return '0'
  const n = Number(credits.balance)
  if (!Number.isFinite(n)) return credits.balance
  return n.toLocaleString('en-US', { maximumFractionDigits: 2 })
}

function formatDuration(sec: number): string {
  const s = Math.max(0, Math.floor(sec || 0))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return `${d}d ${h}h`
  if (h > 0) return `${h}h ${m}m`
  return `${m}m`
}

function formatShanghaiTime(iso?: string | null, withYear = false): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    ...(withYear ? { year: 'numeric' } : {}),
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false
  }).format(d)
}

function memberBarWidth(m: { effective_limit_pct: number; cycle_used_pct: number }): number {
  if (m.effective_limit_pct <= 0) return clampPct(m.cycle_used_pct)
  return clampPct((m.cycle_used_pct / m.effective_limit_pct) * 100)
}

function modeBadgeClass(mode: TeamQuotaMode): string {
  if (mode === 'equal') return 'bg-indigo-100 text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300'
  if (mode === 'tail_guard') return 'bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300'
  return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300'
}

function percentTextClass(pct: number): string {
  if (pct >= 85) return 'text-rose-600 dark:text-rose-400'
  if (pct >= 60) return 'text-amber-600 dark:text-amber-400'
  return 'text-emerald-600 dark:text-emerald-400'
}

function remainingTextClass(rem: number): string {
  if (rem <= 15) return 'text-rose-600 dark:text-rose-400'
  if (rem <= 40) return 'text-amber-600 dark:text-amber-400'
  return 'text-primary-600 dark:text-primary-400'
}

function percentBarClass(pct: number): string {
  if (pct >= 85) return 'bg-gradient-to-r from-rose-500 to-orange-500'
  if (pct >= 60) return 'bg-gradient-to-r from-amber-500 to-yellow-500'
  return 'bg-gradient-to-r from-primary-500 to-emerald-500'
}

function signedClass(v: number): string {
  if (v > 0.05) return 'text-emerald-600 dark:text-emerald-400'
  if (v < -0.05) return 'text-rose-600 dark:text-rose-400'
  return 'text-gray-500 dark:text-gray-400'
}

function transferStatusClass(status: TeamQuotaTransferStatus): string {
  switch (status) {
    case 'accepted':
      return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300'
    case 'pending':
      return 'bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300'
    case 'rejected':
      return 'bg-rose-100 text-rose-700 dark:bg-rose-900/40 dark:text-rose-300'
    default:
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-400'
  }
}

function transferStatusLabel(status: TeamQuotaTransferStatus): string {
  switch (status) {
    case 'accepted':
      return t('teamQuota.transfers.statusAccepted')
    case 'pending':
      return t('teamQuota.transfers.statusPending')
    case 'rejected':
      return t('teamQuota.transfers.statusRejected')
    default:
      return t('teamQuota.transfers.statusCancelled')
  }
}

function fitSourceLabel(src: string): string {
  switch (src) {
    case 'override':
      return t('teamQuota.fit.sourceOverride')
    case 'fitted':
      return t('teamQuota.fit.sourceFitted')
    case 'protected':
      return t('teamQuota.fit.sourceProtected')
    default:
      return t('teamQuota.fit.sourceFallback')
  }
}

function fitConfidenceLabel(conf: string): string {
  switch (conf) {
    case 'high':
      return t('teamQuota.fit.confHigh')
    case 'medium':
      return t('teamQuota.fit.confMedium')
    case 'protected':
      return t('teamQuota.fit.confProtected')
    default:
      return t('teamQuota.fit.confLow')
  }
}

function r2BadgeClass(r2: number): string {
  if (r2 >= 0.8) return 'bg-emerald-500/15 text-emerald-700 dark:bg-emerald-400/20 dark:text-emerald-300'
  if (r2 >= 0.5) return 'bg-amber-500/15 text-amber-700 dark:bg-amber-400/20 dark:text-amber-300'
  return 'bg-rose-500/15 text-rose-700 dark:bg-rose-400/20 dark:text-rose-300'
}

function confidenceClass(conf: string): string {
  switch (conf) {
    case 'high':
      return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300'
    case 'medium':
      return 'bg-sky-100 text-sky-700 dark:bg-sky-900/40 dark:text-sky-300'
    case 'protected':
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
    default:
      return 'bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300'
  }
}

onMounted(() => {
  void Promise.all([loadOverview(), loadUsageWindow()])
})

onUnmounted(() => {
  if (autoRefreshTimer) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
})
</script>
