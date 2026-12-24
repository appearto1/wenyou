import React, { useEffect } from "react";
import { Check, Copy, X } from "lucide-react";

export { OwlayLogo, OwlayTopologyAnimation, type OwlayVariant } from "./OwlayBrand";

/** 安全格式化整数微积分（1 积分 = 1,000,000 微积分），彻底杜绝 JS 浮点误差 */
export function formatMicroCredits(micro: number | undefined | null, decimals = 4): string {
  const safe = Math.trunc(Number(micro || 0));
  const neg = safe < 0;
  const abs = Math.abs(safe);
  const whole = Math.floor(abs / 1_000_000);
  const frac = String(abs % 1_000_000).padStart(6, "0").slice(0, decimals);
  return `${neg ? "-" : ""}${whole.toLocaleString()}.${frac}`;
}

export function formatTokens(n: number | undefined | null): string {
  const v = Number(n || 0);
  if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(2)}M`;
  if (v >= 1_000) return `${(v / 1_000).toFixed(1)}K`;
  return String(v);
}

export function Badge({
  children,
  tone = "neutral",
  dot = false,
}: {
  children: React.ReactNode;
  tone?: "neutral" | "emerald" | "amber" | "rose" | "sky" | "violet" | "indigo";
  dot?: boolean;
}) {
  const cls: Record<string, string> = {
    neutral: "bg-slate-100 text-slate-700 border-slate-200 dark:bg-slate-800/80 dark:text-slate-200 dark:border-slate-700",
    emerald: "bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/60 dark:text-emerald-300 dark:border-emerald-800/70",
    amber: "bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/60 dark:text-amber-300 dark:border-amber-800/70",
    rose: "bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-950/60 dark:text-rose-300 dark:border-rose-800/70",
    sky: "bg-sky-50 text-sky-700 border-sky-200 dark:bg-sky-950/60 dark:text-sky-300 dark:border-sky-800/70",
    violet: "bg-violet-50 text-violet-700 border-violet-200 dark:bg-violet-950/60 dark:text-violet-300 dark:border-violet-800/70",
    indigo: "bg-indigo-50 text-indigo-700 border-indigo-200 dark:bg-indigo-950/60 dark:text-indigo-300 dark:border-indigo-800/70",
  };
  const dotCls: Record<string, string> = {
    neutral: "bg-slate-400",
    emerald: "bg-emerald-500",
    amber: "bg-amber-500",
    rose: "bg-rose-500",
    sky: "bg-sky-500",
    violet: "bg-violet-500",
    indigo: "bg-indigo-500",
  };
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium whitespace-nowrap ${cls[tone]}`}>
      {dot && <span className={`h-1.5 w-1.5 rounded-full ${dotCls[tone]}`} />}
      {children}
    </span>
  );
}

export function Card({
  title,
  subtitle,
  action,
  children,
  className = "",
}: {
  title?: string;
  subtitle?: string;
  action?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <section
      className={`rounded-2xl border border-slate-200/90 bg-white p-6 shadow-[0_1px_2px_rgba(15,23,42,0.04)] transition dark:border-slate-800 dark:bg-slate-900/90 ${className}`}
    >
      {(title || action) && (
        <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            {title && <h2 className="text-[15px] font-semibold tracking-tight text-slate-900 dark:text-slate-50">{title}</h2>}
            {subtitle && <p className="mt-1 text-xs leading-relaxed text-slate-500 dark:text-slate-400">{subtitle}</p>}
          </div>
          {action && <div className="shrink-0">{action}</div>}
        </div>
      )}
      {children}
    </section>
  );
}

