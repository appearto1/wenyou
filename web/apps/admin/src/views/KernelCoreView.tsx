import React, { useState } from "react";
import {
  ArrowUpCircle,
  Cpu,
  Database,
  Download,
  PackagePlus,
  Power,
  RefreshCw,
  RotateCcw,
  Server,
  Settings,
  ShieldCheck,
  Sparkles,
  Square,
  Zap,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  Modal,
  Select,
  StatCard,
} from "@mtsec/ui";
import type {
  KernelSnapshot,
  MagpieCoreConfig,
  ProviderAccount,
  ToastSetter,
} from "../types";

const KIND_LABELS: Record<
  string,
  { zh: string; en: string; tone: "indigo" | "emerald" | "violet" | "amber" | "sky" | "neutral" }
> = {
  ingress: { zh: "入口网关", en: "Ingress", tone: "indigo" },
  protocol: { zh: "协议编解码", en: "Protocol", tone: "sky" },
  core: { zh: "内置 Magpie 内核", en: "Embedded Magpie Core", tone: "violet" },
  driver: { zh: "上游驱动", en: "Driver", tone: "emerald" },
  router: { zh: "智能路由", en: "Router", tone: "amber" },
  middleware: { zh: "安全中间件", en: "Middleware", tone: "violet" },
  pricing: { zh: "计费引擎", en: "Pricing", tone: "emerald" },
  storage: { zh: "加密金库", en: "Vault", tone: "indigo" },
  agent: { zh: "Agent 适配", en: "Agent", tone: "sky" },
};

