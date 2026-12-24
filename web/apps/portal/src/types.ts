import type { Wallet } from "@mtsec/api-client";

export type ToastSetter = (t: { tone: "info" | "success" | "warning" | "danger"; text: string } | null) => void;

export interface MemberTierInfo {
  id: string;
  name: string;
  name_en: string;
  badge_color?: string;
  min_spend_credits?: number;
  base_discount: number;
  group_discounts: Record<string, number>;
  rpm_limit?: number;
  max_concurrency?: number;
  max_api_keys?: number;
  swap_bonus_bps: number;
  perks?: string[];
}

export interface WalletTransaction {
  id: string;
  account_id: string;
  workspace_id: string;
  user_email: string;
  kind: string;
  bucket: string;
  delta_micro: number;
  balance_after_micro: number;
  reason: string;
  operator: string;
  created_at: string;
}

export interface ReadyChatModel {
  model_id: string;
  provider_name: string;
  tier: string;
  channel_id: string;
  embedded_core: boolean;
}

export interface PortalKeyItem {
  id: string;
  name: string;
  key_prefix: string;
  tier: string;
  allowed_models?: string[];
  quota_limit_micro?: number;
  rpm_limit: number;
  max_concurrency: number;
  revoked: boolean;
  created_at?: string;
}

export interface UsageLogItem {
  request_id: string;
  model: string;
  tier: string;
  ingress_protocol: string;
  usage: {
    input_tokens: number;
    cache_read_tokens: number;
    output_tokens: number;
  };
  breakdown: {
    total_micro: number;
    sharer_earning_micro: number;
    period_label: string;
  };
  ttft_ms: number;
  status_code: number;
  created_at?: string;
}

export interface SharerPayoutItem {
  id: string;
  request_id: string;
  edge_node_id: string;
  total_micro: number;
  sharer_micro: number;
  status: string;
  created_at?: string;
}

export interface OverviewData {
  account: { id: string; email: string; display_name: string; tier?: string };
  member_tier?: MemberTierInfo;
  all_member_tiers?: MemberTierInfo[];
  workspaces: Array<{ id: string; name: string; kind: string; enterprise_lock: boolean }>;
  wallet: Wallet;
  capabilities: Record<string, boolean>;
  api_keys_count: number;
  link_devices: Array<{ id: string; device_name: string; platform: string; active_workspace_id: string; revoked: boolean }>;
  my_shared_nodes: Array<{ node_id: string; models: string[]; active_streams: number; reputation_score: number; draining: boolean }>;
  recent_usage: UsageLogItem[];
  sharer_payouts: SharerPayoutItem[];
  transactions?: WalletTransaction[];
  ready_chat_models?: ReadyChatModel[];
}

export interface SharerPolicy {
  default_sharer_bps: number;
  credit_swap_bonus_bps: number;
  cooldown_hours: number;
}
