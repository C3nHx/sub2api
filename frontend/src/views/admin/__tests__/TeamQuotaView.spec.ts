import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zhCommon from '@/i18n/locales/zh/common'
import zhTeamQuota from '@/i18n/locales/zh/teamQuota'
import zhAdminTeamQuota from '@/i18n/locales/zh/admin/teamQuota'
import AdminTeamQuotaView from '../TeamQuotaView.vue'

const mockAdminRes = {
  config: {
    enabled: true,
    mode: 'observe' as const,
    account_id: 0,
    current_epoch: 1,
    epoch_label: 'Pro 200',
    rolling_cycles: 6,
    tail_guard_threshold_pct: 60,
    tail_release_hours: 24,
    max_borrow_advance_pct: 15,
    protected_model_patterns: ['*-luna', '*-mini'],
    fallback_pct_per_usd: 0.08,
    model_weights_override: {},
    new_model_alert_usd: 15,
    member_shares: {},
    excluded_user_ids: [],
    show_member_emails: true,
    hard_block_when_no_fallback: false
  },
  resolved_account_id: 17,
  accounts: [{ id: 17, name: 'Pro 100', plan_type: 'pro', status: 'active', schedulable: true }],
  users: [
    { id: 1, email: 'a@local', username: 'Alice', role: 'admin', status: 'active' },
    { id: 2, email: 'b@local', username: 'Bob', role: 'user', status: 'active' }
  ],
  overview: null
}

const mockGetConfig = vi.fn()
const mockUpdateConfig = vi.fn()
const mockResetEpoch = vi.fn()
const mockRefresh = vi.fn()
const mockShowSuccess = vi.fn()
const mockShowError = vi.fn()

vi.mock('@/api/admin', () => ({
  adminTeamQuotaAPI: {
    getConfig: (...args: any[]) => mockGetConfig(...args),
    updateConfig: (...args: any[]) => mockUpdateConfig(...args),
    resetEpoch: (...args: any[]) => mockResetEpoch(...args),
    refresh: (...args: any[]) => mockRefresh(...args)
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
      teamQuota: zhTeamQuota,
      admin: {
        ...zhAdminTeamQuota
      }
    }
  }
})

describe('Admin TeamQuotaView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockGetConfig.mockResolvedValue(mockAdminRes)
    mockUpdateConfig.mockResolvedValue({
      ...mockAdminRes,
      config: { ...mockAdminRes.config, mode: 'tail_guard' }
    })
    mockResetEpoch.mockResolvedValue({
      ...mockAdminRes,
      config: { ...mockAdminRes.config, current_epoch: 2, epoch_label: 'Pro 100' }
    })
    vi.spyOn(window, 'confirm').mockReturnValue(true)
  })

  it('支持切换保护模式保存与一键开启 Pro 100 新纪元', async () => {
    const wrapper = mount(AdminTeamQuotaView, {
      global: {
        plugins: [i18n],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          RouterLink: { template: '<a><slot /></a>' }
        }
      }
    })
    await flushPromises()

    await wrapper.find('[data-testid="mode-card-tail_guard"]').trigger('click')
    await wrapper.find('[data-testid="admin-tq-save-btn"]').trigger('click')
    await flushPromises()

    expect(mockUpdateConfig).toHaveBeenCalledWith(
      expect.objectContaining({ mode: 'tail_guard' })
    )

    await wrapper.find('[data-testid="epoch-label-input"]').setValue('Pro 100')
    await wrapper.find('[data-testid="reset-epoch-btn"]').trigger('click')
    await flushPromises()

    expect(mockResetEpoch).toHaveBeenCalledWith({
      label: 'Pro 100',
      clear_weight_overrides: true
    })
    expect(wrapper.find('[data-testid="admin-current-epoch-badge"]').text()).toContain('#2')
  })
})