export function StatCard({
  label,
  value,
  hint,
  icon,
  tone = "indigo",
}: {
  label: string;
  value: string;
  hint?: string;
  icon?: React.ReactNode;
  tone?: "indigo" | "emerald" | "sky" | "violet" | "amber" | "rose";
}) {
  const iconBg: Record<string, string> = {
    indigo: "bg-indigo-50 text-indigo-600 dark:bg-indigo-950/70 dark:text-indigo-300",
    emerald: "bg-emerald-50 text-emerald-600 dark:bg-emerald-950/70 dark:text-emerald-300",
    sky: "bg-sky-50 text-sky-600 dark:bg-sky-950/70 dark:text-sky-300",
    violet: "bg-violet-50 text-violet-600 dark:bg-violet-950/70 dark:text-violet-300",
    amber: "bg-amber-50 text-amber-600 dark:bg-amber-950/70 dark:text-amber-300",
    rose: "bg-rose-50 text-rose-600 dark:bg-rose-950/70 dark:text-rose-300",
  };
  return (
    <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-slate-800 dark:bg-slate-900/90">
      <div className="flex items-start justify-between gap-3">
        <div className="text-xs font-medium text-slate-500 dark:text-slate-400">{label}</div>
        {icon && <div className={`flex h-8 w-8 items-center justify-center rounded-xl ${iconBg[tone]}`}>{icon}</div>}
      </div>
      <div className="mt-3 font-mono text-2xl font-bold tracking-tight text-slate-900 tabular-nums dark:text-white">
        {value}
      </div>
      {hint && <div className="mt-1.5 text-xs text-slate-500 dark:text-slate-400">{hint}</div>}
    </div>
  );
}

export function Button({
  children,
  variant = "primary",
  size = "md",
  className = "",
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "primary" | "secondary" | "danger" | "ghost";
  size?: "sm" | "md";
}) {
  const variants = {
    primary:
      "bg-indigo-600 text-white hover:bg-indigo-500 border-indigo-600 shadow-xs dark:bg-indigo-500 dark:hover:bg-indigo-400 dark:border-indigo-500",
    secondary:
      "bg-white text-slate-700 hover:bg-slate-50 border-slate-200 shadow-xs dark:bg-slate-800 dark:text-slate-100 dark:hover:bg-slate-700 dark:border-slate-700",
    danger:
      "bg-rose-600 text-white hover:bg-rose-500 border-rose-600 shadow-xs dark:bg-rose-600 dark:hover:bg-rose-500",
    ghost:
      "bg-transparent text-slate-600 hover:bg-slate-100 border-transparent dark:text-slate-300 dark:hover:bg-slate-800",
  };
  const sizes = {
    sm: "px-3 py-1.5 text-xs",
    md: "px-4 py-2 text-sm",
  };
  return (
    <button
      {...props}
      className={`inline-flex cursor-pointer items-center justify-center gap-1.5 rounded-xl border font-medium transition active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-50 ${variants[variant]} ${sizes[size]} ${className}`}
    >
      {children}
    </button>
  );
}

export function Input({
  label,
  hint,
  className = "",
  ...props
}: React.InputHTMLAttributes<HTMLInputElement> & { label?: string; hint?: string }) {
  return (
    <label className="block space-y-1.5">
      {label && <span className="block text-xs font-medium text-slate-700 dark:text-slate-300">{label}</span>}
      <input
        {...props}
        className={`w-full rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-sm text-slate-900 placeholder-slate-400 outline-none transition focus:border-indigo-500 focus:bg-white focus:ring-2 focus:ring-indigo-500/15 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 dark:placeholder-slate-500 dark:focus:bg-slate-950 ${className}`}
      />
      {hint && <span className="block text-[11px] text-slate-500 dark:text-slate-400">{hint}</span>}
    </label>
  );
}

export function Select({
  label,
  children,
  className = "",
  ...props
}: React.SelectHTMLAttributes<HTMLSelectElement> & { label?: string }) {
  return (
    <label className="block space-y-1.5">
      {label && <span className="block text-xs font-medium text-slate-700 dark:text-slate-300">{label}</span>}
      <select
        {...props}
        className={`w-full rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-sm text-slate-900 outline-none transition focus:border-indigo-500 focus:bg-white focus:ring-2 focus:ring-indigo-500/15 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 ${className}`}
      >
        {children}
      </select>
    </label>
  );
}

