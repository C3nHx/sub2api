<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- 未启用提示 -->
      <div
        v-if="!loading && overview && !overview.enabled && !overview.is_admin"
        class="rounded-xl border border-amber-300 bg-amber-50 p-5 dark:border-amber-700/60 dark:bg-amber-950/30"
        data-testid="team-quota-disabled"
      >
        <h2 class="text-base font-semibold text-amber-900 dark:text-amber-200">
          {{ t('teamQuota.disabledTitle') }}
        </h2>
        <p class="mt-1 text-sm text-amber-800/90 dark:text-amber-300/90">
          {{ t('teamQuota.disabledDesc') }}
        </p>
      </div>

      <!-- 顶部主账号 01 额度概览（7d 总池 + 5h/附加积分 + 可用重置卡 & 祈愿重置） -->
      <div class="card p-6">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="space-y-1.5">
            <div class="flex flex-wrap items-center gap-2.5">
              <h1 class="text-xl font-bold text-gray-900 dark:text-white">
                {{ t('teamQuota.title') }}
              </h1>
              <span
                v-if="overview"
                class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium"
                :class="modeBadgeClass(overview.mode)"
                data-testid="team-quota-mode-badge"
              >
                {{ t(`teamQuota.modes.${overview.mode}`) }}
              </span>
              <span
                v-if="overview?.tail_guard_active"
                class="inline-flex items-center rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-medium text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
              >
                {{ t('teamQuota.account.tailGuardActiveBadge') }}
              </span>
              <span
                v-if="overview?.account?.plan_type"
                class="inline-flex items-center rounded bg-gray-100 px-2 py-0.5 text-xs font-medium uppercase text-gray-700 dark:bg-dark-700 dark:text-gray-300"
              >
                {{ overview.account.plan_type }}
              </span>
            </div>
            <p class="text-sm text-gray-500 dark:text-gray-400">
              {{ modeDescription }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-2.5">
            <label
              class="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-600 hover:bg-gray-50 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700/60"
            >
              <input
                v-model="autoRefresh"
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                data-testid="auto-refresh-toggle"
              />
              <span>{{ t('teamQuota.autoRefresh') }}</span>
            </label>
            <router-link
              v-if="overview?.is_admin"
              to="/admin/team-quota"
              class="btn btn-secondary btn-sm"
            >
              {{ t('common.settings') }}
            </router-link>
            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="refreshing || loading"
              data-testid="team-quota-refresh-btn"
              @click="handleRefresh"
            >
              {{ refreshing ? t('teamQuota.refreshing') : t('teamQuota.refreshButton') }}
            </button>
          </div>
        </div>

        <!-- 主账号额度三联卡 -->
        <div v-if="overview?.account" class="mt-5 space-y-4">
          <div
            v-if="!overview.account.window_7d_valid"
            class="rounded-lg border border-amber-300 bg-amber-50 px-4 py-2.5 text-xs text-amber-800 dark:border-amber-700/60 dark:bg-amber-950/30 dark:text-amber-200"
          >
            {{ t('teamQuota.account.windowInvalidWarning') }}
          </div>

          <div class="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <!-- 卡 1：7d 长周期总池 -->
            <div class="flex flex-col justify-between rounded-xl border border-gray-200/80 bg-gray-50/70 p-4 dark:border-dark-700 dark:bg-dark-900/40">
              <div>
                <div class="flex items-center justify-between gap-2">
                  <div class="min-w-0">
                    <div class="truncate text-sm font-semibold text-gray-900 dark:text-white">
                      {{ overview.account.name }}
                    </div>
                    <div class="text-xs text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.account.weeklyTitle') }}
                    </div>
                  </div>
                  <div class="text-right">
                    <div class="text-[11px] text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.account.remainingPct') }}
                    </div>
                    <div
                      class="text-2xl font-bold leading-tight tabular-nums"
                      :class="remainingTextClass(remaining7dPct)"
                      data-testid="team-quota-7d-remaining"
                    >
                      {{ formatPct(remaining7dPct) }}
                    </div>
                  </div>
                </div>

                <div class="mt-3 h-2.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                  <div
                    class="h-full rounded-full transition-all duration-500"
                    :class="percentBarClass(overview.account.used_7d_percent)"
                    :style="{ width: `${clampPct(overview.account.used_7d_percent)}%` }"
                  ></div>
                </div>

                <div class="mt-2 flex items-center justify-between text-xs">
                  <span class="text-gray-500 dark:text-gray-400">
                    {{ t('teamQuota.account.usedPct') }}
                    <strong
                      class="ml-1 font-semibold tabular-nums"
                      :class="percentTextClass(overview.account.used_7d_percent)"
                      data-testid="team-quota-7d-percent"
                    >
                      {{ formatPct(overview.account.used_7d_percent) }}
                    </strong>
                  </span>
                  <span v-if="overview.fit && overview.fit.estimated_full_cycle_usd > 0" class="text-gray-500 dark:text-gray-400">
                    {{ t('teamQuota.account.estCapacity') }}
                    <strong class="ml-0.5 font-semibold text-emerald-600 dark:text-emerald-400">
                      ${{ overview.fit.estimated_full_cycle_usd.toFixed(0) }}
                    </strong>
                  </span>
                </div>
              </div>

              <div class="mt-3 space-y-1 border-t border-gray-200/70 pt-2.5 text-xs text-gray-600 dark:border-dark-700 dark:text-gray-400">
                <div v-if="overview.account.reset_7d_at" class="flex items-center justify-between gap-2">
                  <span>{{ t('teamQuota.account.resetAt') }}</span>
                  <strong class="font-medium tabular-nums text-gray-900 dark:text-gray-200">
                    {{ formatShanghaiTime(overview.account.reset_7d_at) }}
                    <span v-if="overview.account.remaining_7d_seconds > 0" class="ml-1 text-primary-600 dark:text-primary-400">
                      ({{ formatDuration(overview.account.remaining_7d_seconds) }})
                    </span>
                  </strong>
                </div>
                <div v-if="overview.account.updated_at" class="flex items-center justify-between gap-2">
                  <span>{{ t('teamQuota.account.updatedAt') }}</span>
                  <span class="tabular-nums">{{ formatShanghaiTime(overview.account.updated_at) }}</span>
                </div>
              </div>
            </div>

            <!-- 卡 2：5h 短窗 & 附加积分余额 -->
            <div class="flex flex-col justify-between rounded-xl border border-gray-200/80 bg-gray-50/70 p-4 dark:border-dark-700 dark:bg-dark-900/40">
              <div>
                <div class="flex items-center justify-between gap-2">
                  <span class="text-sm font-semibold text-gray-900 dark:text-white">
                    {{ t('teamQuota.account.fiveHourTitle') }}
                  </span>
                  <span
                    v-if="overview.account.five_hour_active"
                    class="text-lg font-bold tabular-nums"
                    :class="remainingTextClass(remaining5hPct)"
                  >
                    {{ t('teamQuota.account.remainingPct') }} {{ formatPct(remaining5hPct) }}
                  </span>
                </div>

                <template v-if="overview.account.five_hour_active">
                  <div class="mt-3 h-2.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                    <div
                      class="h-full rounded-full bg-sky-500 transition-all duration-300"
                      :style="{ width: `${clampPct(overview.account.used_5h_percent)}%` }"
                    ></div>
                  </div>
                  <div class="mt-2 flex items-center justify-between text-xs text-gray-500 dark:text-gray-400">
                    <span>{{ t('teamQuota.account.usedPct') }} {{ formatPct(overview.account.used_5h_percent) }}</span>
                    <span v-if="overview.account.reset_5h_at">
                      {{ formatShanghaiTime(overview.account.reset_5h_at) }}
                    </span>
                  </div>
                </template>
                <div
                  v-else
                  class="mt-3 rounded-lg border border-dashed border-gray-200/90 bg-white/60 px-3 py-3 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-800/40 dark:text-gray-400"
                >
                  {{ t('teamQuota.account.fiveHourInactive') }}
                </div>
              </div>

              <!-- 附加积分余额 -->
              <div class="mt-3 border-t border-gray-200/70 pt-2.5 dark:border-dark-700">
                <div class="flex items-baseline justify-between gap-2">
                  <span class="text-xs text-gray-500 dark:text-gray-400">
                    {{ t('teamQuota.account.creditsBalance') }}
                  </span>
                  <span
                    class="font-mono text-sm font-semibold tabular-nums text-gray-900 dark:text-white"
                    data-testid="team-quota-credits-balance"
                  >
                    {{ formatCreditBalance(overview.account.credits) }}
                  </span>
                </div>
              </div>
            </div>

            <!-- 卡 3：可用重置卡 & 祈愿重置 -->
            <div
              class="flex flex-col justify-between rounded-xl border border-indigo-200/80 bg-indigo-50/40 p-4 dark:border-indigo-900/50 dark:bg-indigo-950/20"
              data-testid="reset-credits-card"
            >
              <div>
                <div class="flex items-start justify-between gap-2">
                  <span class="text-sm font-semibold text-gray-900 dark:text-white">
                    {{ t('teamQuota.account.resetCreditsTitle') }}
                  </span>
                  <div class="flex items-baseline gap-1">
                    <span
                      class="text-2xl font-bold leading-tight tabular-nums text-indigo-600 dark:text-indigo-400"
                      data-testid="reset-credits-count"
                    >
                      {{ overview.account.reset_credits != null ? overview.account.reset_credits.available_count : '—' }}
                    </span>
                    <span class="text-xs text-gray-500 dark:text-gray-400">
                      {{ t('teamQuota.account.resetCreditsUnit') }}
                    </span>
                  </div>
                </div>

                <!-- 每张卡到期时间列表 -->
                <div v-if="resetCreditItems.length > 0" class="mt-2.5 max-h-24 space-y-1.5 overflow-y-auto pr-1">
                  <div
                    v-for="(item, idx) in resetCreditItems"
                    :key="`${item.expiresAt}-${idx}`"
                    class="flex items-center justify-between gap-2 rounded-md bg-white/80 px-2.5 py-1 text-[11px] dark:bg-dark-800/70"
                    :data-testid="`reset-credit-item-${idx}`"
                  >
                    <span class="tabular-nums text-gray-700 dark:text-gray-300">
                      {{ t('teamQuota.account.resetCreditExpiry', { time: item.formatted }) }}
                    </span>
                    <span
                      v-if="item.daysLeft !== null"
                      class="shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium"
                      :class="
                        item.expiringSoon
                          ? 'bg-amber-100 text-amber-800 dark:bg-amber-900/50 dark:text-amber-300'
                          : 'bg-indigo-100/80 text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300'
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
                  class="mt-2.5 text-xs text-gray-500 dark:text-gray-400"
                >
                  {{
                    overview.account.reset_credits == null
                      ? t('teamQuota.account.resetCreditsUnknown')
                      : t('teamQuota.account.resetCreditsEmpty')
                  }}
                </div>
              </div>

              <!-- 祈愿重置计数条（不消耗重置卡） -->
              <div class="mt-3 border-t border-indigo-200/60 pt-2.5 dark:border-indigo-900/40">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <span
                    class="text-xs font-medium text-indigo-800 dark:text-indigo-300"
                    data-testid="reset-wish-count"
                  >
                    {{ t('teamQuota.account.wishCountLabel', { count: resetWishCount }) }}
                  </span>
                  <button
                    type="button"
                    class="btn btn-secondary btn-xs border-indigo-300 text-indigo-700 hover:bg-indigo-100/70 dark:border-indigo-700 dark:text-indigo-300 dark:hover:bg-indigo-900/40"
                    :disabled="wishing"
                    data-testid="reset-wish-btn"
                    @click="handleResetWish"
                  >
                    ✨ {{ myWished ? t('teamQuota.account.wishButtonWished') : t('teamQuota.account.wishButton') }}
                  </button>
                </div>
                <p class="mt-1 text-[11px] leading-snug text-gray-500 dark:text-gray-400">
                  {{ t('teamQuota.account.wishHint') }}
                </p>
              </div>
            </div>
          </div>

          <!-- 保底模型提示条 -->
          <div
            v-if="overview.protected_model_patterns.length > 0"
            class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400"
          >
            <span>{{ t('teamQuota.account.protectedModelsLabel') }}：</span>
            <span
              v-for="pat in overview.protected_model_patterns"
              :key="pat"
              class="rounded-md bg-emerald-50 px-2 py-0.5 font-mono text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
            >
              {{ pat }}
            </span>
          </div>
        </div>

        <div
          v-else-if="!loading"
          class="mt-5 rounded-xl border border-dashed border-gray-300 p-6 text-center dark:border-dark-600"
        >
          <p class="font-medium text-gray-800 dark:text-gray-200">{{ t('teamQuota.noAccountTitle') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('teamQuota.noAccountDesc') }}</p>
        </div>
      </div>

      <!-- 我的额度 + 闲置共享池（排除账号不展示 0% 个人分额卡） -->
      <div v-if="overview?.me && !overview.me.excluded" class="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <!-- 我的配额卡片 -->
        <div class="card p-5 lg:col-span-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('teamQuota.me.title') }}
            </h2>
            <span
              v-if="overview.me.is_restricted_now"
              class="inline-flex rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-medium text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
            >
              {{ t('teamQuota.me.restrictedBadge') }}
            </span>
          </div>

          <div class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.baseShare') }}</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-gray-900 dark:text-white">
                {{ formatPct(overview.me.base_share_pct) }}
              </div>
            </div>
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.transfers') }}</div>
              <div
                class="mt-1 text-base font-semibold tabular-nums"
                :class="signedClass(overview.me.net_transfer_pct)"
              >
                {{ formatSignedPct(overview.me.net_transfer_pct) }}
              </div>
            </div>
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.carryover') }}</div>
              <div
                class="mt-1 text-base font-semibold tabular-nums"
                :class="signedClass(overview.me.loan_carryover_pct)"
              >
                {{ formatSignedPct(overview.me.loan_carryover_pct) }}
              </div>
            </div>
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.effectiveLimit') }}</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-primary-600 dark:text-primary-400">
                {{ formatPct(overview.me.effective_limit_pct) }}
              </div>
            </div>
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.used') }}</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-gray-900 dark:text-white">
                {{ formatPct(overview.me.cycle_used_pct) }}
              </div>
            </div>
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.me.remaining') }}</div>
              <div
                class="mt-1 text-base font-semibold tabular-nums"
                :class="overview.me.remaining_pct > 2 ? 'text-emerald-600 dark:text-emerald-400' : 'text-amber-600 dark:text-amber-400'"
              >
                {{ formatPct(overview.me.remaining_pct) }}
              </div>
            </div>
          </div>

          <!-- 个人闲置共享开关 -->
          <div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-gray-100 pt-4 dark:border-dark-700">
            <div class="space-y-0.5">
              <label class="inline-flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-800 dark:text-gray-200">
                <input
                  v-model="sharePrefForm.share_idle_enabled"
                  type="checkbox"
                  class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                  data-testid="share-idle-toggle"
                />
                <span>{{ t('teamQuota.me.idleShareLabel') }}</span>
              </label>
              <p class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('teamQuota.me.idleShareHint') }}
              </p>
            </div>
            <div class="flex items-center gap-2">
              <label class="text-xs text-gray-600 dark:text-gray-400">{{ t('teamQuota.me.reserveLabel') }}</label>
              <input
                v-model.number="sharePrefForm.reserve_pct"
                type="number"
                min="0"
                max="100"
                step="1"
                class="input w-20 py-1 text-sm"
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

        <!-- 车队闲置共享池卡片 -->
        <div class="card flex flex-col justify-between p-5">
          <div>
            <div class="flex items-center justify-between gap-2">
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">
                {{ t('teamQuota.idlePool.title') }}
              </h2>
              <span class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('teamQuota.idlePool.sharingMembers', { count: overview.idle_pool.sharing_members }) }}
              </span>
            </div>
            <div
              v-if="overview.idle_pool.tail_release_active"
              class="mt-2.5 rounded-lg bg-emerald-50 px-3 py-2 text-xs text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
            >
              {{ t('teamQuota.idlePool.tailReleaseActive', { hours: overview.idle_pool.tail_release_hours }) }}
            </div>
          </div>

          <div class="mt-4 grid grid-cols-3 gap-2 text-center">
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.idlePool.total') }}</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-gray-900 dark:text-white">
                {{ formatPct(overview.idle_pool.total_pool_pct) }}
              </div>
            </div>
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.idlePool.used') }}</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-amber-600 dark:text-amber-400">
                {{ formatPct(overview.idle_pool.used_pool_pct) }}
              </div>
            </div>
            <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/50">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.idlePool.remaining') }}</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
                {{ formatPct(overview.idle_pool.remaining_pool_pct) }}
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 待处理的借调申请提醒横幅 -->
      <div
        v-if="overview && overview.pending_incoming.length > 0"
        class="rounded-xl border border-primary-300 bg-primary-50/80 p-4 dark:border-primary-700/60 dark:bg-primary-950/30"
        data-testid="pending-incoming-banner"
      >
        <div class="text-sm font-semibold text-primary-900 dark:text-primary-200">
          {{ t('teamQuota.transfers.pendingBannerTitle', { count: overview.pending_incoming.length }) }}
        </div>
        <div class="mt-3 space-y-2">
          <div
            v-for="req in overview.pending_incoming"
            :key="req.id"
            class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-white/90 px-4 py-2.5 text-sm shadow-sm dark:bg-dark-800/90"
          >
            <div class="space-y-0.5">
              <div class="font-medium text-gray-900 dark:text-white">
                {{ req.to_label }} 申请借调
                <span class="font-bold text-primary-600 dark:text-primary-400">{{ formatPct(req.amount_pct) }}</span>
                <span class="ml-2 rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                  {{ req.kind === 'loan' ? t('teamQuota.transfers.kindBadgeLoan') : t('teamQuota.transfers.kindBadgeGift') }}
                </span>
              </div>
              <div v-if="req.note" class="text-xs text-gray-500 dark:text-gray-400">{{ req.note }}</div>
            </div>
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="respondingId === req.id"
                :data-testid="`accept-transfer-${req.id}`"
                @click="handleRespondTransfer(req.id, 'accept')"
              >
                {{ t('teamQuota.transfers.acceptBtn') }}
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

      <!-- 主内容 Tabs -->
      <div v-if="overview" class="card overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-200 px-5 pt-3 dark:border-dark-700">
          <div class="flex items-center gap-1">
            <button
              v-for="tab in tabs"
              :key="tab.key"
              type="button"
              class="border-b-2 px-4 py-2.5 text-sm font-medium transition-colors"
              :class="
                activeTab === tab.key
                  ? 'border-primary-600 text-primary-600 dark:border-primary-400 dark:text-primary-400'
                  : 'border-transparent text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'
              "
              :data-testid="`tab-${tab.key}`"
              @click="activeTab = tab.key"
            >
              {{ tab.label }}
              <span
                v-if="tab.badge"
                class="ml-1.5 inline-flex rounded-full bg-rose-100 px-1.5 py-0.5 text-[10px] font-semibold text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
              >
                {{ tab.badge }}
              </span>
            </button>
          </div>

          <!-- 5 档时间窗切换器（完整平移自原额度与用量页） -->
          <div v-if="activeTab === 'board'" class="mb-2 flex flex-wrap items-center gap-2">
            <div class="flex items-center gap-0.5 rounded-lg bg-gray-100 p-0.5 text-xs dark:bg-dark-900">
              <button
                v-for="win in usageWindows"
                :key="win.key"
                type="button"
                class="rounded-md px-2.5 py-1 font-medium transition"
                :class="
                  selectedWindow === win.key
                    ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                    : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'
                "
                :data-testid="`usage-window-${win.key}`"
                @click="selectUsageWindow(win.key)"
              >
                {{ win.label }}
              </button>
            </div>

            <!-- 管理员可切换显示已排除账号；普通成员只看到简洁隐藏计数 -->
            <label
              v-if="overview.is_admin && (excludedHiddenCount > 0 || showExcluded)"
              class="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-gray-200 px-2.5 py-1 text-xs text-gray-600 dark:border-dark-600 dark:text-gray-300"
            >
              <input
                v-model="showExcluded"
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                data-testid="show-excluded-toggle"
                @change="handleToggleExcluded"
              />
              <span>{{ t('teamQuota.board.showExcludedToggle', { count: excludedHiddenCount }) }}</span>
            </label>
            <span
              v-else-if="excludedHiddenCount > 0"
              class="rounded-full bg-gray-100 px-2.5 py-0.5 text-[11px] text-gray-500 dark:bg-dark-800 dark:text-gray-400"
              data-testid="excluded-hidden-hint"
            >
              {{ t('teamQuota.board.excludedHiddenHint', { count: excludedHiddenCount }) }}
            </span>
          </div>
        </div>

        <!-- Tab 1: 用量分析与排行（5 时间窗汇总 + 成员堆叠趋势图 + 完整明细表） -->
        <div v-if="activeTab === 'board'" class="space-y-5 p-5">
          <!-- 时间范围提示 + 5 项全局汇总 KPI 卡 -->
          <div class="space-y-3">
            <div v-if="usageWindow" class="text-xs text-gray-500 dark:text-gray-400">
              {{
                t('teamQuota.board.windowRange', {
                  start: formatShanghaiTime(usageWindow.start_at),
                  end: formatShanghaiTime(usageWindow.end_at)
                })
              }}
            </div>

            <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5" data-testid="usage-summary-cards">
              <div class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/40">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.board.summaryUsers') }}</div>
                <div class="mt-1 text-lg font-bold tabular-nums text-gray-900 dark:text-white">
                  {{ displayedSummary.active_users }} / {{ displayedSummary.total_users }}
                </div>
              </div>
              <div class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/40">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.board.summaryRequests') }}</div>
                <div class="mt-1 text-lg font-bold tabular-nums text-gray-900 dark:text-white">
                  {{ formatInt(displayedSummary.requests) }}
                </div>
              </div>
              <div class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/40">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.board.summaryTokens') }}</div>
                <div class="mt-1 text-lg font-bold tabular-nums text-gray-900 dark:text-white">
                  {{ formatTokens(displayedSummary.tokens) }}
                </div>
              </div>
              <div class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/40">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.board.summaryCost') }}</div>
                <div class="mt-1 font-mono text-lg font-bold tabular-nums text-primary-600 dark:text-primary-400">
                  ${{ displayedSummary.standard_cost.toFixed(2) }}
                </div>
              </div>
              <div class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/40">
                <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('teamQuota.board.summaryCpm') }}</div>
                <div class="mt-1 font-mono text-lg font-bold tabular-nums text-emerald-600 dark:text-emerald-400">
                  {{ formatCpm(displayedSummary.cost_per_million_tokens) }}
                </div>
              </div>
            </div>
          </div>

          <!-- 按成员堆叠用量趋势图 -->
          <TeamQuotaTrendChart
            :trend="usageWindow?.trend ?? null"
            :loading="usageLoading"
          />

          <!-- 成员用量与配额明细表 -->
          <div class="overflow-x-auto rounded-xl border border-gray-200 dark:border-dark-700">
            <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
              <thead class="bg-gray-50/70 text-xs uppercase text-gray-500 dark:bg-dark-900/50 dark:text-gray-400">
                <tr>
                  <th class="px-5 py-3 text-left font-medium">{{ t('teamQuota.board.memberCol') }}</th>
                  <th class="px-4 py-3 text-left font-medium">{{ t('teamQuota.board.shareCol') }}</th>
                  <th class="px-4 py-3 text-left font-medium">{{ t('teamQuota.board.usedPctCol') }}</th>
                  <th class="px-4 py-3 text-right font-medium">{{ t('teamQuota.board.spendCol') }}</th>
                  <th class="px-4 py-3 text-right font-medium">{{ t('teamQuota.board.cpmCol') }}</th>
                  <th class="px-4 py-3 text-right font-medium">{{ t('teamQuota.board.requestsCol') }}</th>
                  <th class="px-4 py-3 text-right font-medium">{{ t('teamQuota.board.tokensCol') }}</th>
                  <th class="px-4 py-3 text-center font-medium">{{ t('teamQuota.board.statusCol') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
                <tr v-if="displayedUsers.length === 0">
                  <td colspan="8" class="px-5 py-8 text-center text-sm text-gray-500 dark:text-gray-400">
                    {{ t('teamQuota.board.emptyMembers') }}
                  </td>
                </tr>
                <template v-for="(m, idx) in displayedUsers" :key="m.user_id">
                  <tr class="hover:bg-gray-50/70 dark:hover:bg-dark-700/30" :data-testid="`member-row-${m.user_id}`">
                    <td class="px-5 py-3.5">
                      <div class="flex items-center gap-2">
                        <span class="w-4 text-xs font-semibold tabular-nums text-gray-400">{{ idx + 1 }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">{{ m.display_name }}</span>
                        <span
                          v-if="m.is_me"
                          class="rounded bg-primary-100 px-1.5 py-0.5 text-[10px] font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
                        >
                          {{ t('teamQuota.board.youBadge') }}
                        </span>
                      </div>
                      <div v-if="m.email" class="pl-6 text-xs text-gray-400 dark:text-gray-500">{{ m.email }}</div>
                    </td>
                    <td class="px-4 py-3.5 tabular-nums text-gray-700 dark:text-gray-300">
                      <span v-if="!m.excluded">
                        {{ formatPct(m.effective_limit_pct) }}
                        <span v-if="m.net_transfer_pct !== 0 || m.loan_carryover_pct !== 0" class="text-xs text-gray-400">
                          ({{ formatPct(m.base_share_pct) }})
                        </span>
                      </span>
                      <span v-else class="text-xs text-gray-400">—</span>
                    </td>
                    <td class="px-4 py-3.5">
                      <div class="flex items-center gap-2">
                        <div class="h-2 w-24 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                          <div
                            class="h-full rounded-full"
                            :class="m.is_over_cap ? 'bg-rose-500' : 'bg-primary-500'"
                            :style="{ width: `${memberBarWidth(m)}%` }"
                          ></div>
                        </div>
                        <span class="text-xs font-semibold tabular-nums text-gray-900 dark:text-white">
                          {{ formatPct(m.cycle_used_pct) }}
                        </span>
                      </div>
                    </td>
                    <td class="px-4 py-3.5 text-right font-mono text-xs font-medium tabular-nums text-gray-900 dark:text-gray-200">
                      ${{ m.standard_cost.toFixed(2) }}
                    </td>
                    <td class="px-4 py-3.5 text-right font-mono text-xs tabular-nums text-gray-600 dark:text-gray-400">
                      {{ formatCpm(m.cost_per_million_tokens) }}
                    </td>
                    <td class="px-4 py-3.5 text-right tabular-nums text-gray-700 dark:text-gray-300">
                      {{ formatInt(m.requests) }}
                    </td>
                    <td class="px-4 py-3.5 text-right tabular-nums text-gray-700 dark:text-gray-300">
                      {{ formatTokens(m.tokens) }}
                    </td>
                    <td class="px-4 py-3.5 text-center">
                      <span
                        v-if="m.excluded"
                        class="inline-flex rounded-full bg-gray-100 px-2 py-0.5 text-xs text-gray-500 dark:bg-dark-700 dark:text-gray-400"
                      >
                        {{ t('teamQuota.board.excludedBadge') }}
                      </span>
                      <span
                        v-else-if="m.is_restricted_now"
                        class="inline-flex rounded-full bg-rose-100 px-2 py-0.5 text-xs font-medium text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
                      >
                        {{ t('teamQuota.me.restrictedBadge') }}
                      </span>
                      <span
                        v-else-if="m.is_over_cap"
                        class="inline-flex rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/40 dark:text-amber-300"
                      >
                        {{ t('teamQuota.board.overCapBadge') }}
                      </span>
                      <span
                        v-else-if="m.share_idle_enabled"
                        class="inline-flex rounded-full bg-sky-100 px-2 py-0.5 text-xs font-medium text-sky-700 dark:bg-sky-900/40 dark:text-sky-300"
                      >
                        {{ t('teamQuota.board.sharingBadge') }}
                      </span>
                      <span
                        v-else
                        class="inline-flex rounded-full bg-emerald-100 px-2 py-0.5 text-xs font-medium text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300"
                      >
                        {{ t('teamQuota.board.normalBadge') }}
                      </span>
                    </td>
                  </tr>
                  <!-- 分模型明细小行 -->
                  <tr v-if="m.models.length > 0" class="bg-gray-50/40 dark:bg-dark-900/20">
                    <td colspan="8" class="px-5 py-2">
                      <div class="flex flex-wrap items-center gap-1.5 text-xs">
                        <span class="text-gray-400 dark:text-gray-500">{{ t('teamQuota.board.modelBreakdown') }}：</span>
                        <span
                          v-for="mb in m.models.slice(0, 8)"
                          :key="mb.model"
                          class="inline-flex items-center gap-1.5 rounded border border-gray-200/80 bg-white px-2 py-0.5 font-mono text-[11px] text-gray-700 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-300"
                        >
                          <span>{{ mb.model }}</span>
                          <span class="text-gray-500 dark:text-gray-400">${{ mb.standard_cost.toFixed(2) }}</span>
                          <span v-if="mb.cost_per_million_tokens > 0" class="text-[10px] text-gray-400">
                            {{ formatCpm(mb.cost_per_million_tokens) }}/1M
                          </span>
                          <span
                            v-if="mb.protected"
                            class="rounded bg-emerald-100 px-1 text-[10px] text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300"
                          >
                            {{ t('teamQuota.board.protectedTag') }}
                          </span>
                          <span v-else-if="selectedWindow === 'reset'" class="text-primary-600 dark:text-primary-400">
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
          <div class="rounded-xl border border-gray-200 p-5 dark:border-dark-700">
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('teamQuota.transfers.createTitle') }}
            </h3>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('teamQuota.transfers.maxAdvanceHint', { max: overview.max_borrow_advance_pct }) }}
            </p>

            <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
              <div>
                <label class="mb-1.5 block text-xs font-medium text-gray-700 dark:text-gray-300">方向</label>
                <div class="flex flex-col gap-2 text-sm">
                  <label class="inline-flex cursor-pointer items-center gap-2 text-gray-800 dark:text-gray-200">
                    <input v-model="transferForm.direction" type="radio" value="send" />
                    <span>{{ t('teamQuota.transfers.directionSend') }}</span>
                  </label>
                  <label class="inline-flex cursor-pointer items-center gap-2 text-gray-800 dark:text-gray-200">
                    <input v-model="transferForm.direction" type="radio" value="request" />
                    <span>{{ t('teamQuota.transfers.directionRequest') }}</span>
                  </label>
                </div>
              </div>

              <div>
                <label class="mb-1.5 block text-xs font-medium text-gray-700 dark:text-gray-300">
                  {{ t('teamQuota.transfers.kindLabel') }}
                </label>
                <div class="flex flex-col gap-2 text-sm">
                  <label class="inline-flex cursor-pointer items-center gap-2 text-gray-800 dark:text-gray-200">
                    <input v-model="transferForm.kind" type="radio" value="loan" />
                    <span>{{ t('teamQuota.transfers.kindLoan') }}</span>
                  </label>
                  <label class="inline-flex cursor-pointer items-center gap-2 text-gray-800 dark:text-gray-200">
                    <input v-model="transferForm.kind" type="radio" value="gift" />
                    <span>{{ t('teamQuota.transfers.kindGift') }}</span>
                  </label>
                </div>
              </div>

              <div>
                <label class="mb-1.5 block text-xs font-medium text-gray-700 dark:text-gray-300">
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
                <label class="mb-1.5 block text-xs font-medium text-gray-700 dark:text-gray-300">
                  {{ t('teamQuota.transfers.amountLabel') }}
                </label>
                <input
                  v-model.number="transferForm.amount_pct"
                  type="number"
                  min="0.5"
                  max="100"
                  step="0.5"
                  class="input w-full"
                  data-testid="transfer-amount-input"
                />
              </div>

              <div class="md:col-span-2">
                <label class="mb-1.5 block text-xs font-medium text-gray-700 dark:text-gray-300">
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

            <div class="mt-4 flex justify-end">
              <button
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="creatingTransfer || transferForm.target_user_id <= 0 || transferForm.amount_pct <= 0"
                data-testid="submit-transfer-btn"
                @click="handleCreateTransfer"
              >
                {{
                  creatingTransfer
                    ? t('common.submitting')
                    : transferForm.direction === 'send'
                      ? t('teamQuota.transfers.submitSend')
                      : t('teamQuota.transfers.submitRequest')
                }}
              </button>
            </div>
          </div>

          <!-- 划转流水 -->
          <div>
            <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('teamQuota.transfers.historyTitle') }}
            </h3>
            <div
              v-if="overview.transfers.length === 0"
              class="mt-3 rounded-xl border border-dashed border-gray-200 py-8 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400"
            >
              {{ t('teamQuota.transfers.emptyHistory') }}
            </div>
            <div v-else class="mt-3 divide-y divide-gray-100 rounded-xl border border-gray-200 dark:divide-dark-800 dark:border-dark-700">
              <div
                v-for="tr in overview.transfers"
                :key="tr.id"
                class="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm"
              >
                <div class="space-y-0.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="font-medium text-gray-900 dark:text-white">{{ tr.from_label }}</span>
                    <span class="text-gray-400">→</span>
                    <span class="font-medium text-gray-900 dark:text-white">{{ tr.to_label }}</span>
                    <span class="font-bold text-primary-600 dark:text-primary-400">{{ formatPct(tr.amount_pct) }}</span>
                    <span class="rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                      {{ tr.kind === 'loan' ? t('teamQuota.transfers.kindBadgeLoan') : t('teamQuota.transfers.kindBadgeGift') }}
                    </span>
                  </div>
                  <div class="text-xs text-gray-400 dark:text-gray-500">
                    {{ formatShanghaiTime(tr.created_at) }}
                    <span v-if="tr.note" class="ml-2 text-gray-500 dark:text-gray-400">· {{ tr.note }}</span>
                  </div>
                </div>
                <div class="flex items-center gap-2">
                  <span class="inline-flex rounded-full px-2.5 py-0.5 text-xs font-medium" :class="transferStatusClass(tr.status)">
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
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="space-y-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="inline-flex rounded-full bg-indigo-100 px-3 py-0.5 text-xs font-semibold text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300">
                    {{ t('teamQuota.fit.epochBadge', { epoch: overview.fit.epoch_id, label: overview.fit.epoch_label }) }}
                  </span>
                  <span
                    v-if="overview.fit.global_r2 != null"
                    class="inline-flex rounded-full bg-emerald-100 px-3 py-0.5 text-xs font-semibold text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300"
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
            </div>

            <!-- 保底模型漂移警告 -->
            <div
              v-if="overview.fit.protected_model_drift_warning"
              class="rounded-xl border border-rose-300 bg-rose-50 p-4 text-xs text-rose-800 dark:border-rose-700/60 dark:bg-rose-950/30 dark:text-rose-200"
            >
              {{ overview.fit.protected_model_drift_warning }}
            </div>

            <!-- 未标定新模型告警 -->
            <div
              v-if="overview.fit.uncalibrated_models.length > 0"
              class="rounded-xl border border-amber-300 bg-amber-50 p-4 dark:border-amber-700/60 dark:bg-amber-950/30"
              data-testid="uncalibrated-models-alert"
            >
              <div class="text-sm font-semibold text-amber-900 dark:text-amber-200">
                {{ t('teamQuota.fit.uncalibratedTitle') }}
              </div>
              <p class="mt-1 text-xs text-amber-800/90 dark:text-amber-300/90">
                {{
                  t('teamQuota.fit.uncalibratedDesc', {
                    fallback: overview.fit.uncalibrated_models[0].fallback_pct_per_usd
                  })
                }}
              </p>
              <div class="mt-2 flex flex-wrap gap-2">
                <span
                  v-for="um in overview.fit.uncalibrated_models"
                  :key="um.model"
                  class="rounded bg-amber-100 px-2 py-0.5 font-mono text-xs font-medium text-amber-900 dark:bg-amber-900/50 dark:text-amber-200"
                >
                  {{ um.model }} (${{ um.cycle_spend_usd.toFixed(2) }})
                </span>
              </div>
            </div>

            <!-- 模型系数表 -->
            <div v-if="overview.fit.models.length > 0" class="overflow-x-auto rounded-xl border border-gray-200 dark:border-dark-700">
              <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
                <thead class="bg-gray-50/70 text-xs uppercase text-gray-500 dark:bg-dark-900/50 dark:text-gray-400">
                  <tr>
                    <th class="px-4 py-2.5 text-left font-medium">{{ t('teamQuota.fit.modelCol') }}</th>
                    <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.effectiveCol') }}</th>
                    <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.usdPer1PctCol') }}</th>
                    <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.fittedCol') }}</th>
                    <th class="px-4 py-2.5 text-center font-medium">{{ t('teamQuota.fit.sourceCol') }}</th>
                    <th class="px-4 py-2.5 text-center font-medium">{{ t('teamQuota.fit.confidenceCol') }}</th>
                    <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.spendCol') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
                  <tr v-for="row in overview.fit.models" :key="row.model">
                    <td class="px-4 py-2.5 font-mono text-xs font-medium text-gray-900 dark:text-white">{{ row.model }}</td>
                    <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums text-gray-900 dark:text-gray-200">
                      {{ row.protected ? '0' : row.pct_per_usd.toFixed(4) }}
                    </td>
                    <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums text-gray-700 dark:text-gray-300">
                      {{ row.protected || row.usd_per_1pct <= 0 ? '∞' : `$${row.usd_per_1pct.toFixed(2)}` }}
                    </td>
                    <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums text-gray-500 dark:text-gray-400">
                      {{ row.fitted_pct_per_usd > 0 ? row.fitted_pct_per_usd.toFixed(4) : '—' }}
                    </td>
                    <td class="px-4 py-2.5 text-center">
                      <span class="rounded bg-gray-100 px-2 py-0.5 text-xs text-gray-700 dark:bg-dark-700 dark:text-gray-300">
                        {{ fitSourceLabel(row.effective_source) }}
                      </span>
                    </td>
                    <td class="px-4 py-2.5 text-center">
                      <span class="rounded px-2 py-0.5 text-xs font-medium" :class="confidenceClass(row.confidence)">
                        {{ fitConfidenceLabel(row.confidence) }}
                      </span>
                    </td>
                    <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums text-gray-700 dark:text-gray-300">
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
                class="mt-3 rounded-xl border border-dashed border-gray-200 py-8 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400"
              >
                {{ t('teamQuota.fit.emptyFit') }}
              </div>
              <div v-else class="mt-3 overflow-x-auto rounded-xl border border-gray-200 dark:border-dark-700">
                <table class="min-w-full divide-y divide-gray-200 text-xs dark:divide-dark-700">
                  <thead class="bg-gray-50/70 uppercase text-gray-500 dark:bg-dark-900/50 dark:text-gray-400">
                    <tr>
                      <th class="px-4 py-2.5 text-left font-medium">{{ t('teamQuota.fit.cycleCol') }}</th>
                      <th class="px-4 py-2.5 text-left font-medium">{{ t('teamQuota.fit.rangeCol') }}</th>
                      <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.cycleSpendCol') }}</th>
                      <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.estFullCol') }}</th>
                      <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.r2Col') }}</th>
                      <th class="px-4 py-2.5 text-right font-medium">{{ t('teamQuota.fit.samplesCol') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
                    <tr v-for="cy in overview.fit.cycles" :key="cy.cycle_key">
                      <td class="px-4 py-2.5 font-mono text-gray-900 dark:text-white">
                        {{ cy.cycle_key }}
                        <span
                          v-if="cy.used_in_fit"
                          class="ml-1.5 rounded bg-indigo-100 px-1.5 py-0.5 text-[10px] text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300"
                        >
                          {{ t('teamQuota.fit.inFitTag') }}
                        </span>
                      </td>
                      <td class="px-4 py-2.5 tabular-nums text-gray-700 dark:text-gray-300">
                        {{ formatPct(cy.start_pct) }} → {{ formatPct(cy.end_pct) }}
                      </td>
                      <td class="px-4 py-2.5 text-right font-mono tabular-nums text-gray-900 dark:text-gray-200">
                        ${{ cy.total_spend_usd.toFixed(2) }}
                      </td>
                      <td class="px-4 py-2.5 text-right font-mono tabular-nums text-emerald-600 dark:text-emerald-400">
                        {{ cy.est_full_cycle_usd > 0 ? `$${cy.est_full_cycle_usd.toFixed(0)}` : '—' }}
                      </td>
                      <td class="px-4 py-2.5 text-right font-mono tabular-nums text-gray-700 dark:text-gray-300">
                        {{ cy.r2 != null ? cy.r2.toFixed(4) : '—' }}
                      </td>
                      <td class="px-4 py-2.5 text-right tabular-nums text-gray-500 dark:text-gray-400">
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
    { key: 'board' as const, label: t('teamQuota.tabs.board'), badge: 0 },
    { key: 'transfers' as const, label: t('teamQuota.tabs.transfers'), badge: pendingCount },
    { key: 'fit' as const, label: t('teamQuota.tabs.fit'), badge: uncalibratedCount }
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

// 若用量窗口响应尚未返回，平滑回退至 overview.members 避免空白闪烁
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

// 60 秒自动刷新定时器管理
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
  return 'text-emerald-600 dark:text-emerald-400'
}

function percentBarClass(pct: number): string {
  if (pct >= 85) return 'bg-rose-500'
  if (pct >= 60) return 'bg-amber-500'
  return 'bg-emerald-500'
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
