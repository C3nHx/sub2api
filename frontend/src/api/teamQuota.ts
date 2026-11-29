/**
 * 用户端「车队额度」API 模块（实时额度看板、滚动纪元拟合、P2P 赠送/借调与闲置共享）
 */

import { apiClient } from './client'

export type TeamQuotaMode = 'observe' | 'tail_guard' | 'equal'
export type TeamQuotaTransferKind = 'gift' | 'loan'
export type TeamQuotaTransferStatus = 'pending' | 'accepted' | 'rejected' | 'cancelled'

export interface TeamQuotaAccountView {
  id: number
  name: string
  plan_type: string
  status: string
  schedulable: boolean
  used_7d_percent: number
  reset_7d_at?: string | null
  remaining_7d_seconds: number
  window_7d_minutes: number
  window_7d_valid: boolean
  five_hour_active: boolean
  used_5h_percent: number
  reset_5h_at?: string | null
  remaining_5h_seconds: number
  window_5h_minutes: number
  updated_at?: string | null
  cycle_key: string
  cycle_started_at: string
}

export interface TeamQuotaModelBreakdown {
  model: string
  requests: number
  tokens: number
  total_cost: number
  estimated_pct: number
  protected: boolean
}

export interface TeamQuotaMemberRow {
  user_id: number
  display_name: string
  email?: string
  role: string
  is_me: boolean
  excluded: boolean
  base_share_pct: number
  net_transfer_pct: number
  loan_carryover_pct: number
  effective_limit_pct: number
  cycle_used_pct: number
  remaining_pct: number
  cycle_total_cost: number
  cycle_requests: number
  cycle_tokens: number
  today_total_cost: number
  today_requests: number
  today_tokens: number
  share_idle_enabled: boolean
  reserve_pct: number
  idle_contribution_pct: number
  is_over_cap: boolean
  is_restricted_now: boolean
  models: TeamQuotaModelBreakdown[]
}

export interface TeamQuotaIdlePoolSummary {
  tail_release_active: boolean
  tail_release_hours: number
  sharing_members: number
  total_pool_pct: number
  used_pool_pct: number
  remaining_pool_pct: number
}

export interface TeamQuotaTransfer {
  id: number
  cycle_key: string
  from_user_id: number
  to_user_id: number
  from_label?: string
  to_label?: string
  amount_pct: number
  kind: TeamQuotaTransferKind
  status: TeamQuotaTransferStatus
  initiated_by: number
  repay_cycle_key?: string
  note?: string
  created_at: string
  updated_at: string
  responded_at?: string | null
}

export interface TeamQuotaFitModelResult {
  model: string
  pct_per_usd: number
  usd_per_1pct: number
  fitted_pct_per_usd: number
  effective_source: 'override' | 'fitted' | 'fallback' | 'protected'
  total_spend_usd: number
  intervals: number
  confidence: 'high' | 'medium' | 'low' | 'protected'
  protected: boolean
}

export interface TeamQuotaFitCycleSummary {
  cycle_key: string
  epoch_id: number
  plan_type: string
  start_at: string
  reset_at: string
  sample_count: number
  start_pct: number
  end_pct: number
  delta_pct: number
  total_spend_usd: number
  est_full_cycle_usd: number
  r2?: number | null
  used_in_fit: boolean
}

export interface TeamQuotaUncalibratedModel {
  model: string
  cycle_spend_usd: number
  fallback_pct_per_usd: number
}

export interface TeamQuotaFitReport {
  epoch_id: number
  epoch_label: string
  rolling_cycles: number
  total_cycles_in_epoch: number
  used_cycles: number
  interval_count: number
  global_r2?: number | null
  estimated_full_cycle_usd: number
  models: TeamQuotaFitModelResult[]
  cycles: TeamQuotaFitCycleSummary[]
  uncalibrated_models: TeamQuotaUncalibratedModel[]
  protected_model_drift_warning?: string
  computed_at: string
}

export interface TeamQuotaOverviewResponse {
  enabled: boolean
  mode: TeamQuotaMode
  tail_guard_threshold_pct: number
  tail_guard_active: boolean
  protected_model_patterns: string[]
  max_borrow_advance_pct: number
  is_admin: boolean
  account?: TeamQuotaAccountView | null
  me?: TeamQuotaMemberRow | null
  members: TeamQuotaMemberRow[]
  idle_pool: TeamQuotaIdlePoolSummary
  pending_incoming: TeamQuotaTransfer[]
  transfers: TeamQuotaTransfer[]
  fit?: TeamQuotaFitReport | null
  generated_at: string
}

export interface CreateTeamQuotaTransferPayload {
  direction: 'send' | 'request'
  target_user_id: number
  amount_pct: number
  kind: TeamQuotaTransferKind
  note?: string
}

export interface RespondTeamQuotaTransferPayload {
  action: 'accept' | 'reject' | 'cancel'
}

export interface UpdateTeamQuotaSharePrefPayload {
  share_idle_enabled: boolean
  reserve_pct: number
}

export async function getOverview(): Promise<TeamQuotaOverviewResponse> {
  const { data } = await apiClient.get<TeamQuotaOverviewResponse>('/user/team-quota/overview')
  return data
}

export async function refresh(): Promise<TeamQuotaOverviewResponse> {
  const { data } = await apiClient.post<TeamQuotaOverviewResponse>('/user/team-quota/refresh')
  return data
}

export async function createTransfer(payload: CreateTeamQuotaTransferPayload): Promise<TeamQuotaTransfer> {
  const { data } = await apiClient.post<TeamQuotaTransfer>('/user/team-quota/transfers', payload)
  return data
}

export async function respondTransfer(
  id: number,
  payload: RespondTeamQuotaTransferPayload
): Promise<TeamQuotaTransfer> {
  const { data } = await apiClient.post<TeamQuotaTransfer>(`/user/team-quota/transfers/${id}/respond`, payload)
  return data
}

export async function updateSharePreference(payload: UpdateTeamQuotaSharePrefPayload): Promise<void> {
  await apiClient.put('/user/team-quota/share-preference', payload)
}

export const teamQuotaAPI = {
  getOverview,
  refresh,
  createTransfer,
  respondTransfer,
  updateSharePreference
}

export default teamQuotaAPI