export function KernelCoreView({
  apiBase,
  adminToken,
  kernel,
  onKernelUpdated,
  onRefreshAll,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  kernel: KernelSnapshot | null;
  channels: ProviderAccount[];
  onKernelUpdated: (next: KernelSnapshot) => void;
  onRefreshAll: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();

  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [upgradingPkg, setUpgradingPkg] = useState<string | null>(null);
  const [installSpec, setInstallSpec] = useState<string>("");

  // Embedded Magpie Core Config Modal
  const [cfgModalOpen, setCfgModalOpen] = useState(false);
  const [mcMode, setMcMode] = useState<string>("embedded");
  const [mcPort, setMcPort] = useState(3426);
  const [mcBinPath, setMcBinPath] = useState("data/magpie-core/magpie.exe");
  const [mcDataDir, setMcDataDir] = useState("data/magpie-core/home");
  const [mcFeedURL, setMcFeedURL] = useState("https://usemagpie.ai/api/latest");
  const [mcMirror, setMcMirror] = useState("");
  const [mcEndpoint, setMcEndpoint] = useState("http://127.0.0.1:3426");
  const [mcGwKey, setMcGwKey] = useState("");
  const [mcAutoSync, setMcAutoSync] = useState(true);

  // One-click SHA-256 Blue-Green Upgrade Modal
  const [upgradeModalOpen, setUpgradeModalOpen] = useState(false);
  const [customDownloadURL, setCustomDownloadURL] = useState("");
  const [releaseInfo, setReleaseInfo] = useState<any | null>(null);

  async function refreshKernel() {
    setBusyAction("refresh");
    try {
      const k = await apiRequest<KernelSnapshot>(apiBase, "/api/v1/admin/kernel", { adminToken });
      onKernelUpdated(k);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("刷新内核状态失败", "Failed to load kernel") });
    } finally {
      setBusyAction(null);
    }
  }

  function openCoreConfigModal() {
    const c = kernel?.magpie_core?.config;
    setMcMode(c?.mode || "embedded");
    setMcPort(c?.managed_port || 3426);
    setMcBinPath(c?.binary_path || "data/magpie-core/magpie.exe");
    setMcDataDir(c?.data_dir || "data/magpie-core/home");
    setMcFeedURL(c?.release_feed_url || "https://usemagpie.ai/api/latest");
    setMcMirror(c?.download_mirror || "");
    setMcEndpoint(c?.endpoint_url || "http://127.0.0.1:3426");
    setMcGwKey(c?.gateway_key || "");
    setMcAutoSync(c?.auto_sync_models ?? true);
    setCfgModalOpen(true);
  }

  async function saveCoreConfig() {
    setBusyAction("save_cfg");
    try {
      const body: MagpieCoreConfig = {
        mode: mcMode,
        endpoint_url: mcMode === "embedded" ? `http://127.0.0.1:${Number(mcPort) || 3426}` : mcEndpoint,
        managed_port: Number(mcPort) || 3426,
        binary_path: mcBinPath,
        data_dir: mcDataDir,
        gateway_key: mcGwKey,
        release_feed_url: mcFeedURL,
        release_repo: "yetone/magpie-releases",
        download_mirror: mcMirror,
        auto_sync_models: mcAutoSync,
      };
      await apiRequest(apiBase, "/api/v1/admin/magpie-core/config", { method: "PUT", adminToken, body });
      setCfgModalOpen(false);
      setToast({ tone: "success", text: tx("内置 Magpie 核心配置已加密保存至金库！", "Embedded Magpie Core config saved!") });
      await refreshKernel();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("保存配置失败", "Save failed") });
    } finally {
      setBusyAction(null);
    }
  }

  async function checkLatestMagpie() {
    setBusyAction("check_rel");
    try {
      const rel = await apiRequest<any>(apiBase, "/api/v1/admin/magpie-core/releases/latest", { adminToken });
      setReleaseInfo(rel);
      if (rel?.download_url) setCustomDownloadURL(rel.download_url);
      setToast({
        tone: "info",
        text: tx(
          `官方最新版：${rel.tag || rel.version}（SHA-256 已签名 · ${rel.asset_name}）`,
          `Latest Magpie: ${rel.tag || rel.version}`
        ),
      });
      await refreshKernel();
    } catch (err) {
      setToast({ tone: "warning", text: err instanceof Error ? err.message : tx("检查更新失败", "Check failed") });
    } finally {
      setBusyAction(null);
    }
  }

  async function triggerMagpieUpgrade() {
    setBusyAction("upgrade");
    try {
      await apiRequest(apiBase, "/api/v1/admin/magpie-core/upgrade", {
        method: "POST",
        adminToken,
        body: { download_url: customDownloadURL.trim() },
      });
      setUpgradeModalOpen(false);
      setToast({
        tone: "success",
        text: tx("内置 Magpie 核心已完成 SHA-256 校验并蓝绿切换上线！", "Embedded Magpie Core upgraded & verified!"),
      });
      await refreshKernel();
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("升级失败", "Upgrade failed") });
    } finally {
      setBusyAction(null);
    }
  }

  async function runCoreLifecycle(action: "start" | "stop" | "restart" | "rollback") {
    setBusyAction(action);
    try {
      await apiRequest<any>(apiBase, `/api/v1/admin/magpie-core/${action}`, { method: "POST", adminToken });
      const msgMap: Record<string, string> = {
        start: tx("内置 Magpie 核心已启动", "Embedded Magpie Core started"),
        stop: tx("内置 Magpie 核心已停止", "Embedded Magpie Core stopped"),
        restart: tx("内置 Magpie 核心已优雅重启并自检通过", "Embedded Magpie Core restarted"),
        rollback: tx("已回滚至上一版本内置 Magpie 内核 (.prev)", "Rolled back Embedded Magpie Core"),
      };
      setToast({ tone: "success", text: msgMap[action] });
      await refreshKernel();
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("操作失败", "Action failed") });
    } finally {
      setBusyAction(null);
    }
  }

  async function installEmbeddedPlugin() {
    const spec = installSpec.trim();
    if (!spec) return;
    setBusyAction("install_plugin");
    try {
      await apiRequest(apiBase, "/api/v1/admin/magpie-core/plugins/install", {
        method: "POST",
        adminToken,
        body: { spec },
      });
      setInstallSpec("");
      setToast({
        tone: "success",
        text: tx(`已将插件「${spec}」直接安装进内置 Magpie 核心！`, `Installed ${spec} into Embedded Magpie Core!`),
      });
      await refreshKernel();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("安装失败", "Install failed") });
    } finally {
      setBusyAction(null);
    }
  }

  async function upgradeNpmPlugin(pkg: string) {
    setUpgradingPkg(pkg);
    try {
      await apiRequest(apiBase, "/api/v1/admin/plugin-host/upgrade", {
        method: "POST",
        adminToken,
        body: { package: pkg },
      });
      setToast({ tone: "success", text: tx(`已热升级插件「${pkg}」至最新版！`, `Upgraded ${pkg}!`) });
      await refreshKernel();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("插件升级失败", "Plugin upgrade failed") });
    } finally {
      setUpgradingPkg(null);
    }
  }

  const tier1 = kernel?.tier1_plugins || [];
  const startedTier1 = tier1.filter((p) => p.started).length;
  const mc = kernel?.magpie_core;
  const embeddedPlugins = mc?.embedded_plugins || [];
  const embeddedProviders = mc?.embedded_providers || [];
  const installedPkgs = kernel?.installed_plugins || [];

  return (
    <div className="space-y-5">
      {/* 1. 内置 Magpie 核心与微内核 KPI 顶栏 */}
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label={tx("内置官方 Magpie 核心", "Embedded Magpie Core")}
          value={mc?.healthy ? `v${mc.installed_version?.replace(/^magpie\s+|^v/, "") || "0.1"}` : tx("未运行", "Stopped")}
          hint={
            mc?.healthy
              ? tx(`内置进程运行中 · PID ${mc.managed_pid || "—"} · ${mc.latency_ms}ms`, `PID ${mc.managed_pid || "—"} · ${mc.latency_ms}ms`)
              : tx("点击下方启动或一键下载内置核心", "Click Start or Install Embedded Core")
          }
          icon={<Zap className="h-4 w-4 text-emerald-600" />}
          tone="emerald"
        />
        <StatCard
          label={tx("内置 Bun 插件沙箱", "Embedded Bun Sandbox")}
          value={mc?.bun_ready ? tx("已就绪", "Ready") : tx("待初始化", "Pending")}
          hint={tx(
            `内置已加载 ${embeddedPlugins.length} 个插件 · ${mc?.models_count || 0} 个直驱模型`,
            `${embeddedPlugins.length} embedded plugins · ${mc?.models_count || 0} models`
          )}
          icon={<Server className="h-4 w-4 text-violet-600" />}
          tone="violet"
        />
        <StatCard
          label={tx("Go Tier 1 微内核插件", "Tier 1 Kernel Plugins")}
          value={`${startedTier1} / ${tier1.length}`}
          hint={tx("协议编解码 · 内置核心 · 路由 · 脱敏 · 计费", "Protocols · Embedded Core · Router · Billing")}
          icon={<Cpu className="h-4 w-4 text-indigo-600" />}
          tone="indigo"
        />
        <StatCard
          label={tx("AES-256-GCM 加密金库", "Encrypted State Vault")}
          value={tx("已持久化", "Persisted")}
          hint={kernel?.vault_path || "data/owlay-vault.enc.json"}
          icon={<Database className="h-4 w-4 text-amber-600" />}
          tone="sky"
        />
      </div>

      {/* 2. 内置 Magpie 核心全生命周期管理（零外部依赖 · 一键蓝绿升级） */}
      <Card
        title={tx("内置 Magpie 核心引擎（OwlayAI 内生内核 · 自由升级 · 失败回滚）", "Built-In Embedded Magpie Core Engine")}
        subtitle={tx(
          "官方 yetone/magpie 核心已直接内置在 OwlayAI 独立隔离沙箱（data/magpie-core/home）中，随中转站自动启停，无需安装任何外部 Magpie，并支持从 usemagpie.ai 官方 CDN 一键 SHA-256 校验升级。",
          "Official yetone/magpie runs embedded inside OwlayAI's isolated sandbox with automatic lifecycle & 1-click SHA-256 verified upgrades."
        )}
        action={
          <div className="flex items-center gap-2">
            <Badge dot tone={mc?.healthy ? "emerald" : "rose"}>
              {mc?.healthy
                ? tx(`内置核心在线 · v${mc.installed_version?.replace(/^magpie\s+|^v/, "")}`, `Online · v${mc.installed_version}`)
                : tx("内置核心离线", "Offline")}
            </Badge>
            <Button size="sm" variant="ghost" onClick={() => void refreshKernel()} disabled={busyAction === "refresh"}>
              <RefreshCw className={`h-3.5 w-3.5 ${busyAction === "refresh" ? "animate-spin" : ""}`} />
            </Button>
          </div>
        }
      >
        <div className="space-y-4 text-xs">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            <div className="rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-900/60">
              <div className="text-[10.5px] font-medium text-slate-400">{tx("内核运行模式与内部回环", "Core Mode & Internal Loopback")}</div>
              <div className="mt-1 flex items-center gap-2 font-mono text-sm font-bold text-slate-900 dark:text-white">
                <span>{tx("内置隔离核心 (Embedded)", "Embedded Core")}</span>
              </div>
              <div className="mt-1 truncate font-mono text-[11px] text-indigo-600 dark:text-indigo-400">
                {mc?.config.endpoint_url || "http://127.0.0.1:3426"} {mc?.managed_pid ? `· PID ${mc.managed_pid}` : ""}
              </div>
            </div>

            <div className="rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-900/60">
              <div className="text-[10.5px] font-medium text-slate-400">{tx("当前版本与官方发布通道", "Installed Version & Channel")}</div>
              <div className="mt-1 flex flex-wrap items-center gap-2 font-mono text-sm font-bold text-slate-900 dark:text-white">
                <span>{mc?.installed_version || tx("未安装", "Not installed")}</span>
                {mc?.latest_version && (
                  <Badge tone={mc.installed_version?.includes(mc.latest_version) ? "emerald" : "violet"}>
                    {mc.installed_version?.includes(mc.latest_version)
                      ? tx("已是最新", "Up to date")
                      : tx(`可升级 v${mc.latest_version}`, `New v${mc.latest_version}`)}
                  </Badge>
                )}
              </div>
              <div className="mt-1 truncate font-mono text-[10.5px] text-slate-500">
                {mc?.config.binary_path || "data/magpie-core/magpie.exe"}
              </div>
            </div>

            <div className="rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-900/60">
              <div className="text-[10.5px] font-medium text-slate-400">{tx("隔离数据沙箱与插件引擎", "Isolated Data Home & Bun Sandbox")}</div>
              <div className="mt-1 flex items-center gap-2 font-semibold text-slate-900 dark:text-white">
                <Badge dot tone={mc?.bun_ready ? "emerald" : "amber"}>
                  {mc?.bun_ready ? tx("Bun 1.5.0 插件沙箱就绪", "Bun 1.5.0 Ready") : tx("沙箱待就绪", "Pending")}
                </Badge>
              </div>
              <div className="mt-1 truncate font-mono text-[10.5px] text-slate-500">
                {mc?.config.data_dir || "data/magpie-core/home"}
              </div>
            </div>
          </div>

          {/* 内置核心生命周期与一键升级操作条 */}
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="primary" onClick={() => setUpgradeModalOpen(true)} disabled={busyAction !== null}>
              <ArrowUpCircle className="h-3.5 w-3.5" /> {tx("一键升级内置 Magpie 内核", "Upgrade Embedded Core")}
            </Button>
            <Button size="sm" variant="secondary" onClick={() => void checkLatestMagpie()} disabled={busyAction !== null}>
              <RefreshCw className={`h-3.5 w-3.5 ${busyAction === "check_rel" ? "animate-spin" : ""}`} />
              {tx("检测官方新版", "Check Updates")}
            </Button>
            <Button size="sm" variant="secondary" onClick={() => void runCoreLifecycle("restart")} disabled={busyAction !== null}>
              <Power className="h-3.5 w-3.5" /> {tx("重启内置内核", "Restart Core")}
            </Button>
            {mc?.running ? (
              <Button size="sm" variant="ghost" onClick={() => void runCoreLifecycle("stop")} disabled={busyAction !== null}>
                <Square className="h-3.5 w-3.5" /> {tx("停止", "Stop")}
              </Button>
            ) : (
              <Button size="sm" variant="secondary" onClick={() => void runCoreLifecycle("start")} disabled={busyAction !== null}>
                <Power className="h-3.5 w-3.5" /> {tx("启动内置内核", "Start Core")}
              </Button>
            )}
            {mc?.can_rollback && (
              <Button size="sm" variant="ghost" onClick={() => void runCoreLifecycle("rollback")} disabled={busyAction !== null}>
                <RotateCcw className="h-3.5 w-3.5" /> {tx("回滚上一版 (.prev)", "Rollback")}
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={openCoreConfigModal}>
              <Settings className="h-3.5 w-3.5" /> {tx("高级路径配置", "Settings")}
            </Button>
          </div>

          {/* 内置 Magpie 核心当前实时可直驱模型 */}
          {mc?.models && mc.models.length > 0 && (
            <div className="rounded-xl border border-emerald-200/80 bg-emerald-50/50 p-3.5 dark:border-emerald-900/60 dark:bg-emerald-950/20">
              <div className="mb-2 flex items-center justify-between">
                <span className="font-semibold text-emerald-900 dark:text-emerald-200">
                  <Sparkles className="mr-1 inline h-3.5 w-3.5" />
                  {tx(`内置 Magpie 核心实时托管模型 (${mc.models.length})`, `Live Models Served by Embedded Magpie Core (${mc.models.length})`)}
                </span>
                <span className="font-mono text-[10.5px] text-emerald-600 dark:text-emerald-400">
                  GET {mc.config.endpoint_url}/v1/models
                </span>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {mc.models.map((m) => (
                  <span
                    key={m}
                    className="rounded-md border border-emerald-200/70 bg-white px-2 py-0.5 font-mono text-[11px] font-medium text-emerald-800 dark:border-emerald-900 dark:bg-slate-900 dark:text-emerald-300"
                  >
                    {m}
                  </span>
                ))}
              </div>
            </div>
          )}
        </div>
      </Card>

      {/* 3. 内置 Magpie 插件列表 + 插件缓存热升级 */}
      <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
        <div className="xl:col-span-6">
          <Card
            title={tx(`内置 Magpie 核心已加载插件 (${embeddedPlugins.length})`, `Plugins Loaded in Embedded Magpie Core (${embeddedPlugins.length})`)}
            subtitle={tx(
              "这些插件直接运行在内置 Magpie 的官方 Bun 1.5.0 沙箱中；登录后的账号会自动同步进内置核心。",
              "Running natively inside Embedded Magpie's Bun 1.5.0 sandbox."
            )}
          >
            <div className="space-y-3">
              <div className="flex gap-2">
                <input
                  value={installSpec}
                  onChange={(e) => setInstallSpec(e.target.value)}
                  placeholder={tx("输入 npm 包名安装到内置核心，如 @magpie-community/opencode-qoder-auth", "npm package name...")}
                  className="flex-1 rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 font-mono text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                />
                <Button
                  size="sm"
                  disabled={!installSpec.trim() || busyAction === "install_plugin"}
                  onClick={() => void installEmbeddedPlugin()}
                >
                  <PackagePlus className="h-3.5 w-3.5" />
                  {busyAction === "install_plugin" ? tx("安装中...", "Installing...") : tx("安装到内置核心", "Install")}
                </Button>
              </div>

              {embeddedProviders.length === 0 && embeddedPlugins.length === 0 ? (
                <EmptyState
                  title={tx("内置核心尚未挂载任何社区插件", "No plugins loaded in Embedded Core yet")}
                  description={tx("在上方输入包名或在「供应商与账号池」登录任意 Magpie 插件，系统会自动将其装配到内置核心中。", "Sign in to any provider or install a plugin above.")}
                />
              ) : (
                <div className="space-y-2">
                  {embeddedProviders.map((ep) => (
                    <div
                      key={ep.id}
                      className="flex items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-slate-50/70 px-3.5 py-2.5 text-xs dark:border-slate-800 dark:bg-slate-900/60"
                    >
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="font-semibold text-slate-900 dark:text-white">{ep.name}</span>
                          <span className="font-mono text-[10.5px] text-indigo-600 dark:text-indigo-400">{ep.id}</span>
                          <Badge dot tone={ep.signed_in ? "emerald" : "amber"}>
                            {ep.signed_in ? tx("已登录直驱", "Signed In") : tx("待登录", "Not Signed In")}
                          </Badge>
                        </div>
                        <div className="mt-0.5 font-mono text-[10.5px] text-slate-400">
                          {ep.models_count} {tx("个模型", "models")} · {ep.api}
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </Card>
        </div>

        <div className="xl:col-span-6">
          <Card
            title={tx(`本地加速镜像插件包缓存 (${installedPkgs.length})`, `Local Mirror Plugin Cache (${installedPkgs.length})`)}
            subtitle={tx(
              "国内 npmmirror 预拉取缓存，用于 OAuth 浏览器交互登录向导与一键热升级。",
              "Fast npmmirror cache powering interactive OAuth wizards and 1-click hot upgrades."
            )}
          >
            {installedPkgs.length === 0 ? (
              <EmptyState
                title={tx("暂无本地插件包缓存", "No cached plugin packages yet")}
                description={tx("在供应商工作台点击任意插件登录时会自动拉取缓存。", "Packages cache automatically on first login.")}
              />
            ) : (
              <div className="max-h-[260px] space-y-2 overflow-y-auto pr-1">
                {installedPkgs.map((pkg) => (
                  <div
                    key={pkg.package}
                    className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-slate-50/70 px-3.5 py-2.5 text-xs dark:border-slate-800 dark:bg-slate-900/60"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate font-mono font-semibold text-slate-900 dark:text-white">{pkg.package}</span>
                        <Badge tone="indigo">v{pkg.version}</Badge>
                        {pkg.has_middleware && <Badge tone="violet">Middleware</Badge>}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={upgradingPkg === pkg.package}
                      onClick={() => void upgradeNpmPlugin(pkg.package)}
                    >
                      <Download className={`h-3 w-3 ${upgradingPkg === pkg.package ? "animate-bounce" : ""}`} />
                      {upgradingPkg === pkg.package ? tx("升级中...", "Updating...") : tx("热升级", "Upgrade")}
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      </div>

      {/* 4. 万物皆插件 · Tier 1 微内核实时挂载清单 */}
      <Card
        title={tx(`万物皆插件 · Go 微内核插件拓扑 (${tier1.length})`, `Everything-is-a-Plugin Microkernel (${tier1.length})`)}
        subtitle={tx(
          "协议（OpenAI / Responses / Anthropic / Gemini / Media）、内置 Magpie 核心引擎、P2P 边缘隧道、路由、脱敏、限流、计费与加密金库均以标准微内核插件解耦装配。",
          "Every protocol, Embedded Magpie Core, router, privacy guard, billing calculator, and encrypted vault is a pluggable module."
        )}
      >
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
          {tier1.map((p) => {
            const meta = KIND_LABELS[p.kind] || { zh: p.kind, en: p.kind, tone: "neutral" as const };
            return (
              <div
                key={p.id}
                className="flex items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-white px-3 py-2.5 dark:border-slate-800 dark:bg-slate-900"
              >
                <div className="min-w-0">
                  <div className="truncate font-mono text-[11.5px] font-bold text-slate-900 dark:text-white">{p.id}</div>
                  <div className="mt-1">
                    <Badge tone={meta.tone}>{tx(meta.zh, meta.en)}</Badge>
                  </div>
                </div>
                <Badge dot tone={p.started ? "emerald" : "neutral"}>
                  {p.started ? tx("运行中", "Live") : tx("停用", "Off")}
                </Badge>
              </div>
            );
          })}
        </div>
      </Card>

      {/* Modal A: 高级内置内核路径配置 */}
      <Modal
        open={cfgModalOpen}
        onClose={() => setCfgModalOpen(false)}
        title={tx("内置 Magpie 核心高级配置", "Embedded Magpie Core Settings")}
        subtitle={tx("默认采用内置隔离内核模式（推荐），自动托管启停且与本机其他软件完全隔离", "Default Embedded Mode manages official Magpie inside an isolated sandbox")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setCfgModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void saveCoreConfig()} disabled={busyAction === "save_cfg"}>
              <ShieldCheck className="h-4 w-4" /> {tx("保存配置", "Save")}
            </Button>
          </>
        }
      >
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <Select label={tx("内核模式", "Mode")} value={mcMode} onChange={(e) => setMcMode(e.target.value)}>
            <option value="embedded">{tx("内置隔离核心（默认推荐 · 自动启停与自由升级）", "Embedded Built-In Core (Recommended)")}</option>
            <option value="external">{tx("自定义远程节点（仅多机集群分离部署使用）", "Remote Cluster Node (Advanced)")}</option>
          </Select>
          <Input
            label={tx("内置回环端口", "Internal Loopback Port")}
            type="number"
            value={mcPort}
            onChange={(e) => setMcPort(Number(e.target.value))}
          />
          <Input
            label={tx("内置内核二进制路径", "Embedded Binary Path")}
            value={mcBinPath}
            onChange={(e) => setMcBinPath(e.target.value)}
          />
          <Input
            label={tx("隔离沙箱数据目录", "Isolated Data Dir")}
            value={mcDataDir}
            onChange={(e) => setMcDataDir(e.target.value)}
          />
          <div className="sm:col-span-2">
            <Input
              label={tx("官方版本发布源（含 SHA-256 签名）", "Official Release Feed URL")}
              value={mcFeedURL}
              onChange={(e) => setMcFeedURL(e.target.value)}
            />
          </div>
          {mcMode === "external" && (
            <>
              <Input label={tx("远程内核地址", "Remote URL")} value={mcEndpoint} onChange={(e) => setMcEndpoint(e.target.value)} />
              <Input label={tx("Gateway Key", "Gateway Key")} type="password" value={mcGwKey} onChange={(e) => setMcGwKey(e.target.value)} />
            </>
          )}
          <div className="sm:col-span-2">
            <Input
              label={tx("自定义下载镜像前缀（可选，默认直连 usemagpie.ai 全球 R2 CDN）", "Optional Mirror Prefix")}
              value={mcMirror}
              onChange={(e) => setMcMirror(e.target.value)}
              placeholder="留空默认走官方高速 CDN"
            />
          </div>
        </div>
      </Modal>

      {/* Modal B: 一键蓝绿升级内置 Magpie 核心 */}
      <Modal
        open={upgradeModalOpen}
        onClose={() => setUpgradeModalOpen(false)}
        title={tx("一键蓝绿升级内置 Magpie 核心", "Blue-Green Upgrade Embedded Magpie Core")}
        subtitle={tx(
          "从官方 usemagpie.ai/api/latest 拉取最新版并强制校验 SHA-256 签名，保留上一版本为 .prev 快照；健康检查失败自动秒级回滚。",
          "Downloads & SHA-256 verifies official release with automatic .prev rollback on failure."
        )}
        footer={
          <>
            <Button variant="secondary" onClick={() => setUpgradeModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void triggerMagpieUpgrade()} disabled={busyAction === "upgrade"}>
              <ArrowUpCircle className="h-4 w-4" />
              {busyAction === "upgrade" ? tx("正在下载校验并蓝绿切换...", "Upgrading...") : tx("立即蓝绿升级内置内核", "Upgrade Now")}
            </Button>
          </>
        }
      >
        <div className="space-y-3 text-xs">
          <div className="flex items-center justify-between rounded-xl border border-indigo-200 bg-indigo-50/70 p-3 dark:border-indigo-900 dark:bg-indigo-950/30">
            <div>
              <div>{tx("当前内置版本：", "Installed: ")}<strong className="font-mono">{mc?.installed_version || "—"}</strong></div>
              <div className="mt-0.5 font-mono text-[10.5px] text-slate-500">{mc?.config.binary_path}</div>
            </div>
            <Button size="sm" variant="secondary" onClick={() => void checkLatestMagpie()} disabled={busyAction === "check_rel"}>
              <RefreshCw className={`h-3 w-3 ${busyAction === "check_rel" ? "animate-spin" : ""}`} />
              {tx("检查最新版", "Check Latest")}
            </Button>
          </div>
          {releaseInfo && (
            <div className="space-y-1 rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-[11px] dark:border-slate-800 dark:bg-slate-950">
              <div>{tx("官方最新版：", "Latest: ")}<strong>{releaseInfo.tag}</strong> · {releaseInfo.asset_name}</div>
              {releaseInfo.sha256 && <div className="truncate text-[10px] text-emerald-600">SHA-256: {releaseInfo.sha256}</div>}
            </div>
          )}
          <Input
            label={tx("自定义直链（留空则自动拉取官方最新版）", "Custom Binary URL (Leave empty for latest)")}
            value={customDownloadURL}
            onChange={(e) => setCustomDownloadURL(e.target.value)}
            placeholder="https://usemagpie.ai/files/..."
          />
        </div>
      </Modal>
    </div>
  );
}
