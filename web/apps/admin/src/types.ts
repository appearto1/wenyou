export interface MarketplaceItem {
  id: string;
  package: string;
  name: string;
  category: "official_vendor" | "provider" | "middleware" | "agent" | "tools" | "page" | "privacy" | string;
  community: boolean;
  source: string;
  repo_url: string;
  icon?: string;
  icon_slug?: string;
  version: string;
  author: string;
  description: string;
  description_zh: string;
  default_base_url: string;
  default_wire: string;
  default_driver: string;
  providers?: string[];
  models: string[];
  target_scope: string;
  sharable: boolean;
  auth_mode: string;
  config_schema?: Record<string, unknown>;
  imported_to_cloud: boolean;
  users_count?: number;
  likes_count?: number;
}

export interface MarketplaceStats {
  total: number;
  community_count: number;
  imported_count: number;
  by_category: Record<string, number>;
  source: string;
  synced_at: string;
}

export interface RoutingGroup {
  id: string;
  name: string;
  tier: string;
  strategy: string;
  channel_ids: string[];
  nested_group_ids?: string[];
  description: string;
  enabled: boolean;
}

export interface IntentRule {
  id: string;
  name: string;
  description: string;
  keywords: string[];
  target_model: string;
  target_group: string;
  priority: number;
  enabled: boolean;
}

export interface IntentConfig {
  enabled: boolean;
  classifier_model: string;
  fallback_group: string;
  rules: IntentRule[];
}

export interface MiddlewareRule {
  id: string;
  package: string;
  name: string;
  description: string;
  hooks: string[];
  priority: number;
  enabled: boolean;
  options_json: string;
  invocations: number;
  avg_latency_ms: number;
  blocked_count: number;
}

export interface MaskingDetector {
  id: string;
  label: string;
  description: string;
  action: "mask" | "warn" | "block" | string;
  enabled: boolean;
}

export interface MaskingPolicy {
  enabled: boolean;
  fail_closed_503: boolean;
  detectors: MaskingDetector[];
  custom_words: string[];
  custom_regex: string[];
  never_mask: string[];
}

export interface MaskingHit {
  kind: string;
  preview: string;
  length: number;
  placeholder: string;
  action: string;
}

export interface MaskingAuditEntry {
  id: string;
  source: string;
  model: string;
  blocked: boolean;
  hits_count: number;
  hits: MaskingHit[];
  occurred_at: string;
}

export interface SearchProvider {
  id: string;
  name: string;
  engine: string;
  endpoint: string;
  keys_count: number;
  pick_mode: string;
  quota_used: number;
  quota_limit: number;
  priority: number;
  enabled: boolean;
  mcp_exposed: boolean;
}

export interface LibraryItem {
  id: string;
  kind: "mcp" | "skill" | "instruction" | "subagent" | string;
  name: string;
  description: string;
  command_or_ref: string;
  content: string;
  no_telemetry: boolean;
  enabled: boolean;
  updated_at?: string;
}

export interface GatewaySettings {
  listen_addr: string;
  enable_openai_chat: boolean;
  enable_openai_responses: boolean;
  enable_anthropic_messages: boolean;
  enable_gemini_protocol: boolean;
  enable_media_async: boolean;
  default_rpm: number;
  default_concurrency: number;
  daily_warmup_enabled: boolean;
  daily_warmup_times: string;
  zero_retention_privacy: boolean;
  telemetry_opt_out: boolean;
  otlp_enabled: boolean;
  otlp_endpoint: string;
  backup_provider: string;
  backup_target: string;
  registry_sync_hours: number;
}

export interface SharerSplitPolicy {
  enabled: boolean;
  default_sharer_bps: number;
  platform_fee_bps: number;
  credit_swap_bonus_bps: number;
  cooldown_hours: number;
  min_reputation_to_earn: number;
  promo_credits_blocked: boolean;
  model_split_overrides: Record<string, number>;
  updated_at?: string;
}