export function AlertBanner({
  tone = "info",
  children,
}: {
  tone?: "info" | "success" | "warning" | "danger";
  children: React.ReactNode;
}) {
  const styles = {
    info: "border-indigo-200 bg-indigo-50/80 text-indigo-800 dark:border-indigo-800/70 dark:bg-indigo-950/50 dark:text-indigo-200",
    success: "border-emerald-200 bg-emerald-50/80 text-emerald-800 dark:border-emerald-800/70 dark:bg-emerald-950/50 dark:text-emerald-200",
    warning: "border-amber-200 bg-amber-50/80 text-amber-800 dark:border-amber-800/70 dark:bg-amber-950/50 dark:text-amber-200",
    danger: "border-rose-200 bg-rose-50/80 text-rose-800 dark:border-rose-800/70 dark:bg-rose-950/50 dark:text-rose-200",
  };
  return <div className={`rounded-xl border px-4 py-3 text-xs leading-relaxed ${styles[tone]}`}>{children}</div>;
}

export function EmptyState({ title, description }: { title: string; description?: string }) {
  return (
    <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/60 px-6 py-10 text-center dark:border-slate-800 dark:bg-slate-950/40">
      <div className="text-sm font-medium text-slate-700 dark:text-slate-300">{title}</div>
      {description && <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">{description}</p>}
    </div>
  );
}

export function CodeBlock({ code, copyLabel = "复制", copiedLabel = "已复制" }: { code: string; copyLabel?: string; copiedLabel?: string }) {
  const [copied, setCopied] = React.useState(false);
  return (
    <div className="relative overflow-hidden rounded-xl border border-slate-800 bg-slate-950 p-4 font-mono text-xs leading-relaxed text-slate-200">
      <button
        type="button"
        onClick={() => {
          void navigator.clipboard?.writeText(code);
          setCopied(true);
          setTimeout(() => setCopied(false), 1500);
        }}
        className="absolute top-3 right-3 inline-flex cursor-pointer items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200 transition hover:bg-slate-800"
      >
        {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
        {copied ? copiedLabel : copyLabel}
      </button>
      <pre className="overflow-x-auto pr-20 whitespace-pre-wrap">{code}</pre>
    </div>
  );
}

/** 居中模态弹窗：用于所有新建/编辑/审核/配置交互，替代页面内联堆砌表单 */
export function Modal({
  open,
  onClose,
  title,
  subtitle,
  size = "lg",
  footer,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  size?: "md" | "lg" | "xl" | "2xl";
  footer?: React.ReactNode;
  children: React.ReactNode;
}) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;
  const maxW = { md: "max-w-md", lg: "max-w-xl", xl: "max-w-2xl", "2xl": "max-w-4xl" }[size];
  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4 backdrop-blur-xs"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className={`flex max-h-[88vh] w-full flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl dark:border-slate-800 dark:bg-slate-900 ${maxW}`}>
        <div className="flex items-start justify-between gap-4 border-b border-slate-100 px-6 py-4 dark:border-slate-800">
          <div>
            <h3 className="text-base font-semibold text-slate-900 dark:text-white">{title}</h3>
            {subtitle && <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">{subtitle}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-xl text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-6 py-5">{children}</div>
        {footer && (
          <div className="flex items-center justify-end gap-2.5 border-t border-slate-100 bg-slate-50/70 px-6 py-3.5 dark:border-slate-800 dark:bg-slate-950/60">
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}

/** 右侧滑出抽屉：用于查看调用日志详情、插件签名详情或实时配置 */
export function Drawer({
  open,
  onClose,
  title,
  subtitle,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  children: React.ReactNode;
}) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;
  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-slate-950/45 backdrop-blur-xs"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="flex h-full w-full max-w-xl flex-col border-l border-slate-200 bg-white shadow-2xl dark:border-slate-800 dark:bg-slate-900">
        <div className="flex items-start justify-between gap-4 border-b border-slate-100 px-6 py-4 dark:border-slate-800">
          <div>
            <h3 className="text-base font-semibold text-slate-900 dark:text-white">{title}</h3>
            {subtitle && <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">{subtitle}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-xl text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-6 py-5">{children}</div>
      </div>
    </div>
  );
}

/** 右下角轻量悬浮提示 */
export function Toast({
  toast,
  onClose,
}: {
  toast: { tone: "info" | "success" | "warning" | "danger"; text: string } | null;
  onClose: () => void;
}) {
  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(onClose, 3800);
    return () => clearTimeout(timer);
  }, [toast, onClose]);

  if (!toast) return null;
  const cls = {
    info: "border-indigo-200 bg-white text-slate-800 dark:border-indigo-800 dark:bg-slate-900 dark:text-slate-100",
    success: "border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-100",
    warning: "border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-100",
    danger: "border-rose-200 bg-rose-50 text-rose-900 dark:border-rose-800 dark:bg-rose-950 dark:text-rose-100",
  }[toast.tone];
  return (
    <div className={`fixed right-6 bottom-6 z-[60] flex max-w-md items-center gap-3 rounded-2xl border px-4 py-3 text-xs font-medium shadow-xl ${cls}`}>
      <span className="flex-1">{toast.text}</span>
      <button type="button" onClick={onClose} className="cursor-pointer opacity-60 hover:opacity-100">
        <X className="h-3.5 w-3.5" />
      </button>
    </div>
  );
}

/** 进度条组件（用于配额、信用分与毛利率可视化） */
export function ProgressBar({ value, tone = "indigo" }: { value: number; tone?: "indigo" | "emerald" | "amber" | "rose" | "violet" }) {
  const clamped = Math.max(0, Math.min(100, value));
  const fill = {
    indigo: "bg-indigo-500",
    emerald: "bg-emerald-500",
    amber: "bg-amber-500",
    rose: "bg-rose-500",
    violet: "bg-violet-500",
  }[tone];
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
      <div className={`h-full rounded-full transition-all ${fill}`} style={{ width: `${clamped}%` }} />
    </div>
  );
}

