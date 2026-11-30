<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- 顶部主控面板：模式选择 + 核心开关 -->
      <div class="card relative overflow-hidden p-6">
        <div class="pointer-events-none absolute -right-20 -top-20 h-56 w-56 rounded-full bg-primary-500/10 blur-3xl dark:bg-primary-400/10"></div>

        <div class="relative flex flex-wrap items-start justify-between gap-4">
          <div class="flex items-start gap-3.5">
            <div class="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-primary-500 to-cyan-600 text-white shadow-md shadow-primary-500/25">
              <Icon name="shield" size="md" :stroke-width="2" />
            </div>
            <div class="space-y-1">
              <h1 class="text-xl font-bold tracking-tight text-gray-900 dark:text-white">
                {{ t('admin.teamQuota.title') }}
              </h1>
              <p class="text-sm text-gray-500 dark:text-gray-400">
                {{ t('admin.teamQuota.description') }}
              </p>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <router-link to="/team-quota" class="btn btn-secondary btn-sm">
              <Icon name="chartBar" size="sm" :stroke-width="1.8" />
              <span>{{ t('teamQuota.title') }}</span>
            </router-link>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="refreshing"
              data-testid="admin-tq-refresh-btn"
              @click="handleRefreshNow"
            >
              <Icon name="refresh" size="sm" :stroke-width="2" :class="{ 'animate-spin': refreshing }" />
              <span>{{ refreshing ? t('teamQuota.refreshing') : t('admin.teamQuota.refreshNow') }}</span>
            </button>
            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="saving"
              data-testid="admin-tq-save-btn"
              @click="handleSave"
            >
              <Icon name="check" size="sm" :stroke-width="2.2" />
              <span>{{ saving ? t('common.saving') : t('admin.teamQuota.saveConfig') }}</span>
            </button>
          </div>
        </div>

        <!-- 渐进式模式切换三卡 -->
        <div class="relative mt-6">
          <div class="mb-3 text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
            {{ t('admin.teamQuota.modeSectionTitle') }}
          </div>
          <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
            <button
              v-for="opt in modeOptions"
              :key="opt.value"
              type="button"
              class="group relative flex flex-col justify-between rounded-2xl border p-4 text-left transition-all duration-150"
              :class="
                form.mode === opt.value
                  ? 'border-primary-500 bg-gradient-to-br from-primary-50/80 via-white to-cyan-50/40 shadow-sm ring-1 ring-primary-500/50 dark:border-primary-400 dark:from-primary-950/40 dark:via-dark-800/80 dark:to-cyan-950/20'
                  : 'border-gray-200/90 bg-white hover:-translate-y-0.5 hover:border-gray-300 hover:shadow-sm dark:border-dark-700 dark:bg-dark-800/50 dark:hover:border-dark-600'
              "
              :data-testid="`mode-card-${opt.value}`"
              @click="form.mode = opt.value"
            >
              <div class="flex items-center justify-between gap-2">
                <div class="flex items-center gap-2.5">
                  <div
                    class="flex h-9 w-9 items-center justify-center rounded-xl transition-colors"
                    :class="
                      form.mode === opt.value
                        ? 'bg-primary-500 text-white shadow-sm shadow-primary-500/25'
                        : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
                    "
                  >
                    <Icon :name="opt.icon" size="sm" :stroke-width="2" />
                  </div>
                  <span class="text-sm font-bold text-gray-900 dark:text-white">{{ opt.title }}</span>
                </div>
                <span
                  class="flex h-5 w-5 items-center justify-center rounded-full border-2 transition-colors"
                  :class="
                    form.mode === opt.value
                      ? 'border-primary-500 bg-primary-500 text-white'
                      : 'border-gray-300 dark:border-dark-500'
                  "
                >
                  <Icon v-if="form.mode === opt.value" name="check" size="xs" :stroke-width="3" />
                </span>
              </div>
              <p class="mt-2.5 text-xs leading-relaxed text-gray-600 dark:text-gray-400">{{ opt.desc }}</p>
            </button>
          </div>
        </div>

        <!-- 总开关与隐私设置（现代滑动开关） -->
        <div class="relative mt-5 flex flex-wrap items-center gap-6 border-t border-gray-100 pt-4 dark:border-dark-700/80">
          <label class="inline-flex cursor-pointer select-none items-center gap-2.5 text-sm font-medium text-gray-800 dark:text-gray-200">
            <input v-model="form.enabled" type="checkbox" class="sr-only" />
            <span
              class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors duration-200"
              :class="form.enabled ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'"
            >
              <span
                class="inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-sm transition-transform duration-200"
                :class="form.enabled ? 'translate-x-4' : 'translate-x-0.5'"
              ></span>
            </span>
            <span>{{ t('admin.teamQuota.enabledLabel') }}</span>
          </label>

          <label class="inline-flex cursor-pointer select-none items-center gap-2.5 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="form.show_member_emails" type="checkbox" class="sr-only" />
            <span
              class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors duration-200"
              :class="form.show_member_emails ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'"
            >
              <span
                class="inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-sm transition-transform duration-200"
                :class="form.show_member_emails ? 'translate-x-4' : 'translate-x-0.5'"
              ></span>
            </span>
            <span>{{ t('admin.teamQuota.showMemberEmailsLabel') }}</span>
          </label>
        </div>
      </div>

      <!-- 订阅档位纪元管理（Pro 200 -> Pro 100 切换专用） -->
      <div class="card border-indigo-200/80 bg-gradient-to-r from-indigo-50/40 via-white to-violet-50/30 p-6 dark:border-indigo-700/40 dark:from-indigo-950/30 dark:via-dark-800/70 dark:to-violet-950/20">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="flex items-start gap-3">
            <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-indigo-500/15 text-indigo-600 dark:bg-indigo-400/20 dark:text-indigo-300">
              <Icon name="beaker" size="sm" :stroke-width="2" />
            </div>
            <div class="space-y-1">
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">
                {{ t('admin.teamQuota.epochSectionTitle') }}
              </h2>
              <p class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.teamQuota.epochHint') }}
              </p>
            </div>
          </div>
          <span
            class="inline-flex items-center gap-1.5 rounded-full bg-indigo-500/15 px-3 py-1 text-xs font-bold text-indigo-700 dark:bg-indigo-400/20 dark:text-indigo-300"
            data-testid="admin-current-epoch-badge"
          >
            {{ t('admin.teamQuota.epochCurrent', { epoch: form.current_epoch, label: form.epoch_label }) }}
          </span>
        </div>

        <div class="mt-4 flex flex-wrap items-end gap-3">
          <div class="min-w-[220px] flex-1">
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.epochLabelInput') }}
            </label>
            <input
              v-model="newEpochLabel"
              type="text"
              class="input w-full"
              :placeholder="t('admin.teamQuota.epochLabelPlaceholder')"
              data-testid="epoch-label-input"
            />
          </div>
          <label class="mb-2.5 inline-flex cursor-pointer select-none items-center gap-2 text-xs font-medium text-gray-700 dark:text-gray-300">
            <input v-model="clearOverridesOnEpoch" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-indigo-600 focus:ring-indigo-500" />
            <span>{{ t('admin.teamQuota.epochClearOverrides') }}</span>
          </label>
          <button
            type="button"
            class="btn btn-secondary btn-sm border-indigo-300 text-indigo-700 hover:bg-indigo-50 dark:border-indigo-700 dark:text-indigo-300 dark:hover:bg-indigo-950/50"
            :disabled="resettingEpoch"
            data-testid="reset-epoch-btn"
            @click="handleResetEpoch"
          >
            <Icon name="sparkles" size="xs" :stroke-width="2" />
            <span>{{ t('admin.teamQuota.epochResetBtn') }}</span>
          </button>
        </div>
      </div>

      <!-- 阈值、账号与保底模型规则 -->
      <div class="card p-6">
        <div class="flex items-center gap-2.5">
          <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-primary-500/10 text-primary-600 dark:bg-primary-400/15 dark:text-primary-400">
            <Icon name="cog" size="sm" :stroke-width="2" />
          </div>
          <h2 class="text-base font-semibold text-gray-900 dark:text-white">
            {{ t('admin.teamQuota.paramsSectionTitle') }}
          </h2>
        </div>

        <div class="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
          <div>
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.accountLabel') }}
            </label>
            <select v-model.number="form.account_id" class="input w-full">
              <option :value="0">{{ t('admin.teamQuota.accountAuto') }}</option>
              <option v-for="acc in accounts" :key="acc.id" :value="acc.id">
                #{{ acc.id }} · {{ acc.name }} ({{ acc.plan_type || acc.status }})
              </option>
            </select>
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.tailGuardThreshold') }}
            </label>
            <input v-model.number="form.tail_guard_threshold_pct" type="number" min="1" max="100" step="1" class="input w-full font-mono" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.tailReleaseHours') }}
            </label>
            <input v-model.number="form.tail_release_hours" type="number" min="0" max="168" step="1" class="input w-full font-mono" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.maxBorrowAdvance') }}
            </label>
            <input v-model.number="form.max_borrow_advance_pct" type="number" min="0" max="100" step="1" class="input w-full font-mono" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.rollingCycles') }}
            </label>
            <input v-model.number="form.rolling_cycles" type="number" min="1" max="24" step="1" class="input w-full font-mono" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.fallbackWeight') }}
            </label>
            <input v-model.number="form.fallback_pct_per_usd" type="number" min="0.0001" step="0.01" class="input w-full font-mono" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.newModelAlertUsd') }}
            </label>
            <input v-model.number="form.new_model_alert_usd" type="number" min="1" step="1" class="input w-full font-mono" />
          </div>

          <div class="md:col-span-2">
            <label class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.protectedPatternsLabel') }}
            </label>
            <input
              v-model="protectedPatternsText"
              type="text"
              class="input w-full font-mono text-xs"
              placeholder="*-luna, *-luna-*, *-nano, *-mini"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.teamQuota.protectedPatternsHint') }}
            </p>
          </div>
        </div>
      </div>

      <!-- 模型系数手动覆写 -->
      <div class="card p-6">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-start gap-2.5">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-amber-500/10 text-amber-600 dark:bg-amber-400/15 dark:text-amber-400">
              <Icon name="calculator" size="sm" :stroke-width="2" />
            </div>
            <div>
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">
                {{ t('admin.teamQuota.weightsSectionTitle') }}
              </h2>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.teamQuota.weightsHint') }}
              </p>
            </div>
          </div>
          <button
            v-if="overview?.fit && overview.fit.models.length > 0"
            type="button"
            class="btn btn-secondary btn-sm"
            @click="fillWeightsFromFit"
          >
            {{ t('admin.teamQuota.useFittedBtn') }}
          </button>
        </div>

        <div class="mt-4 flex flex-wrap items-end gap-2.5">
          <div class="min-w-[200px] flex-1">
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.teamQuota.addWeightModel') }}</label>
            <input v-model="newWeightModel" type="text" class="input w-full font-mono text-xs" placeholder="gpt-6.2-astra" />
          </div>
          <div class="w-40">
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.teamQuota.addWeightPct') }}</label>
            <input v-model.number="newWeightPct" type="number" min="0" step="0.005" class="input w-full font-mono text-xs" />
          </div>
          <button type="button" class="btn btn-secondary btn-sm" @click="addWeightOverride">
            <Icon name="plus" size="xs" :stroke-width="2.2" />
            <span>{{ t('admin.teamQuota.addWeightBtn') }}</span>
          </button>
        </div>

        <div v-if="weightEntries.length > 0" class="mt-4 flex flex-wrap gap-2">
          <div
            v-for="[model, weight] in weightEntries"
            :key="model"
            class="inline-flex items-center gap-2 rounded-xl border border-gray-200/90 bg-gray-50 px-3 py-1.5 font-mono text-xs shadow-sm dark:border-dark-700 dark:bg-dark-900/60"
          >
            <span class="font-semibold text-gray-900 dark:text-white">{{ model }}</span>
            <span class="rounded bg-primary-500/15 px-1.5 py-0.5 font-semibold text-primary-700 dark:text-primary-300">{{ weight }}%/USD</span>
            <button
              type="button"
              class="text-gray-400 transition hover:text-rose-500"
              @click="removeWeightOverride(model)"
            >
              ×
            </button>
          </div>
        </div>
      </div>

      <!-- 车队成员份额与排除列表 -->
      <div class="card p-6">
        <div class="flex items-start gap-2.5">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-teal-500/10 text-teal-600 dark:bg-teal-400/15 dark:text-teal-400">
            <Icon name="users" size="sm" :stroke-width="2" />
          </div>
          <div>
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.teamQuota.sharesSectionTitle') }}
            </h2>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.teamQuota.sharesHint') }}
            </p>
          </div>
        </div>

        <div class="mt-4 overflow-x-auto rounded-2xl border border-gray-200/80 dark:border-dark-700/80">
          <table class="min-w-full divide-y divide-gray-200/80 text-sm dark:divide-dark-700/80">
            <thead class="bg-gray-50/90 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:bg-dark-900/70 dark:text-gray-400">
              <tr>
                <th class="px-5 py-3 text-left">{{ t('admin.teamQuota.userCol') }}</th>
                <th class="px-4 py-3 text-left">{{ t('admin.teamQuota.roleCol') }}</th>
                <th class="px-4 py-3 text-left">{{ t('admin.teamQuota.customShareCol') }}</th>
                <th class="px-4 py-3 text-right">{{ t('admin.teamQuota.effectiveShareCol') }}</th>
                <th class="px-4 py-3 text-center">{{ t('admin.teamQuota.excludeCol') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
              <tr
                v-for="(u, idx) in users"
                :key="u.id"
                class="transition-colors hover:bg-gray-50/70 dark:hover:bg-dark-800/50"
                :class="excludedSet.has(u.id) ? 'opacity-60' : ''"
              >
                <td class="px-5 py-3">
                  <div class="flex items-center gap-3">
                    <div
                      class="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl text-xs font-bold text-white"
                      :style="{ backgroundColor: excludedSet.has(u.id) ? '#94a3b8' : AVATAR_COLORS[idx % AVATAR_COLORS.length] }"
                    >
                      {{ (u.username || u.email || '?').slice(0, 1).toUpperCase() }}
                    </div>
                    <div>
                      <div class="font-semibold text-gray-900 dark:text-white">{{ u.username || u.email }}</div>
                      <div class="text-xs text-gray-400 dark:text-gray-500">{{ u.email }}</div>
                    </div>
                  </div>
                </td>
                <td class="px-4 py-3">
                  <span class="rounded-full bg-gray-100 px-2.5 py-0.5 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                    {{ u.role }}
                  </span>
                </td>
                <td class="px-4 py-3">
                  <input
                    :value="shareInputMap[u.id] ?? ''"
                    type="number"
                    min="0"
                    max="100"
                    step="1"
                    :disabled="excludedSet.has(u.id)"
                    :placeholder="t('admin.teamQuota.autoSharePlaceholder')"
                    class="input w-28 py-1.5 font-mono text-xs"
                    @input="onShareInput(u.id, ($event.target as HTMLInputElement).value)"
                  />
                </td>
                <td class="px-4 py-3 text-right font-mono text-xs font-bold tabular-nums">
                  <span
                    v-if="!excludedSet.has(u.id)"
                    class="rounded-full bg-primary-500/15 px-2.5 py-0.5 text-primary-700 dark:text-primary-300"
                  >
                    {{ computedEffectiveShare(u.id).toFixed(1) }}%
                  </span>
                  <span v-else class="text-gray-400">—</span>
                </td>
                <td class="px-4 py-3 text-center">
                  <label class="inline-flex cursor-pointer items-center justify-center">
                    <input
                      type="checkbox"
                      class="sr-only"
                      :checked="excludedSet.has(u.id)"
                      @change="toggleExcluded(u.id, ($event.target as HTMLInputElement).checked)"
                    />
                    <span
                      class="relative inline-flex h-5 w-9 items-center rounded-full transition-colors duration-200"
                      :class="excludedSet.has(u.id) ? 'bg-rose-500' : 'bg-gray-300 dark:bg-dark-600'"
                    >
                      <span
                        class="inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-sm transition-transform duration-200"
                        :class="excludedSet.has(u.id) ? 'translate-x-4' : 'translate-x-0.5'"
                      ></span>
                    </span>
                  </label>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { adminTeamQuotaAPI } from '@/api/admin'
import type {
  TeamQuotaAccountOption,
  TeamQuotaConfig,
  TeamQuotaMemberUser
} from '@/api/admin/teamQuota'
import type { TeamQuotaMode, TeamQuotaOverviewResponse } from '@/api/teamQuota'
import { useAppStore } from '@/stores'

const { t } = useI18n()
const appStore = useAppStore()

const AVATAR_COLORS = ['#14b8a6', '#6366f1', '#f59e0b', '#ec4899', '#0ea5e9', '#8b5cf6', '#10b981']

const saving = ref(false)
const refreshing = ref(false)
const resettingEpoch = ref(false)

const accounts = ref<TeamQuotaAccountOption[]>([])
const users = ref<TeamQuotaMemberUser[]>([])
const overview = ref<TeamQuotaOverviewResponse | null>(null)

const form = ref<TeamQuotaConfig>({
  enabled: true,
  mode: 'observe',
  account_id: 0,
  current_epoch: 1,
  epoch_label: '默认纪元',
  rolling_cycles: 6,
  tail_guard_threshold_pct: 60,
  tail_release_hours: 24,
  max_borrow_advance_pct: 15,
  protected_model_patterns: ['*-luna', '*-luna-*', '*-nano', '*-mini'],
  fallback_pct_per_usd: 0.08,
  model_weights_override: {},
  new_model_alert_usd: 15,
  member_shares: {},
  excluded_user_ids: [],
  show_member_emails: true,
  hard_block_when_no_fallback: false
})

const protectedPatternsText = ref('')
const shareInputMap = ref<Record<number, string>>({})
const newEpochLabel = ref('')
const clearOverridesOnEpoch = ref(true)
const newWeightModel = ref('')
const newWeightPct = ref(0.08)

const modeOptions = computed<Array<{ value: TeamQuotaMode; icon: 'eye' | 'shield' | 'swap'; title: string; desc: string }>>(() => [
  {
    value: 'observe',
    icon: 'eye',
    title: t('teamQuota.modes.observe'),
    desc: t('teamQuota.modes.observeDesc')
  },
  {
    value: 'tail_guard',
    icon: 'shield',
    title: t('teamQuota.modes.tail_guard'),
    desc: t('teamQuota.modes.tailGuardDesc', { threshold: form.value.tail_guard_threshold_pct })
  },
  {
    value: 'equal',
    icon: 'swap',
    title: t('teamQuota.modes.equal'),
    desc: t('teamQuota.modes.equalDesc')
  }
])

const excludedSet = computed(() => new Set(form.value.excluded_user_ids))
const weightEntries = computed(() =>
  Object.entries(form.value.model_weights_override).sort((a, b) => a[0].localeCompare(b[0]))
)

function computedEffectiveShare(userID: number): number {
  if (excludedSet.value.has(userID)) return 0
  const custom = form.value.member_shares[userID]
  if (custom != null) return custom
  let fixedSum = 0
  let equalCnt = 0
  for (const u of users.value) {
    if (excludedSet.value.has(u.id)) continue
    if (form.value.member_shares[u.id] != null) {
      fixedSum += form.value.member_shares[u.id]
    } else {
      equalCnt++
    }
  }
  return equalCnt > 0 ? Math.max(0, 100 - fixedSum) / equalCnt : 0
}

function hydrate(res: Awaited<ReturnType<typeof adminTeamQuotaAPI.getConfig>>) {
  form.value = {
    ...res.config,
    model_weights_override: { ...(res.config.model_weights_override || {}) },
    member_shares: { ...(res.config.member_shares || {}) },
    excluded_user_ids: [...(res.config.excluded_user_ids || [])],
    protected_model_patterns: [...(res.config.protected_model_patterns || [])]
  }
  protectedPatternsText.value = form.value.protected_model_patterns.join(', ')
  accounts.value = res.accounts || []
  users.value = res.users || []
  overview.value = res.overview || null

  const map: Record<number, string> = {}
  for (const u of users.value) {
    const val = form.value.member_shares[u.id]
    map[u.id] = val != null ? String(val) : ''
  }
  shareInputMap.value = map
}

async function loadConfig() {
  try {
    const res = await adminTeamQuotaAPI.getConfig()
    hydrate(res)
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  }
}

function onShareInput(userID: number, raw: string) {
  shareInputMap.value[userID] = raw
  const trimmed = raw.trim()
  if (trimmed === '') {
    delete form.value.member_shares[userID]
    return
  }
  const num = Number(trimmed)
  if (Number.isFinite(num) && num >= 0 && num <= 100) {
    form.value.member_shares[userID] = num
  }
}

function toggleExcluded(userID: number, checked: boolean) {
  const next = new Set(form.value.excluded_user_ids)
  if (checked) {
    next.add(userID)
  } else {
    next.delete(userID)
  }
  form.value.excluded_user_ids = Array.from(next)
}

function addWeightOverride() {
  const m = newWeightModel.value.trim().toLowerCase()
  if (!m || !Number.isFinite(newWeightPct.value) || newWeightPct.value < 0) return
  form.value.model_weights_override[m] = Number(newWeightPct.value.toFixed(6))
  newWeightModel.value = ''
}

function removeWeightOverride(model: string) {
  delete form.value.model_weights_override[model]
}

function fillWeightsFromFit() {
  if (!overview.value?.fit) return
  for (const m of overview.value.fit.models) {
    if (!m.protected && m.fitted_pct_per_usd > 0) {
      form.value.model_weights_override[m.model] = Number(m.fitted_pct_per_usd.toFixed(6))
    }
  }
}

async function handleSave() {
  saving.value = true
  try {
    const patterns = protectedPatternsText.value
      .split(/[,\n]/)
      .map((s) => s.trim())
      .filter(Boolean)

    const res = await adminTeamQuotaAPI.updateConfig({
      enabled: form.value.enabled,
      mode: form.value.mode,
      account_id: form.value.account_id,
      rolling_cycles: form.value.rolling_cycles,
      tail_guard_threshold_pct: form.value.tail_guard_threshold_pct,
      tail_release_hours: form.value.tail_release_hours,
      max_borrow_advance_pct: form.value.max_borrow_advance_pct,
      protected_model_patterns: patterns,
      fallback_pct_per_usd: form.value.fallback_pct_per_usd,
      model_weights_override: form.value.model_weights_override,
      new_model_alert_usd: form.value.new_model_alert_usd,
      member_shares: form.value.member_shares,
      excluded_user_ids: form.value.excluded_user_ids,
      show_member_emails: form.value.show_member_emails,
      hard_block_when_no_fallback: form.value.hard_block_when_no_fallback
    })
    hydrate(res)
    appStore.showSuccess(t('admin.teamQuota.savedSuccess'))
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    saving.value = false
  }
}

async function handleResetEpoch() {
  if (!window.confirm(t('admin.teamQuota.epochResetConfirm'))) return
  resettingEpoch.value = true
  try {
    const res = await adminTeamQuotaAPI.resetEpoch({
      label: newEpochLabel.value.trim(),
      clear_weight_overrides: clearOverridesOnEpoch.value
    })
    hydrate(res)
    newEpochLabel.value = ''
    appStore.showSuccess(t('admin.teamQuota.epochResetSuccess'))
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    resettingEpoch.value = false
  }
}

async function handleRefreshNow() {
  refreshing.value = true
  try {
    overview.value = await adminTeamQuotaAPI.refresh()
    appStore.showSuccess(t('admin.teamQuota.refreshedSuccess'))
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  } finally {
    refreshing.value = false
  }
}

onMounted(() => {
  loadConfig()
})
</script>