export interface TrafficHop {
  id: string;
  channel_name: string;
  provider: string;
  account_label: string;
  pool: string;
  node_kind: "official" | "economy" | "p2p_edge" | string;
  status_code: number;
  outcome: "success" | "rerouted" | "failed" | "anti_cheat" | "standby" | string;
  ttft_ms: number;
  quota_used_pct: number;
  quota_reset_hint: string;
  reputation?: number;
  error_summary?: string;
}

export interface TraceStep {
  stage: string;
  tone: "indigo" | "emerald" | "amber" | "rose" | "violet" | string;
  title: string;
  detail: string;
  latency_ms: number;
  hop_id?: string;
}

export interface ContextSegment {
  id: string;
  kind: "system" | "tools" | "skills" | "chat" | string;
  label: string;
  tokens: number;
  cached: boolean;
  insight?: string;
}

export interface TrafficTrace {
  id: string;
  request_id: string;
  created_at: string;
  tenant_email: string;
  tenant_name: string;
  tenant_tier: "normal" | "vip" | "svip" | string;
  client_app: string;
  client_ip_masked: string;
  api_key_prefix: string;
  model: string;
  resolved_model: string;
  modality: string;
  ingress_protocol: string;
  pool: string;
  status_code: number;
  outcome: "success" | "rerouted" | "error" | "anti_cheat" | string;
  rerouted: boolean;
  reroute_count: number;
  agent_error: boolean;
  anti_cheat_flagged: boolean;
  gateway_ms: number;
  masking_ms: number;
  middleware_ms: number;
  routing_ms: number;
  forward_ms: number;
  ttft_ms: number;
  total_ms: number;
  masking_hits: number;
  masking_summary?: string;
  middlewares_applied: string[];
  summary_line: string;
  raw_error?: string;
  hops: TrafficHop[];
  steps: TraceStep[];
  context_limit: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  cache_hit_pct: number;
  context_segments: ContextSegment[];
  list_price_micro: number;
  tier_discount_mult: number;
  billed_micro: number;
  upstream_cost_micro: number;
  sharer_earning_micro: number;
  platform_margin_micro: number;
  privacy_zero_plaintext: boolean;
}

export interface TrafficOverview {
  total_requests: number;
  success_count: number;
  rerouted_count: number;
  error_count: number;
  agent_visible_errors: number;
  anti_cheat_blocked: number;
  avg_gateway_ms: number;
  avg_ttft_ms: number;
  avg_cache_hit_pct: number;
  total_revenue_micro: number;
  total_margin_micro: number;
  total_masking_hits: number;
  pool_counts: Record<string, number>;
}

export interface ProviderAccount {
  id: string;
  name: string;
  account_label?: string;
  driver_id: string;
  tier: string;
  wire_protocol: string;
  base_url: string;
  proxy_url?: string;
  has_api_key: boolean;
  credential_hint?: string;
  plugin_id?: string;
  plugin_package?: string;
  provider_name?: string;
  provider_icon?: string;
  provider_icon_slug?: string;
  auth_type?: "oauth" | "device_code" | "api_key" | "cookie" | "local" | string;
  auth_status?: "authenticated" | "configured" | "expiring" | "expired" | string;
  auth_identity?: string;
  auth_region?: string;
  token_expires_at?: string;
  extra_config?: Record<string, unknown>;
  model_mappings?: Record<string, string>;
  priority: number;
  weight: number;
  max_concurrency: number;
  daily_warmup: boolean;
  quota_window_hours: number;
  quota_used_pct: number;
  enabled: boolean;
  created_at?: string;
}

export interface MountedProvider {
  plugin_id: string;
  package: string;
  name: string;
  icon?: string;
  icon_slug?: string;
  category: string;
  auth_mode: "oauth" | "api_key" | "local" | string;
  pool_strategy: string;
  daily_warmup: boolean;
  auto_sync_models: boolean;
  plugin_options?: Record<string, unknown>;
  models: string[];
  default_base_url: string;
  default_wire: string;
  description_zh: string;
  users_count?: number;
  mounted_at?: string;
}

export interface MountedProviderView {
  provider: MountedProvider;
  accounts: ProviderAccount[];
  active_count: number;
  oauth_count: number;
  api_key_count: number;
  avg_quota_used: number;
}