/** 通用多模态模型与堆叠式档位列表（参考精细档位成本核对与积分预览清单） */
export interface TierRowData {
  unit: string;
  unit_en?: string;
  spec: string;
  current_price: string;
  supplier_price: string;
  retail_price: string;
  diff_label: string;
  diff_tone: "neutral" | "emerald" | "amber" | "rose" | "violet" | string;
}

export interface ModalModelItem {
  id: string;
  display_name: string;
  owned_by: string;
  category: "text" | "image" | "video" | "audio" | string;
  markup_ratio?: number;
  audit_status?: string;
  protocols?: string[];
  context_window?: number;
  supports_thinking?: boolean;
  supports_cache?: boolean;
  supports_vision?: boolean;
  supports_tools?: boolean;
  healthy?: boolean;
  avg_ttft_ms?: number;
  available_tiers?: string[];
  billing_tiers?: TierRowData[];
  pricing_official?: {
    model_id: string;
    tier: string;
    input_micro_per_m: number;
    cache_write_5m_micro_per_m?: number;
    cache_write_1h_micro_per_m?: number;
    cache_read_micro_per_m?: number;
    output_micro_per_m: number;
    long_context_threshold?: number;
    long_context_multiplier?: number;
    peak_multiplier?: number;
    valley_multiplier?: number;
    upstream_cost_input_micro?: number;
    upstream_cost_out_micro?: number;
    image_micro_each?: number;
    video_micro_per_sec?: number;
  };
  pricing_community?: {
    model_id: string;
    tier: string;
    input_micro_per_m: number;
    cache_read_micro_per_m?: number;
    output_micro_per_m: number;
    peak_multiplier?: number;
    valley_multiplier?: number;
    sharer_commission_bps?: number;
  };
}

