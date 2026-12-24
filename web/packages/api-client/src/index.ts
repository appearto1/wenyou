export interface Wallet {
  workspace_id: string;
  permanent_micro: number;
  promo_micro: number;
  reserved_micro: number;
  pending_earnings_micro: number;
  available_earnings_micro: number;
}

export interface PluginManifest {
  id: string;
  name: string;
  version: string;
  description: string;
  author: string;
  kind: string;
  target_scope: string;
  sharable: boolean;
  entrypoint: string;
  models?: string[];
  config_schema?: Record<string, unknown>;
  artifact_sha256: string;
  signature: string;
  killed?: boolean;
  trust: "builtin" | "cloud_signed" | "dev_unsigned";
}

export async function apiRequest<T>(
  baseUrl: string,
  path: string,
  opts: { method?: string; token?: string; adminToken?: string; body?: unknown } = {}
): Promise<T> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (opts.token) headers["Authorization"] = `Bearer ${opts.token}`;
  if (opts.adminToken) headers["X-Admin-Token"] = opts.adminToken;

  const res = await fetch(`${baseUrl.replace(/\/+$/, "")}${path}`, {
    method: opts.method || "GET",
    headers,
    body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data?.error?.message || data?.error || `HTTP ${res.status}`);
  }
  return data as T;
}