export interface ProviderWorkbenchSummary {
  mounted_providers: number;
  total_accounts: number;
  active_accounts: number;
  oauth_accounts: number;
  api_key_accounts: number;
  warmup_accounts: number;
  models_covered: number;
}

export interface PluginAuthPrompt {
  key: string;
  type: "text" | "select" | string;
  message: string;
  placeholder?: string;
  required?: boolean;
  options?: { value: string; label: string; hint?: string }[];
}

export interface PluginOptionDef {
  key: string;
  label: string;
  label_en?: string;
  description: string;
  description_en?: string;
  default: boolean;
  filters_models?: boolean;
}

export interface PluginAuthMethod {
  index: number;
  type: "oauth" | "api" | string;
  label: string;
  placeholder?: string;
  prompts?: PluginAuthPrompt[];
  has_authorize: boolean;
}

export interface PluginAuthProviderInfo {
  id: string;
  name: string;
  base_url: string;
  models: string[];
  capabilities?: Record<string, boolean>;
  options?: PluginOptionDef[];
  methods: PluginAuthMethod[];
}

export interface ErrorDiagnosis {
  code: string;
  title: string;
  detail: string;
  suggestion: string;
  action_hint?: string;
}

export interface PluginInspectResult {
  package?: string;
  version?: string;
  builtin_api_key_only?: boolean;
  providers: PluginAuthProviderInfo[];
}

export interface RealPluginAuthSession {
  session_id: string;
  status: "pending" | "authorized" | "failed" | "expired" | string;
  mode: "auto" | "code" | "instant" | string;
  url: string;
  instructions: string;
  provider_id: string;
  provider_name: string;
  error?: string;
  channel?: ProviderAccount;
  providers?: MountedProviderView[];
  summary?: ProviderWorkbenchSummary;
}

export interface Tier1KernelPlugin {
  id: string;
  kind: string;
  requires: string[];
  started: boolean;
}

export interface MagpieCoreConfig {
  mode: "embedded" | "external" | string;
  endpoint_url: string;
  managed_port: number;
  binary_path: string;
  data_dir?: string;
  gateway_key?: string;
  release_feed_url?: string;
  release_repo: string;
  download_mirror?: string;
  auto_sync_models: boolean;
}

export interface EmbeddedMagpiePluginSummary {
  spec: string;
  provides: string[];
  files: number;
}

export interface EmbeddedMagpieProviderSummary {
  id: string;
  name: string;
  api: string;
  signed_in: boolean;
  models_count: number;
  models: string[];
}

export interface MagpieCoreStatus {
  config: MagpieCoreConfig;
  healthy: boolean;
  running: boolean;
  managed_pid?: number;
  installed_version: string;
  binary_exists: boolean;
  bun_ready?: boolean;
  can_rollback: boolean;
  latest_version?: string;
  latest_release_url?: string;
  latest_asset_name?: string;
  latest_sha256?: string;
  latest_notes?: string;
  latency_ms: number;
  models_count: number;
  models: string[];
  embedded_plugins?: EmbeddedMagpiePluginSummary[];
  embedded_providers?: EmbeddedMagpieProviderSummary[];
  last_error?: string;
  checked_at?: string;
}

export interface InstalledMagpiePkg {
  package: string;
  version: string;
  dir: string;
  kind: string;
  loaded: boolean;
  has_middleware: boolean;
  providers: {
    id: string;
    name: string;
    models_count: number;
    capabilities?: Record<string, boolean>;
  }[];
}

export interface KernelSnapshot {
  tier1_plugins: Tier1KernelPlugin[];
  plugin_host: {
    healthy: boolean;
    runtime?: string;
    node_version?: string;
    latency_ms?: number;
    installed_magpie_count?: number;
    error?: string;
  };
  installed_plugins: InstalledMagpiePkg[];
  magpie_core: MagpieCoreStatus | null;
  vault_path: string;
  role: string;
}

export type ToastSetter = (t: { tone: "info" | "success" | "warning" | "danger"; text: string } | null) => void;