export function ModelTierTable({
  models,
  mode,
  locale = "zh",
  selectedIds,
  onToggleSelect,
  onToggleAll,
  onRowAction,
  actionLabel,
}: {
  models: ModalModelItem[];
  mode: "portal" | "admin";
  locale?: "zh" | "en";
  selectedIds?: Set<string>;
  onToggleSelect?: (id: string) => void;
  onToggleAll?: () => void;
  onRowAction?: (m: ModalModelItem) => void;
  actionLabel?: string;
}) {
  const tx = (zh: string, en: string) => (locale === "zh" ? zh : en);
  const catLabel = (cat: string) => {
    if (cat === "video") return tx("视频", "Video");
    if (cat === "image") return tx("图像", "Image");
    if (cat === "audio") return tx("音频", "Audio");
    return tx("文本", "Text");
  };
  const auditBadge = (status?: string) => {
    if (status === "increased") return <Badge tone="rose">{tx("成本上涨", "Cost Up")}</Badge>;
    if (status === "changed") return <Badge tone="amber">{tx("成本变动", "Changed")}</Badge>;
    if (status === "new_tier") return <Badge tone="emerald">{tx("新增档位", "New Tier")}</Badge>;
    return <Badge tone="emerald">{tx("核对一致", "Matched")}</Badge>;
  };
  const tierRowStyle = (tone: string) => {
    if (tone === "rose") return "border-amber-500/40 bg-amber-50/70 dark:border-amber-600/50 dark:bg-amber-950/35";
    if (tone === "emerald") return "border-emerald-500/40 bg-emerald-50/70 dark:border-emerald-700/60 dark:bg-emerald-950/35";
    if (tone === "violet") return "border-violet-400/40 bg-violet-50/70 dark:border-violet-700/60 dark:bg-violet-950/35";
    return "border-slate-200/80 bg-slate-50/80 dark:border-slate-800 dark:bg-slate-950/70";
  };
  const diffPillStyle = (tone: string) => {
    if (tone === "rose") return "bg-rose-100 text-rose-700 dark:bg-rose-950/90 dark:text-rose-300";
    if (tone === "emerald") return "bg-emerald-100 text-emerald-700 dark:bg-emerald-950/90 dark:text-emerald-300";
    if (tone === "violet") return "bg-violet-100 text-violet-700 dark:bg-violet-950/90 dark:text-violet-300";
    if (tone === "amber") return "bg-amber-100 text-amber-700 dark:bg-amber-950/90 dark:text-amber-300";
    return "text-slate-500 dark:text-slate-400";
  };

  return (
    <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-slate-900/95">
      {/* 表头 */}
      <div className="grid grid-cols-12 items-center gap-3 border-b border-slate-200/90 bg-slate-50/90 px-5 py-3 text-xs font-medium text-slate-500 dark:border-slate-800 dark:bg-slate-950/80 dark:text-slate-400">
        <div className="col-span-4 flex items-center gap-3">
          {mode === "admin" && onToggleAll && (
            <input
              type="checkbox"
              checked={models.length > 0 && selectedIds?.size === models.length}
              onChange={onToggleAll}
              className="h-4 w-4 rounded border-slate-300 text-indigo-600"
            />
          )}
          <span>{tx("模型与模态规格", "Model & Modality")}</span>
        </div>
        <div className="col-span-2">{mode === "admin" ? tx("核对结论", "Audit Status") : tx("运行状态 / 延迟", "Health / TTFT")}</div>
        <div className="col-span-6">
          {mode === "admin"
            ? tx("档位成本核对（当前 → 供应商） / 变动预警", "Tier Cost Audit (Current → Supplier) / Delta")
            : tx("计费档位与公开定价预览（官稳池 / 共享池）", "Billing Tiers & Public Pricing Preview")}
        </div>
      </div>

      {/* 列表行 */}
      <div className="divide-y divide-slate-200/80 dark:divide-slate-800">
        {models.map((m) => (
          <div
            key={m.id}
            className="grid grid-cols-1 gap-4 px-5 py-4 transition hover:bg-slate-50/60 lg:grid-cols-12 lg:items-center dark:hover:bg-slate-800/25"
          >
            {/* 左：复选框 + 模型名 + 模态与加价 */}
            <div className="flex items-start gap-3 lg:col-span-4">
              {mode === "admin" && onToggleSelect && (
                <input
                  type="checkbox"
                  checked={Boolean(selectedIds?.has(m.id))}
                  onChange={() => onToggleSelect(m.id)}
                  className="mt-1 h-4 w-4 rounded border-slate-300 text-indigo-600"
                />
              )}
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-bold text-slate-900 dark:text-white">{m.display_name}</span>
                  <Badge tone={m.category === "video" ? "violet" : m.category === "image" ? "amber" : m.category === "audio" ? "sky" : "indigo"}>
                    {catLabel(m.category)}
                  </Badge>
                </div>
                <div className="mt-1 font-mono text-xs text-slate-500 dark:text-slate-400">
                  {m.id} · {catLabel(m.category)}
                  {m.markup_ratio ? ` · ${tx("加价", "Markup")} ${m.markup_ratio}×` : ""}
                  {m.context_window ? ` · ${formatTokens(m.context_window)}` : ""}
                </div>
                {mode === "portal" && (
                  <div className="mt-2 flex flex-wrap gap-1">
                    {m.supports_cache && <Badge tone="emerald">{tx("缓存", "Cache")}</Badge>}
                    {m.supports_thinking && <Badge tone="violet">{tx("思考签名", "Thinking")}</Badge>}
                    {m.supports_tools && <Badge tone="neutral">{tx("工具", "Tools")}</Badge>}
                    {onRowAction && (
                      <button
                        type="button"
                        onClick={() => onRowAction(m)}
                        className="ml-1 cursor-pointer text-xs font-medium text-indigo-600 hover:underline dark:text-indigo-400"
                      >
                        {actionLabel || tx("接入示例 →", "Use Model →")}
                      </button>
                    )}
                  </div>
                )}
              </div>
            </div>

            {/* 中：核对结论 / 运行健康状态 */}
            <div className="flex items-center gap-2 lg:col-span-2">
              {mode === "admin" ? (
                auditBadge(m.audit_status)
              ) : (
                <div className="space-y-1">
                  <Badge dot tone={m.healthy !== false ? "emerald" : "rose"}>
                    {m.healthy !== false ? tx("服务健康", "Healthy") : tx("波动", "Degraded")}
                  </Badge>
                  {m.avg_ttft_ms ? (
                    <div className="font-mono text-[11px] text-slate-500">TTFT {m.avg_ttft_ms}ms</div>
                  ) : null}
                </div>
              )}
            </div>

            {/* 右：堆叠式多档位胶囊行（核心参考样式） */}
            <div className="space-y-1.5 lg:col-span-6">
              {(m.billing_tiers || []).map((t, idx) => (
                <div
                  key={`${m.id}-${idx}`}
                  className={`grid grid-cols-12 items-center gap-2 rounded-xl border px-3 py-2 text-xs ${tierRowStyle(t.diff_tone)}`}
                >
                  <div className="col-span-5 flex items-center gap-2 truncate">
                    <span className="shrink-0 rounded-md bg-slate-200/80 px-2 py-0.5 text-[11px] font-medium text-slate-700 dark:bg-slate-800 dark:text-slate-300">
                      {locale === "zh" ? t.unit : t.unit_en || t.unit}
                    </span>
                    <span className="truncate font-medium text-slate-800 dark:text-slate-200" title={t.spec}>
                      {t.spec}
                    </span>
                  </div>
                  <div className="col-span-4 font-mono text-slate-700 dark:text-slate-200">
                    {mode === "admin" ? (
                      <span>
                        <span className="text-slate-400">{t.current_price}</span>
                        {" → "}
                        <strong className="text-slate-900 dark:text-white">{t.supplier_price}</strong>
                      </span>
                    ) : (
                      <strong className="text-slate-900 dark:text-white">{t.retail_price}</strong>
                    )}
                  </div>
                  <div className="col-span-3 flex justify-end">
                    <span className={`rounded-full px-2.5 py-0.5 font-mono text-[11px] font-semibold ${diffPillStyle(t.diff_tone)}`}>
                      {t.diff_label}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

