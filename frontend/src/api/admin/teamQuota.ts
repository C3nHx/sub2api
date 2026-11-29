/**
 * 管理端「车队额度」策略配置、纪元管理与成员配额 API 模块
 */

import { apiClient } from '../client'
import type {
  TeamQuotaMode,
  TeamQuotaOverviewResponse,
  TeamQuotaTransfer,
  TeamQuotaTransferKind
} from '../teamQuota'

export interface TeamQuotaConfig {
  enabled: boolean
  mode: TeamQuotaMode
  account_id: number
  current_epoch: number
  epoch_label: string
  epoch_started_at?: string | null
  last_plan_type?: string
  rolling_cycles: number
  tail_guard_threshold_pct: number
  tail_release_hours: number
  max_borrow_advance_pct: number
  protected_model_patterns: string[]
  fallback_pct_per_usd: number
  model_weights_override: Record<string, number>
  new_model_alert_usd: number
  member_shares: Record<number, number>
  excluded_user_ids: number[]
  show_member_emails: boolean
  hard_block_when_no_fallback: boolean
}

export interface TeamQuotaAccountOption {
  id: number
  name: string
  plan_type: string
  status: string
  schedulable: boolean
}

export interface TeamQuotaMemberUser {
  id: number
  email: string
  username: string
  role: string
  status: string
}

export interface TeamQuotaAdminConfigResponse {
  config: TeamQuotaConfig
  resolved_account_id: number
  accounts: TeamQuotaAccountOption[]
  users: TeamQuotaMemberUser[]
  overview?: TeamQuotaOverviewResponse | null
}

export interface UpdateTeamQuotaConfigPayload {
  enabled?: boolean
  mode?: TeamQuotaMode
  account_id?: number
  epoch_label?: string
  rolling_cycles?: number
  tail_guard_threshold_pct?: number
  tail_release_hours?: number
  max_borrow_advance_pct?: number
  protected_model_patterns?: string[]
  fallback_pct_per_usd?: number
  model_weights_override?: Record<string, number>
  new_model_alert_usd?: number
  member_shares?: Record<number, number>
  excluded_user_ids?: number[]
  show_member_emails?: boolean
  hard_block_when_no_fallback?: boolean
}

export interface ResetTeamQuotaEpochPayload {
  label?: string
  clear_weight_overrides?: boolean
}

export interface AdminAdjustTeamQuotaTransferPayload {
  from_user_id: number
  to_user_id: number
  amount_pct: number
  kind: TeamQuotaTransferKind
  note?: string
}

export async function getConfig(): Promise<TeamQuotaAdminConfigResponse> {
  const { data } = await apiClient.get<TeamQuotaAdminConfigResponse>('/admin/team-quota/config')
  return data
}

export async function updateConfig(payload: UpdateTeamQuotaConfigPayload): Promise<TeamQuotaAdminConfigResponse> {
  const { data } = await apiClient.put<TeamQuotaAdminConfigResponse>('/admin/team-quota/config', payload)
  return data
}

export async function resetEpoch(payload: ResetTeamQuotaEpochPayload): Promise<TeamQuotaAdminConfigResponse> {
  const { data } = await apiClient.post<TeamQuotaAdminConfigResponse>('/admin/team-quota/epoch/reset', payload)
  return data
}

export async function refresh(): Promise<TeamQuotaOverviewResponse> {
  const { data } = await apiClient.post<TeamQuotaOverviewResponse>('/admin/team-quota/refresh')
  return data
}

export async function adjustTransfer(payload: AdminAdjustTeamQuotaTransferPayload): Promise<TeamQuotaTransfer> {
  const { data } = await apiClient.post<TeamQuotaTransfer>('/admin/team-quota/transfers/adjust', payload)
  return data
}

export const adminTeamQuotaAPI = {
  getConfig,
  updateConfig,
  resetEpoch,
  refresh,
  adjustTransfer
}

export default adminTeamQuotaAPI
