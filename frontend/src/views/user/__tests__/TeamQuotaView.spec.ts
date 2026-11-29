import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zhCommon from '@/i18n/locales/zh/common'
import zhTeamQuota from '@/i18n/locales/zh/teamQuota'
import TeamQuotaView from '../TeamQuotaView.vue'

const mockOverview = {
  enabled: true,
  mode: 'equal' as const,
  tail_guard_threshold_pct: 60,
  tail_guard_active: false,
  protected_model_patterns: ['*-luna', '*-mini'],
  max_borrow_advance_pct: 15,
  is_admin: false,
  account: {
    id: 17,
    name: 'Pro 100',
    plan_type: 'pro',
    status: 'active',
    schedulable: true,
    used_7d_percent: 42.5,
    reset_7d_at: '2026-12-06T00:00:00Z',
    remaining_7d_seconds: 172800,
    window_7d_minutes: 10080,
    window_7d_valid: true,
    five_hour_active: false,
    used_5h_percent: 0,
    remaining_5h_seconds: 0,
    window_5h_minutes: 0,
    updated_at: '2026-12-04T00:00:00Z',
    cycle_key: '2026-12-06T00:00Z',
    cycle_started_at: '2026-11-29T00:00:00Z'
  },
  me: {
    user_id: 2,
    display_name: 'Bob',
    email: 'bob@example.com',
    role: 'user',
    is_me: true,
    excluded: false,
    base_share_pct: 20,
    net_transfer_pct: 0,
    loan_carryover_pct: 0,
    effective_limit_pct: 20,
    cycle_used_pct: 6.5,
    remaining_pct: 13.5,
    cycle_total_cost: 80,
    cycle_requests: 120,
    cycle_tokens: 500000,
    today_total_cost: 12,
    today_requests: 15,
    today_tokens: 80000,
    share_idle_enabled: false,
    reserve_pct: 5,
    idle_contribution_pct: 0,
    is_over_cap: false,
    is_restricted_now: false,
    models: []
  },
  members: [
    {
      user_id: 1,
      display_name: 'Alice',
      email: 'alice@example.com',
      role: 'admin',
      is_me: false,
      excluded: false,
      base_share_pct: 20,
      net_transfer_pct: 0,
      loan_carryover_pct: 0,
      effective_limit_pct: 20,
      cycle_used_pct: 18,
      remaining_pct: 2,
      cycle_total_cost: 220,
      cycle_requests: 300,
      cycle_tokens: 1500000,
      today_total_cost: 30,
      today_requests: 40,
      today_tokens: 200000,
      share_idle_enabled: false,
      reserve_pct: 5,
      idle_contribution_pct: 0,
      is_over_cap: false,
      is_restricted_now: false,
      models: [
        { model: 'gpt-6.2-astra', requests: 200, tokens: 1200000, total_cost: 200, estimated_pct: 18, protected: false }
      ]
    },
    {
      user_id: 2,
      display_name: 'Bob',
      email: 'bob@example.com',
      role: 'user',
      is_me: true,
      excluded: false,
      base_share_pct: 20,
      net_transfer_pct: 0,
      loan_carryover_pct: 0,
      effective_limit_pct: 20,
      cycle_used_pct: 6.5,
      remaining_pct: 13.5,
      cycle_total_cost: 80,
      cycle_requests: 120,
      cycle_tokens: 500000,
      today_total_cost: 12,
      today_requests: 15,
      today_tokens: 80000,
      share_idle_enabled: false,
      reserve_pct: 5,
      idle_contribution_pct: 0,
      is_over_cap: false,
      is_restricted_now: false,
      models: []
    }
  ],
  idle_pool: {
    tail_release_active: false,
    tail_release_hours: 24,
    sharing_members: 0,
    total_pool_pct: 0,
    used_pool_pct: 0,
    remaining_pool_pct: 0
  },
  pending_incoming: [
    {
      id: 99,
      cycle_key: '2026-12-06T00:00Z',
      from_user_id: 2,
      to_user_id: 1,
      from_label: 'Bob',
      to_label: 'Alice',
      amount_pct: 5,
      kind: 'loan' as const,
      status: 'pending' as const,
      initiated_by: 1,
      note: '借 5%',
      created_at: '2026-12-04T01:00:00Z',
      updated_at: '2026-12-04T01:00:00Z'
    }
  ],
  transfers: [],
  fit: {
    epoch_id: 2,
    epoch_label: 'Pro 100',
    rolling_cycles: 6,
    total_cycles_in_epoch: 1,
    used_cycles: 1,
    interval_count: 8,
    global_r2: 0.9812,
    estimated_full_cycle_usd: 720,
    models: [
      {
        model: 'gpt-6.2-astra',
        pct_per_usd: 0.14,
        usd_per_1pct: 7.14,
        fitted_pct_per_usd: 0.14,
        effective_source: 'fitted' as const,
        total_spend_usd: 280,
        intervals: 8,
        confidence: 'high' as const,
        protected: false
      }
    ],
    cycles: [],
    uncalibrated_models: [
      { model: 'gpt-7-preview', cycle_spend_usd: 35, fallback_pct_per_usd: 0.08 }
    ],
    computed_at: '2026-12-04T01:00:00Z'
  },
  generated_at: '2026-12-04T01:00:00Z'
}

const mockGetOverview = vi.fn()
const mockRefresh = vi.fn()
const mockRespondTransfer = vi.fn()
const mockUpdateSharePref = vi.fn()
const mockCreateTransfer = vi.fn()
const mockShowSuccess = vi.fn()
const mockShowError = vi.fn()

vi.mock('@/api', () => ({
  teamQuotaAPI: {
    getOverview: (...args: any[]) => mockGetOverview(...args),
    refresh: (...args: any[]) => mockRefresh(...args),
    respondTransfer: (...args: any[]) => mockRespondTransfer(...args),
    updateSharePreference: (...args: any[]) => mockUpdateSharePref(...args),
    createTransfer: (...args: any[]) => mockCreateTransfer(...args)
  }
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    showSuccess: mockShowSuccess,
    showError: mockShowError
  })
}))

const i18n = createI18n({
  legacy: false,
  locale: 'zh',
  messages: {
    zh: {
      ...zhCommon,
      teamQuota: zhTeamQuota
    }
  }
})

describe('User TeamQuotaView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockGetOverview.mockResolvedValue(mockOverview)
    mockRespondTransfer.mockResolvedValue({})
    mockUpdateSharePref.mockResolvedValue(undefined)
  })

  it('渲染 7d 总池、待审批借调横幅，并支持同意借调与查看拟合告警', async () => {
    const wrapper = mount(TeamQuotaView, {
      global: {
        plugins: [i18n],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          RouterLink: { template: '<a><slot /></a>' }
        }
      }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="team-quota-7d-percent"]').text()).toContain('42.5%')
    expect(wrapper.find('[data-testid="pending-incoming-banner"]').exists()).toBe(true)

    await wrapper.find('[data-testid="accept-transfer-99"]').trigger('click')
    await flushPromises()
    expect(mockRespondTransfer).toHaveBeenCalledWith(99, { action: 'accept' })

    // 切换到消耗系数拟合 Tab 并校验未标定新模型告警
    await wrapper.find('[data-testid="tab-fit"]').trigger('click')
    expect(wrapper.find('[data-testid="uncalibrated-models-alert"]').text()).toContain('gpt-7-preview')
  })
})
