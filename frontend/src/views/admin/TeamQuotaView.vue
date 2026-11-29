<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- 顶部操作栏 -->
      <div class="card p-6">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="space-y-1">
            <h1 class="text-xl font-bold text-gray-900 dark:text-white">
              {{ t('admin.teamQuota.title') }}
            </h1>
            <p class="text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.teamQuota.description') }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <router-link to="/team-quota" class="btn btn-secondary btn-sm">
              {{ t('teamQuota.title') }}
            </router-link>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="refreshing"
              data-testid="admin-tq-refresh-btn"
              @click="handleRefreshNow"
            >
              {{ refreshing ? t('teamQuota.refreshing') : t('admin.teamQuota.refreshNow') }}
            </button>
            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="saving"
              data-testid="admin-tq-save-btn"
              @click="handleSave"
            >
              {{ saving ? t('common.saving') : t('admin.teamQuota.saveConfig') }}
            </button>
          </div>
        </div>

        <!-- 渐进式模式切换三卡 -->
        <div class="mt-6">
          <div class="mb-3 text-sm font-semibold text-gray-900 dark:text-white">
            {{ t('admin.teamQuota.modeSectionTitle') }}
          </div>
          <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
            <button
              v-for="opt in modeOptions"
              :key="opt.value"
              type="button"
              class="rounded-xl border p-4 text-left transition"
              :class="
                form.mode === opt.value
                  ? 'border-primary-500 bg-primary-50/70 ring-1 ring-primary-500 dark:border-primary-400 dark:bg-primary-950/30'
                  : 'border-gray-200 hover:border-gray-300 dark:border-dark-700 dark:hover:border-dark-600'
              "
              :data-testid="`mode-card-${opt.value}`"
              @click="form.mode = opt.value"
            >
              <div class="flex items-center justify-between">
                <span class="text-sm font-semibold text-gray-900 dark:text-white">{{ opt.title }}</span>
                <span
                  class="h-3.5 w-3.5 rounded-full border-2"
                  :class="
                    form.mode === opt.value
                      ? 'border-primary-600 bg-primary-600 dark:border-primary-400 dark:bg-primary-400'
                      : 'border-gray-300 dark:border-dark-500'
                  "
                ></span>
              </div>
              <p class="mt-1.5 text-xs text-gray-600 dark:text-gray-400">{{ opt.desc }}</p>
            </button>
          </div>
        </div>

        <!-- 总开关与隐私设置 -->
        <div class="mt-5 flex flex-wrap items-center gap-6 border-t border-gray-100 pt-4 dark:border-dark-700">
          <label class="inline-flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-800 dark:text-gray-200">
            <input v-model="form.enabled" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />
            <span>{{ t('admin.teamQuota.enabledLabel') }}</span>
          </label>
          <label class="inline-flex cursor-pointer items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="form.show_member_emails" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />
            <span>{{ t('admin.teamQuota.showMemberEmailsLabel') }}</span>
          </label>
        </div>
      </div>

      <!-- 订阅档位纪元管理（Pro 200 -> Pro 100 切换专用） -->
      <div class="card border-indigo-200/80 p-6 dark:border-indigo-800/60">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="space-y-1">
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.teamQuota.epochSectionTitle') }}
            </h2>
            <p class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.teamQuota.epochHint') }}
            </p>
          </div>
          <span
            class="inline-flex rounded-full bg-indigo-100 px-3 py-1 text-xs font-semibold text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300"
            data-testid="admin-current-epoch-badge"
          >
            {{ t('admin.teamQuota.epochCurrent', { epoch: form.current_epoch, label: form.epoch_label }) }}
          </span>
        </div>

        <div class="mt-4 flex flex-wrap items-end gap-3">
          <div class="min-w-[220px] flex-1">
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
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
          <label class="mb-2 inline-flex cursor-pointer items-center gap-2 text-xs text-gray-700 dark:text-gray-300">
            <input v-model="clearOverridesOnEpoch" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />
            <span>{{ t('admin.teamQuota.epochClearOverrides') }}</span>
          </label>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="resettingEpoch"
            data-testid="reset-epoch-btn"
            @click="handleResetEpoch"
          >
            {{ t('admin.teamQuota.epochResetBtn') }}
          </button>
        </div>
      </div>

      <!-- 阈值、账号与保底模型规则 -->
      <div class="card p-6">
        <h2 class="text-base font-semibold text-gray-900 dark:text-white">
          {{ t('admin.teamQuota.paramsSectionTitle') }}
        </h2>

        <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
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
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.tailGuardThreshold') }}
            </label>
            <input v-model.number="form.tail_guard_threshold_pct" type="number" min="1" max="100" step="1" class="input w-full" />
          </div>

          <div>
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.tailReleaseHours') }}
            </label>
            <input v-model.number="form.tail_release_hours" type="number" min="0" max="168" step="1" class="input w-full" />
          </div>

          <div>
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.maxBorrowAdvance') }}
            </label>
            <input v-model.number="form.max_borrow_advance_pct" type="number" min="0" max="100" step="1" class="input w-full" />
          </div>

          <div>
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.rollingCycles') }}
            </label>
            <input v-model.number="form.rolling_cycles" type="number" min="1" max="24" step="1" class="input w-full" />
          </div>

          <div>
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.fallbackWeight') }}
            </label>
            <input v-model.number="form.fallback_pct_per_usd" type="number" min="0.0001" step="0.01" class="input w-full" />
          </div>

          <div>
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.newModelAlertUsd') }}
            </label>
            <input v-model.number="form.new_model_alert_usd" type="number" min="1" step="1" class="input w-full" />
          </div>

          <div class="md:col-span-2">
            <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.teamQuota.protectedPatternsLabel') }}
            </label>
            <input
              v-model="protectedPatternsText"
              type="text"
              class="input w-full font-mono text-xs"
              placeholder="*-luna, *-luna-*, *-nano, *-mini"
            />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.teamQuota.protectedPatternsHint') }}
            </p>
          </div>
        </div>
      </div>

      <!-- 模型系数手动覆写 -->
      <div class="card p-6">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.teamQuota.weightsSectionTitle') }}
            </h2>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.teamQuota.weightsHint') }}
            </p>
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

        <div class="mt-4 flex flex-wrap items-end gap-2">
          <div class="min-w-[200px] flex-1">
            <label class="mb-1 block text-xs text-gray-600 dark:text-gray-400">{{ t('admin.teamQuota.addWeightModel') }}</label>
            <input v-model="newWeightModel" type="text" class="input w-full font-mono text-xs" placeholder="gpt-6.2-astra" />
          </div>
          <div class="w-40">
            <label class="mb-1 block text-xs text-gray-600 dark:text-gray-400">{{ t('admin.teamQuota.addWeightPct') }}</label>
            <input v-model.number="newWeightPct" type="number" min="0" step="0.005" class="input w-full text-xs" />
          </div>
          <button type="button" class="btn btn-secondary btn-sm" @click="addWeightOverride">
            {{ t('admin.teamQuota.addWeightBtn') }}
          </button>
        </div>

        <div v-if="weightEntries.length > 0" class="mt-4 flex flex-wrap gap-2">
          <div
            v-for="[model, weight] in weightEntries"
            :key="model"
            class="inline-flex items-center gap-2 rounded-lg border border-gray-200 bg-gray-50 px-3 py-1.5 font-mono text-xs dark:border-dark-700 dark:bg-dark-900/50"
          >
            <span class="font-medium text-gray-900 dark:text-white">{{ model }}</span>
            <span class="text-primary-600 dark:text-primary-400">{{ weight }}%/USD</span>
            <button
              type="button"
              class="text-gray-400 hover:text-rose-500"
              @click="removeWeightOverride(model)"
            >
              ×
            </button>
          </div>
        </div>
      </div>

      <!-- 车队成员份额与排除列表 -->
      <div class="card p-6">
        <h2 class="text-base font-semibold text-gray-900 dark:text-white">
          {{ t('admin.teamQuota.sharesSectionTitle') }}
        </h2>
        <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.teamQuota.sharesHint') }}
        </p>

        <div class="mt-4 overflow-x-auto rounded-xl border border-gray-200 dark:border-dark-700">
          <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
            <thead class="bg-gray-50/70 text-xs uppercase text-gray-500 dark:bg-dark-900/50 dark:text-gray-400">
              <tr>
                <th class="px-4 py-2.5 text-left font-medium">{{ t('admin.teamQuota.userCol') }}</th>
                <th class="px-4 py-2.5 text-left font-medium">{{ t('admin.teamQuota.roleCol') }}</th>
                <th class="px-4 py-2.5 text-left font-medium">{{ t('admin.teamQuota.customShareCol') }}</th>
                <th class="px-4 py-2.5 text-right font-medium">{{ t('admin.teamQuota.effectiveShareCol') }}</th>
                <th class="px-4 py-2.5 text-center font-medium">{{ t('admin.teamQuota.excludeCol') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
              <tr v-for="u in users" :key="u.id">
                <td class="px-4 py-2.5">
                  <div class="font-medium text-gray-900 dark:text-white">{{ u.username || u.email }}</div>
                  <div class="text-xs text-gray-400 dark:text-gray-500">{{ u.email }}</div>
                </td>
                <td class="px-4 py-2.5 text-xs text-gray-600 dark:text-gray-400">{{ u.role }}</td>
                <td class="px-4 py-2.5">
                  <input
                    :value="shareInputMap[u.id] ?? ''"
                    type="number"
                    min="0"
                    max="100"
                    step="1"
                    :disabled="excludedSet.has(u.id)"
                    :placeholder="t('admin.teamQuota.autoSharePlaceholder')"
                    class="input w-28 py-1 text-xs"
                    @input="onShareInput(u.id, ($event.target as HTMLInputElement).value)"
                  />
                </td>
                <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums text-gray-900 dark:text-gray-200">
                  {{ excludedSet.has(u.id) ? '—' : `${computedEffectiveShare(u.id).toFixed(1)}%` }}
                </td>
                <td class="px-4 py-2.5 text-center">
                  <input
                    type="checkbox"
                    class="h-4 w-4 rounded border-gray-300 text-primary-600"
                    :checked="excludedSet.has(u.id)"
                    @change="toggleExcluded(u.id, ($event.target as HTMLInputElement).checked)"
                  />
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

const modeOptions = computed<Array<{ value: TeamQuotaMode; title: string; desc: string }>>(() => [
  {
    value: 'observe',
    title: t('teamQuota.modes.observe'),
    desc: t('teamQuota.modes.observeDesc')
  },
  {
    value: 'tail_guard',
    title: t('teamQuota.modes.tail_guard'),
    desc: t('teamQuota.modes.tailGuardDesc', { threshold: form.value.tail_guard_threshold_pct })
  },
  {
    value: 'equal',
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
