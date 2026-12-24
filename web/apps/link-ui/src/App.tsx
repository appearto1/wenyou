import React, { useEffect, useState } from "react";
import {
  ArrowRight,
  Bookmark,
  CheckCircle2,
  Cloud,
  Cpu,
  GitBranch,
  HardDrive,
  Lock,
  Plug,
  Plus,
  Puzzle,
  RefreshCw,
  Server,
  Share2,
  Shield,
  ShieldCheck,
  Sparkles,
  Wrench,
} from "lucide-react";
import { apiRequest, type PluginManifest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import { SchemaForm, type JSONSchemaObject } from "@mtsec/schema-form";
import { AppShell, type FeaturePlugin } from "@mtsec/shell";
import {
  AlertBanner,
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  Modal,
  OwlayLogo,
  OwlayTopologyAnimation,
  ProgressBar,
  Select,
  StatCard,
  Toast,
} from "@mtsec/ui";

const LINK_API = (import.meta.env.VITE_LINK_API as string) || "http://127.0.0.1:3425";

export function LinkUIApp() {
  const { locale, tx } = useI18n();
  const [activeTab, setActiveTab] = useState("mode");
  const [snapshot, setSnapshot] = useState<any>(null);
  const [cloudCatalog, setCloudCatalog] = useState<PluginManifest[]>([]);
  const [toast, setToast] = useState<{ tone: "info" | "success" | "warning" | "danger"; text: string } | null>(null);

  // 弹窗状态（全面替换页面平铺表单！）
  const [loginModalOpen, setLoginModalOpen] = useState(false);
  const [cloudURL, setCloudURL] = useState("http://127.0.0.1:8080");
  const [email, setEmail] = useState("demo@mtsec.dev");
  const [password, setPassword] = useState("demo123456");

  const [addProvModalOpen, setAddProvModalOpen] = useState(false);
  const [configPlugin, setConfigPlugin] = useState<PluginManifest | null>(null);
  const [pluginFormVals, setPluginFormVals] = useState<Record<string, unknown>>({});

  const [groupModalOpen, setGroupModalOpen] = useState(false);
  const [grpName, setGrpName] = useState("");
  const [grpStrategy, setGrpStrategy] = useState("smart");
  const [grpMembers, setGrpMembers] = useState<string[]>(["cloud"]);

  const [profileModalOpen, setProfileModalOpen] = useState(false);
  const [profName, setProfName] = useState("");
  const [profMode, setProfMode] = useState<"local" | "cloud" | "hybrid">("hybrid");
  const [profGroup, setProfGroup] = useState("default");
  const [profMask, setProfMask] = useState(false);

  const [wireModalAgent, setWireModalAgent] = useState<any>(null);
  const [wireModel, setWireModel] = useState("claude-sonnet-4-6");

  const [devModalOpen, setDevModalOpen] = useState(false);
  const [devFilePath, setDevFilePath] = useState("");

  const [maskModalOpen, setMaskModalOpen] = useState(false);
  const [maskWords, setMaskWords] = useState("");

  const [shareModalOpen, setShareModalOpen] = useState(false);
  const [paceMs, setPaceMs] = useState(500);
  const [maxConc, setMaxConc] = useState(2);

  async function refresh() {
    try {
      const data = await apiRequest<any>(LINK_API, "/api/local/state");
      setSnapshot(data);
      if (data?.state?.cloud_url) setCloudURL(data.state.cloud_url);
      if (data?.state?.masking_words) setMaskWords(data.state.masking_words.join(", "));
      if (data?.state?.share?.pace_millis !== undefined) setPaceMs(data.state.share.pace_millis);
      if (data?.state?.share?.max_concurrency) setMaxConc(data.state.share.max_concurrency);
    } catch {
      setToast({ tone: "danger", text: tx("无法连接本机 Link 守护进程：", "Link daemon unreachable on ") + LINK_API });
    }
  }

  async function syncCloudPlugins() {
    try {
      const res = await apiRequest<{ plugins: PluginManifest[] }>(LINK_API, "/api/local/plugins/cloud-catalog");
      setCloudCatalog(res.plugins || []);
      return res.plugins || [];
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("同步云端插件库失败", "Catalog sync failed") });
      return [];
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  const st = snapshot?.state || {};
  const sharing = snapshot?.sharing || {};
  const agents: Array<any> = snapshot?.agents || [];
  const providers: Array<any> = st.local_providers || [];
  const groups: Array<any> = st.routing_groups || [];
  const profilesObj: Record<string, any> = st.profiles || {};
  const profilesList = Object.values(profilesObj);

  const modeCards = [
    { id: "local" as const, title: tx("模式一 · 纯本地免登录", "Mode 1 · Pure Local"), desc: tx("免账号运行本地签名插件与自备密钥，支持本地脱敏与协议互转。", "Zero-account local plugins with on-device masking."), icon: <HardDrive className="h-5 w-5" /> },
    { id: "cloud" as const, title: tx("模式二 · 云端账号一键直连", "Mode 2 · Cloud Direct"), desc: tx("登录同步云端账户余额与线路，免手配 sk-mt 密钥。", "Zero manual key setup — direct sync to MTSEC Cloud."), icon: <Cloud className="h-5 w-5" /> },
    { id: "hybrid" as const, title: tx("模式三 · 云地混编自动兜底", "Mode 3 · Hybrid Fallback"), desc: tx("优先消耗本地订阅，撞 429 或额度耗尽自动回退云端高稳池。", "Use local quota first, auto-fallback to Cloud on 429."), icon: <Sparkles className="h-5 w-5" /> },
  ];

  const features: FeaturePlugin[] = [
    {
      id: "mode",
      group: tx("连接器中枢", "Hub"),
      label: tx("总览与三模式", "Overview & Modes"),
      icon: <Cloud className="h-4 w-4" />,
      render: () => (
        <div className="space-y-6">
          <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-gradient-to-r from-emerald-600 via-teal-600 to-cyan-600 px-6 py-4 text-white shadow-md">
              <div className="flex items-center gap-3">
                <OwlayLogo size={40} variant="link" animated />
                <div>
                  <div className="text-sm font-bold tracking-tight">
                    OwlayAI Link · {tx("猫头鹰本地智能网关", "Local AI Relay Connector")}
                  </div>
                  <div className="text-xs text-emerald-100">
                    {tx("监听", "Listening")}: <span className="font-mono">{st.listen_addr || "127.0.0.1:3425"}</span> ·{" "}
                    {st.mode === "local" ? tx("纯本地供应商", "Local Only") : st.mode === "cloud" ? tx("猫头鹰云端直连", "Cloud Relay") : tx("本地优先 → 猫头鹰云端兜底", "Local → Cloud Fallback")}
                  </div>
                </div>
              </div>
              <div className="flex flex-wrap gap-2">
                <button
                  type="button"
                  onClick={() => setLoginModalOpen(true)}
                  className="cursor-pointer rounded-xl bg-white px-4 py-2 text-xs font-semibold text-teal-800 shadow-xs transition hover:bg-emerald-50"
                >
                  {st.account_email ? `${tx("云端账号：", "Cloud: ")}${st.account_email}` : tx("登录猫头鹰云端", "Sign In to OwlayAI")}
                </button>
                <button
                  type="button"
                  onClick={() => setShareModalOpen(true)}
                  className="cursor-pointer rounded-xl border border-white/30 bg-white/10 px-4 py-2 text-xs font-semibold text-white transition hover:bg-white/20"
                >
                  {sharing.running ? tx("共享运行中 · 管理", "Sharing Live") : tx("开启共享赚收益", "Share & Earn")}
                </button>
              </div>
            </div>
            <OwlayTopologyAnimation
              variant="link"
              locale={locale}
              wiredCount={agents.filter((a) => a.wired).length}
              listenAddr={st.listen_addr || "127.0.0.1:3425"}
            />
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label={tx("当前模式", "Mode")} value={st.mode === "local" ? tx("纯本地", "LOCAL") : st.mode === "cloud" ? tx("云端直连", "CLOUD") : tx("云地混编", "HYBRID")} icon={<Sparkles className="h-4 w-4" />} tone="indigo" />
            <StatCard label={tx("本地供应商 / 路由组", "Providers / Groups")} value={`${providers.length} / ${groups.length}`} hint={tx("含内置云端提供方", "Plus Cloud super-provider")} icon={<Server className="h-4 w-4" />} tone="emerald" />
            <StatCard label={tx("已托管 Coding Agent", "Wired Agents")} value={`${agents.filter((a) => a.wired).length} / ${agents.length}`} hint="Claude / Codex / DSH / OpenCode" icon={<Plug className="h-4 w-4" />} tone="sky" />
            <StatCard label={tx("共享节点状态", "Shared Node")} value={sharing.running ? tx("在线", "LIVE") : tx("未开启", "OFFLINE")} hint={`${tx("已服务", "Served")} ${sharing.served_requests || 0}`} icon={<Share2 className="h-4 w-4" />} tone="violet" />
          </div>

          <Card title={tx("运行模式一键热切换", "Instant Operating Mode Switch")} subtitle={tx("无需重启任何 Coding Agent，实时生效", "Takes effect immediately without restarting agents")}>
            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
              {modeCards.map((mc) => {
                const active = (st.mode || "hybrid") === mc.id;
                return (
                  <button
                    key={mc.id}
                    type="button"
                    onClick={async () => {
                      await apiRequest(LINK_API, "/api/local/settings", { method: "PUT", body: { mode: mc.id } });
                      setToast({ tone: "success", text: tx(`已切换为「${mc.title}」`, `Switched to ${mc.title}`) });
                      void refresh();
                    }}
                    className={`cursor-pointer rounded-2xl border p-4 text-left transition ${
                      active
                        ? "border-emerald-500 bg-emerald-50/70 ring-2 ring-emerald-500/20 dark:border-emerald-500/80 dark:bg-emerald-950/40"
                        : "border-slate-200 bg-slate-50/60 hover:border-slate-300 hover:bg-white dark:border-slate-800 dark:bg-slate-950/60"
                    }`}
                  >
                    <div className="mb-3 flex items-center justify-between">
                      <span className={active ? "text-emerald-600" : "text-slate-400"}>{mc.icon}</span>
                      {active && <Badge tone="emerald">{tx("生效中", "Active")}</Badge>}
                    </div>
                    <div className="text-sm font-semibold text-slate-900 dark:text-white">{mc.title}</div>
                    <p className="mt-1.5 text-xs leading-relaxed text-slate-500">{mc.desc}</p>
                  </button>
                );
              })}
            </div>
          </Card>
        </div>
      ),
    },
    {
      id: "providers",
      group: tx("供应商与路由", "Providers & Routing"),
      label: tx("供应商池与额度", "Providers & Quotas"),
      icon: <Server className="h-4 w-4" />,
      badge: String(providers.length + 1),
      render: () => (
        <div className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs text-slate-500">
              {tx("把 MTSEC 云端中转站与本机已装签名插件供应商统一池化，实时监控剩余额度进度与重置窗口。", "Pool MTSEC Cloud Relay alongside local signed plugin providers with real-time quota progress.")}
            </p>
            <Button
              onClick={async () => {
                if (cloudCatalog.length === 0) await syncCloudPlugins();
                setConfigPlugin(null);
                setAddProvModalOpen(true);
              }}
            >
              <Plus className="h-4 w-4" /> {tx("从云端插件库添加供应商", "Add Provider")}
            </Button>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {/* 内置一等公民：MTSEC 云端中转站 */}
            <Card
              title="MTSEC Cloud Relay（云端超级提供方）"
              subtitle={st.cloud_url || "http://127.0.0.1:8080"}
              action={
                <Badge dot tone={st.account_email ? "emerald" : "amber"}>
                  {st.account_email ? tx("已登录直连", "Connected") : tx("未登录", "Signed Out")}
                </Badge>
              }
            >
              <p className="mb-4 text-xs text-slate-500">
                {tx("在「云地混编」模式下作为自动高稳兜底；支持在云端切换官稳池、经济池与共享池。", "Acts as automatic high-stability fallback in Hybrid mode across Official, Economy, and Shared pools.")}
              </p>
              <div className="flex justify-end">
                <Button size="sm" variant="secondary" onClick={() => setLoginModalOpen(true)}>
                  {st.account_email ? tx("切换账号", "Switch Account") : tx("立即登录", "Sign In")}
                </Button>
              </div>
            </Card>

            {providers.map((p) => {
              const pct = Math.round((p.quota_remaining ?? 1) * 100);
              return (
                <Card
                  key={p.id}
                  title={p.name}
                  subtitle={`${p.base_url} · ${(p.models || []).join(", ")}`}
                  action={
                    <Badge tone={p.plugin_trust === "dev_unsigned" ? "amber" : "emerald"}>
                      {p.plugin_trust === "dev_unsigned" ? tx("本地调试未签名", "dev_unsigned") : tx("云端签名", "Signed")}
                    </Badge>
                  }
                >
                  <div className="mb-4 space-y-1.5">
                    <div className="flex justify-between text-xs text-slate-500">
                      <span>{tx("剩余额度估算", "Quota Remaining")}</span>
                      <span className="font-mono font-semibold">{pct}%</span>
                    </div>
                    <ProgressBar value={pct} tone={pct > 30 ? "emerald" : "rose"} />
                  </div>
                  <div className="flex justify-end">
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={async () => {
                        await apiRequest(LINK_API, `/api/local/providers/${p.id}`, { method: "DELETE" });
                        setToast({ tone: "info", text: tx("已移除本地供应商", "Removed local provider") });
                        void refresh();
                      }}
                    >
                      {tx("移除", "Remove")}
                    </Button>
                  </div>
                </Card>
              );
            })}
          </div>
        </div>
      ),
    },
    {
      id: "groups",
      group: tx("供应商与路由", "Providers & Routing"),
      label: tx("本地路由分组", "Routing Groups"),
      icon: <GitBranch className="h-4 w-4" />,
      badge: String(groups.length),
      render: () => (
        <div className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs text-slate-500">{tx("把本地订阅账号与 MTSEC 云端中转站编入同一路由组，支持 smart / order / pace / rotate / usage 策略。", "Compose local providers and MTSEC Cloud into unified failover/smart routing groups.")}</p>
            <Button onClick={() => { setGrpName(""); setGrpStrategy("smart"); setGrpMembers(["cloud"]); setGroupModalOpen(true); }}>
              <Plus className="h-4 w-4" /> {tx("新建本地路由组", "New Routing Group")}
            </Button>
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {groups.map((g) => (
              <Card key={g.name} title={g.name} subtitle={`${tx("调度策略：", "Strategy: ")}${g.strategy}`} action={<Badge tone="indigo">{g.strategy}</Badge>}>
                <div className="mb-4 flex flex-wrap items-center gap-1.5 text-xs">
                  {(g.provider_ids || []).map((pid: string, idx: number) => (
                    <React.Fragment key={pid}>
                      {idx > 0 && <ArrowRight className="h-3 w-3 text-slate-400" />}
                      <Badge tone={pid === "cloud" ? "emerald" : "sky"}>{pid === "cloud" ? "MTSEC Cloud" : pid}</Badge>
                    </React.Fragment>
                  ))}
                </div>
                {g.name !== "default" && (
                  <div className="flex justify-end">
                    <Button size="sm" variant="danger" onClick={async () => { await apiRequest(LINK_API, `/api/local/groups/${g.name}`, { method: "DELETE" }); void refresh(); }}>
                      {tx("删除", "Delete")}
                    </Button>
                  </div>
                )}
              </Card>
            ))}
          </div>
        </div>
      ),
    },
    {
      id: "agents",
      group: tx("连接器中枢", "Hub"),
      label: tx("Coding Agent 托管", "Coding Agents"),
      icon: <Plug className="h-4 w-4" />,
      badge: String(agents.filter((a) => a.wired).length),
      render: () => (
        <Card title={tx("外科手术式 Agent 托管", "Surgical Agent Configuration Wiring")} subtitle={tx("自动原子修改配置并备份原文件，一键「解除托管」可 100% 无损恢复", "Atomic config wiring with automatic backup & lossless restore")}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {agents.map((a) => (
              <div key={a.agent_id} className="flex flex-col justify-between rounded-2xl border border-slate-200 bg-slate-50/70 p-4 dark:border-slate-800 dark:bg-slate-950">
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold text-slate-900 dark:text-white">{a.display_name}</span>
                    <Badge dot tone={a.wired ? "emerald" : "neutral"}>{a.wired ? `${tx("已托管", "Wired")} (${a.active_model || "auto"})` : tx("未托管", "Unwired")}</Badge>
                  </div>
                  <div className="mt-1 truncate font-mono text-[11px] text-slate-500">{a.config_path}</div>
                </div>
                <div className="mt-4 flex justify-end gap-2">
                  {a.wired ? (
                    <Button size="sm" variant="danger" onClick={async () => { await apiRequest(LINK_API, `/api/local/agents/${a.agent_id}/disconnect`, { method: "POST" }); setToast({ tone: "info", text: tx(`已无损还原 ${a.display_name}`, `Restored ${a.display_name}`) }); void refresh(); }}>
                      {tx("解除托管并还原", "Disconnect")}
                    </Button>
                  ) : (
                    <Button size="sm" onClick={() => { setWireModalAgent(a); setWireModel(a.agent_id === "claude-code" ? "claude-sonnet-4-6" : a.agent_id === "dsh" ? "deepseek-v4" : "gpt-5.4"); }}>
                      {tx("配置并接入", "Wire to Link")}
                    </Button>
                  )}
                </div>
              </div>
            ))}
          </div>
        </Card>
      ),
    },
    {
      id: "profiles",
      group: tx("供应商与路由", "Providers & Routing"),
      label: tx("场景方案 (Profiles)", "Profiles"),
      icon: <Bookmark className="h-4 w-4" />,
      badge: String(profilesList.length),
      render: () => (
        <div className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs text-slate-500">{tx("参考 Magpie Profile 体验：把运行模式、默认路由组与脱敏策略保存为场景方案，一键切换。", "Save mode, routing group, and secret masking presets as one-click Profiles.")}</p>
            <Button onClick={() => { setProfName(""); setProfMode("hybrid"); setProfGroup("default"); setProfMask(false); setProfileModalOpen(true); }}>
              <Plus className="h-4 w-4" /> {tx("新建场景方案", "New Profile")}
            </Button>
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {profilesList.map((pr: any) => (
              <Card key={pr.name} title={pr.name} subtitle={`${tx("模式：", "Mode: ")}${pr.mode} · ${tx("路由组：", "Group: ")}${pr.default_group}`}>
                <div className="mb-4 flex gap-1.5">
                  <Badge tone="indigo">{pr.mode}</Badge>
                  {pr.masking_enabled && <Badge tone="emerald">{tx("自动脱敏", "Masking ON")}</Badge>}
                </div>
                <div className="flex justify-end gap-2">
                  <Button
                    size="sm"
                    onClick={async () => {
                      await apiRequest(LINK_API, `/api/local/profiles/${pr.name}/use`, { method: "POST" });
                      setToast({ tone: "success", text: tx(`已激活场景方案「${pr.name}」！`, `Applied profile ${pr.name}!`) });
                      void refresh();
                    }}
                  >
                    {tx("一键激活", "Apply Profile")}
                  </Button>
                  <Button size="sm" variant="danger" onClick={async () => { await apiRequest(LINK_API, `/api/local/profiles/${pr.name}`, { method: "DELETE" }); void refresh(); }}>
                    {tx("删除", "Delete")}
                  </Button>
                </div>
              </Card>
            ))}
          </div>
        </div>
      ),
    },
    {
      id: "plugins",
      group: tx("插件与安全", "Plugins & Security"),
      label: tx("云端插件库与调试", "Plugins & Dev"),
      icon: <Puzzle className="h-4 w-4" />,
      render: () => (
        <div className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs text-slate-500">{tx("默认仅拉取您的云端自有 Ed25519 签名插件库；支持极客单独开启本地未签名调试沙箱（禁入共享池）。", "Default store uses your Cloud Ed25519 Signed Registry; optional local dev sandbox is strictly isolated from sharing.")}</p>
            <div className="flex gap-2">
              <Button size="sm" variant="secondary" onClick={async () => { await syncCloudPlugins(); setToast({ tone: "success", text: tx("已同步云端签名插件库", "Synced Cloud Plugin Store") }); }}>
                <RefreshCw className="h-3.5 w-3.5" /> {tx("同步云端库", "Sync Cloud")}
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDevModalOpen(true)}>
                <Wrench className="h-3.5 w-3.5" /> {tx("开发者调试模式", "Dev Debug")}
              </Button>
            </div>
          </div>

          {cloudCatalog.length === 0 ? (
            <EmptyState title={tx("点击右上角「同步云端库」获取已审核插件", "Click Sync Cloud to load signed plugins")} description={tx("后台运营在 Magpie 市场审核签发的新插件会实时出现在这里。", "Plugins audited & signed in Admin Console appear here immediately.")} />
          ) : (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              {cloudCatalog.map((p) => (
                <Card key={p.id} title={`${p.name} · v${p.version}`} subtitle={p.id} action={<Badge tone="emerald"><ShieldCheck className="h-3 w-3" /> {tx("Ed25519 签名", "Signed")}</Badge>}>
                  <p className="mb-4 text-xs text-slate-500">{p.description}</p>
                  <div className="flex items-center justify-between">
                    <div className="flex gap-1.5">
                      <Badge tone="sky">
                        {p.kind === "provider" ? tx("供应商插件", "Provider") : p.kind === "middleware" ? tx("网关中间件", "Middleware") : p.kind}
                      </Badge>
                      {p.sharable && <Badge tone="violet">{tx("支持共享", "Sharable")}</Badge>}
                    </div>
                    <Button
                      size="sm"
                      onClick={async () => {
                        await apiRequest(LINK_API, "/api/local/plugins/install", { method: "POST", body: { plugin_id: p.id } });
                        setConfigPlugin(p);
                        setPluginFormVals({});
                        setAddProvModalOpen(true);
                        setToast({ tone: "success", text: tx(`Ed25519 验签通过！请配置 ${p.name}`, `Verified ${p.name}!`) });
                        void refresh();
                      }}
                    >
                      {tx("验签安装并配置", "Install & Configure")}
                    </Button>
                  </div>
                </Card>
              ))}
            </div>
          )}
        </div>
      ),
    },
    {
      id: "security",
      group: tx("插件与安全", "Plugins & Security"),
      label: tx("隐私脱敏与共享节点", "Masking & Share"),
      icon: <Shield className="h-4 w-4" />,
      render: () => (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
          <Card
            title={tx("本机双向隐私脱敏引擎", "On-Device Bidirectional Secret Masking")}
            subtitle={tx("Prompt 出本机自动打码，回包流式自动还原，代码照常跑且密钥绝不外泄", "Masks secrets outbound and restores them cleanly in streamed responses")}
            action={<Badge dot tone={st.masking_enabled ? "emerald" : "neutral"}>{st.masking_enabled ? tx("已开启", "ON") : tx("已关闭", "OFF")}</Badge>}
          >
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant={st.masking_enabled ? "secondary" : "primary"}
                onClick={async () => {
                  await apiRequest(LINK_API, "/api/local/settings", { method: "PUT", body: { masking_enabled: !st.masking_enabled } });
                  void refresh();
                }}
              >
                {st.masking_enabled ? tx("关闭全局脱敏", "Disable") : tx("开启全局脱敏", "Enable Masking")}
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setMaskModalOpen(true)}>
                {tx("编辑自定义敏感词典", "Edit Custom Words")}
              </Button>
            </div>
          </Card>

          <Card
            title={tx("共享闲置算力节点（赚 80% 分成）", "Shared Edge Node (Earn 80% Split)")}
            subtitle={tx("通过加密 WSS 反向隧道接单，停止时自动发 DRAIN 排空在途请求", "Reverse WSS tunnel with Pace protection & graceful DRAIN shutdown")}
            action={<Badge dot tone={sharing.running ? "violet" : "neutral"}>{sharing.running ? tx("在线接单", "LIVE") : tx("未开启", "OFFLINE")}</Badge>}
          >
            <div className="flex flex-wrap gap-2">
              <Button size="sm" onClick={() => setShareModalOpen(true)}>
                {sharing.running ? tx("管理共享参数 / 优雅下线", "Manage / Drain Stop") : tx("配置并开启共享", "Configure & Start Sharing")}
              </Button>
            </div>
          </Card>
        </div>
      ),
    },
  ];

  return (
    <>
      <AppShell
        brand="OwlayAI Link"
        subtitle={tx("本地网关与算力连接器", "Local AI Gateway Connector")}
        brandLogo={<OwlayLogo size={36} variant="link" animated />}
        accentGradient="from-emerald-500 via-teal-600 to-cyan-600"
        features={features}
        activeId={activeTab}
        onSelect={setActiveTab}
        topbarBadges={
          <div className="flex items-center gap-2">
            {st.enterprise_lock && <Badge dot tone="sky"><Lock className="h-3 w-3" /> {tx("企业合规锁", "Enterprise Lock")}</Badge>}
            {st.dev_debug_mode && <Badge dot tone="amber">{tx("开发者调试", "Dev Debug")}</Badge>}
            {sharing.running && <Badge dot tone="violet"><Cpu className="h-3 w-3" /> {tx("共享在线", "Sharing Live")}</Badge>}
          </div>
        }
        topbarRight={
          <Button size="sm" variant="ghost" title={tx("刷新本地状态", "Refresh")} onClick={() => void refresh()}>
            <RefreshCw className="h-3.5 w-3.5" />
          </Button>
        }
        sidebarFooter={
          <div className="rounded-xl border border-slate-200/80 bg-gradient-to-br from-white to-emerald-50/40 px-3 py-2.5 text-[11px] dark:border-white/[0.08] dark:from-white/[0.04] dark:to-emerald-500/[0.06]">
            <div className="flex items-center justify-between font-bold text-slate-800 dark:text-slate-100">
              <span>OwlayAI Link</span>
              <span className="h-2 w-2 rounded-full bg-emerald-500" />
            </div>
            <div className="mt-1 font-mono text-[10.5px] text-slate-500 dark:text-slate-400">
              {st.listen_addr || "127.0.0.1:3425"}
            </div>
          </div>
        }
        user={{
          name: st.account_email ? String(st.account_email).split("@")[0] : tx("本地用户", "Local User"),
          email: st.account_email || st.listen_addr || "127.0.0.1:3425",
          roleLabel: st.account_email ? tx("已连云端账号", "Cloud Synced") : tx("纯本地模式", "Local Mode"),
          roleTone: st.account_email ? "emerald" : "indigo",
          onSwitchAccount: () => setLoginModalOpen(true),
          onOpenSettings: () => setActiveTab("security"),
        }}
      />

      {/* 弹窗 1：云端账号登录 */}
      <Modal
        open={loginModalOpen}
        onClose={() => setLoginModalOpen(false)}
        size="md"
        title={tx("登录 MTSEC 云端中转站账号", "Sign In to MTSEC Cloud Relay")}
        subtitle={tx("免手配 API Key，自动同步空间余额与 Ed25519 签名插件公钥", "Zero manual key setup — syncs wallets and signed plugin public key")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setLoginModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                try {
                  await apiRequest(LINK_API, "/api/local/cloud/login", { method: "POST", body: { cloud_url: cloudURL, email, password } });
                  setLoginModalOpen(false);
                  setToast({ tone: "success", text: tx("已登录云端账号并同步签名插件库公钥！", "Signed in to Cloud Relay!") });
                  void refresh();
                  void syncCloudPlugins();
                } catch (err) {
                  setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("登录失败", "Login failed") });
                }
              }}
            >
              {tx("登录并同步", "Sign In & Sync")}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <Input label={tx("中转站地址", "Cloud Relay URL")} value={cloudURL} onChange={(e) => setCloudURL(e.target.value)} />
          <Input label={tx("账号邮箱", "Email")} value={email} onChange={(e) => setEmail(e.target.value)} />
          <Input label={tx("登录密码", "Password")} type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </div>
      </Modal>

      {/* 弹窗 2：从云端签名插件库添加本地供应商（自动 SchemaForm） */}
      <Modal
        open={addProvModalOpen}
        onClose={() => setAddProvModalOpen(false)}
        size="xl"
        title={configPlugin ? `${tx("配置供应商", "Configure Provider")} · ${configPlugin.name}` : tx("从云端签名插件库选择供应商", "Pick Signed Provider from Cloud Registry")}
        subtitle={tx("您的本地 API Key 仅保存于本机，永不上传至中转站服务器", "Local credentials stay 100% on your machine")}
      >
        {!configPlugin ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {cloudCatalog.filter((p) => p.kind === "provider").map((p) => (
              <button
                key={p.id}
                type="button"
                onClick={() => { setConfigPlugin(p); setPluginFormVals({}); }}
                className="cursor-pointer rounded-xl border border-slate-200 bg-slate-50/70 p-4 text-left transition hover:border-emerald-500 dark:border-slate-800 dark:bg-slate-950"
              >
                <div className="flex items-center justify-between">
                  <span className="text-sm font-semibold">{p.name}</span>
                  <Badge tone="emerald">Ed25519</Badge>
                </div>
                <p className="mt-1 text-xs text-slate-500">{p.description}</p>
              </button>
            ))}
          </div>
        ) : (
          <SchemaForm
            schema={configPlugin.config_schema as JSONSchemaObject}
            values={pluginFormVals}
            onChange={setPluginFormVals}
            submitLabel={tx("保存至本地供应商池", "Save Local Provider")}
            onSubmit={async () => {
              await apiRequest(LINK_API, "/api/local/providers", {
                method: "POST",
                body: {
                  id: configPlugin.id,
                  name: configPlugin.name,
                  plugin_id: configPlugin.id,
                  plugin_trust: "cloud_signed",
                  driver_id: "native_http",
                  wire_protocol: configPlugin.id.includes("claude") ? "anthropic_messages" : "openai_chat",
                  base_url: String(pluginFormVals.base_url || "https://api.deepseek.com/v1"),
                  api_key: String(pluginFormVals.api_key || ""),
                  models: configPlugin.models || ["*"],
                  enabled: true,
                  quota_remaining: 1.0,
                },
              });
              setAddProvModalOpen(false);
              setToast({ tone: "success", text: tx(`已添加本地供应商：${configPlugin.name}`, `Added ${configPlugin.name}`) });
              void refresh();
            }}
          />
        )}
      </Modal>

      {/* 弹窗 3：新建本地路由分组 */}
      <Modal
        open={groupModalOpen}
        onClose={() => setGroupModalOpen(false)}
        title={tx("新建本地路由分组", "New Local Routing Group")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setGroupModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(LINK_API, "/api/local/groups", { method: "POST", body: { name: grpName, strategy: grpStrategy, provider_ids: grpMembers } });
                setGroupModalOpen(false);
                setToast({ tone: "success", text: tx(`已创建路由分组「${grpName}」`, `Created group ${grpName}`) });
                void refresh();
              }}
            >
              {tx("保存分组", "Save Group")}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <Input label={tx("分组名称", "Group Name")} value={grpName} onChange={(e) => setGrpName(e.target.value)} placeholder={tx("例如：coding-fallback", "e.g. coding-fallback")} />
          <Select label={tx("调度策略", "Routing Strategy")} value={grpStrategy} onChange={(e) => setGrpStrategy(e.target.value)}>
            <option value="smart">{tx("smart — 额度窗口临近优先", "smart — Soonest Reset First")}</option>
            <option value="order">{tx("order — 顺序主备回退", "order — Sequential Failover")}</option>
            <option value="pace">{tx("pace — 温和限速护号", "pace — Paced")}</option>
            <option value="rotate">{tx("rotate — 轮询负载均衡", "rotate — Round Robin")}</option>
            <option value="usage">{tx("usage — 最低占用优先", "usage — Least Used")}</option>
          </Select>
          <div className="space-y-1.5">
            <div className="text-xs font-medium text-slate-600">{tx("选择组内供应商（支持与 MTSEC 云端混编）", "Select Group Members")}</div>
            <div className="flex flex-wrap gap-2">
              {[{ id: "cloud", name: "MTSEC Cloud（云端兜底）" }, ...providers].map((p) => {
                const on = grpMembers.includes(p.id);
                return (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => setGrpMembers((prev) => (on ? prev.filter((x) => x !== p.id) : [...prev, p.id]))}
                    className={`cursor-pointer rounded-xl border px-3 py-1.5 text-xs ${on ? "border-emerald-500 bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-200" : "border-slate-200 dark:border-slate-700"}`}
                  >
                    {p.name}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      </Modal>

      {/* 弹窗 4：新建场景方案 Profile */}
      <Modal
        open={profileModalOpen}
        onClose={() => setProfileModalOpen(false)}
        title={tx("新建场景方案（Profile）", "New Profile Preset")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setProfileModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(LINK_API, "/api/local/profiles", { method: "POST", body: { name: profName, mode: profMode, default_group: profGroup, masking_enabled: profMask } });
                setProfileModalOpen(false);
                setToast({ tone: "success", text: tx(`已保存场景方案「${profName}」`, `Saved profile ${profName}`) });
                void refresh();
              }}
            >
              {tx("保存方案", "Save Profile")}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <Input label={tx("方案名称", "Profile Name")} value={profName} onChange={(e) => setProfName(e.target.value)} placeholder={tx("例如：省钱夜间 Coding", "e.g. Budget Night Coding")} />
          <Select label={tx("运行模式", "Mode")} value={profMode} onChange={(e) => setProfMode(e.target.value as any)}>
            <option value="hybrid">{tx("云地混编", "Hybrid")}</option>
            <option value="local">{tx("纯本地", "Local")}</option>
            <option value="cloud">{tx("云端直连", "Cloud")}</option>
          </Select>
          <Select label={tx("默认路由组", "Default Group")} value={profGroup} onChange={(e) => setProfGroup(e.target.value)}>
            {groups.map((g) => <option key={g.name} value={g.name}>{g.name}</option>)}
          </Select>
          <label className="flex items-center gap-2 text-xs">
            <input type="checkbox" checked={profMask} onChange={(e) => setProfMask(e.target.checked)} />
            {tx("激活此方案时自动开启双向隐私脱敏", "Enable bidirectional secret masking when active")}
          </label>
        </div>
      </Modal>

      {/* 弹窗 5：托管 Coding Agent 选择模型 */}
      <Modal
        open={Boolean(wireModalAgent)}
        onClose={() => setWireModalAgent(null)}
        size="md"
        title={wireModalAgent ? `${tx("托管接入", "Wire Agent")} · ${wireModalAgent.display_name}` : ""}
        subtitle={tx("将自动备份原配置文件并写入 127.0.0.1:3425 路由", "Backs up original config and wires to 127.0.0.1:3425")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setWireModalAgent(null)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                if (!wireModalAgent) return;
                await apiRequest(LINK_API, `/api/local/agents/${wireModalAgent.agent_id}/wire`, { method: "POST", body: { model: wireModel } });
                setWireModalAgent(null);
                setToast({ tone: "success", text: tx("已原子写入配置并完成托管！", "Agent wired cleanly!") });
                void refresh();
              }}
            >
              {tx("确认写入并托管", "Confirm Wire")}
            </Button>
          </>
        }
      >
        <Select label={tx("默认绑定模型", "Default Target Model")} value={wireModel} onChange={(e) => setWireModel(e.target.value)}>
          <option value="claude-sonnet-4-6">claude-sonnet-4-6</option>
          <option value="gpt-5.4">gpt-5.4</option>
          <option value="deepseek-v4">deepseek-v4</option>
        </Select>
      </Modal>

      {/* 弹窗 6：极客开发者调试模式 */}
      <Modal
        open={devModalOpen}
        onClose={() => setDevModalOpen(false)}
        title={tx("极客本地开发者调试沙箱（dev_unsigned）", "Local Developer Debug Sandbox")}
        subtitle={tx("仅限本机自用：系统内核硬禁止未签名插件进入共享节点池与企业空间", "Strictly local-only: unsigned plugins are barred from Shared Edge Pool & Enterprise Lock")}
      >
        <div className="space-y-4">
          <div className="flex items-center justify-between rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs text-amber-900 dark:border-amber-800 dark:bg-amber-950/50 dark:text-amber-200">
            <span>{tx("开发者调试模式：", "Dev Debug Mode: ")}<strong>{st.dev_debug_mode ? tx("已开启", "ENABLED") : tx("已关闭", "DISABLED")}</strong></span>
            <Button size="sm" variant={st.dev_debug_mode ? "danger" : "primary"} onClick={async () => { await apiRequest(LINK_API, "/api/local/settings", { method: "PUT", body: { dev_debug_mode: !st.dev_debug_mode } }); void refresh(); }}>
              {st.dev_debug_mode ? tx("关闭", "Disable") : tx("开启", "Enable")}
            </Button>
          </div>
          <Input label={tx("本地 .mjs 插件绝对路径", "Local .mjs Plugin Path")} value={devFilePath} onChange={(e) => setDevFilePath(e.target.value)} />
          <Button
            disabled={!st.dev_debug_mode}
            onClick={async () => {
              try {
                await apiRequest(LINK_API, "/api/local/plugins/dev-install", { method: "POST", body: { file_path: devFilePath, models: ["*"] } });
                setDevModalOpen(false);
                setToast({ tone: "warning", text: tx("已加载未签名调试插件（本地沙箱隔离）", "Loaded unsigned dev plugin locally") });
                void refresh();
              } catch (err) {
                setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("加载失败", "Failed") });
              }
            }}
          >
            {tx("加载本地插件", "Load Plugin")}
          </Button>
        </div>
      </Modal>

      {/* 弹窗 7：自定义隐私脱敏词典 */}
      <Modal
        open={maskModalOpen}
        onClose={() => setMaskModalOpen(false)}
        size="md"
        title={tx("自定义隐私脱敏敏感词典", "Custom Secret Redaction Dictionary")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setMaskModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                const words = maskWords.split(",").map((w) => w.trim()).filter(Boolean);
                await apiRequest(LINK_API, "/api/local/settings", { method: "PUT", body: { masking_words: words } });
                setMaskModalOpen(false);
                setToast({ tone: "success", text: tx("脱敏词典已生效！", "Redaction words saved!") });
                void refresh();
              }}
            >
              {tx("保存词典", "Save")}
            </Button>
          </>
        }
      >
        <Input label={tx("敏感词（英文逗号分隔）", "Sensitive Terms (comma-separated)")} value={maskWords} onChange={(e) => setMaskWords(e.target.value)} placeholder="MyCompanySecret, InternalDBPass" />
      </Modal>

      {/* 弹窗 8：共享算力赚收益控制 */}
      <Modal
        open={shareModalOpen}
        onClose={() => setShareModalOpen(false)}
        title={tx("共享节点模式（WSS 反向隧道赚 80% 分成）", "Shared Edge Node Control")}
        subtitle={tx("仅允许云端已签名插件接入；停止时自动发送 DRAIN 排空在途请求", "Cloud-signed plugins only · Graceful DRAIN on stop")}
        footer={
          sharing.running ? (
            <Button variant="danger" onClick={async () => { await apiRequest(LINK_API, "/api/local/share/stop", { method: "POST" }); setShareModalOpen(false); setToast({ tone: "info", text: tx("已发 DRAIN 信号并优雅停止共享节点", "Gracefully drained & stopped shared node") }); void refresh(); }}>
              {tx("优雅排空并停止 (DRAIN)", "Drain & Stop")}
            </Button>
          ) : (
            <>
              <Button variant="secondary" onClick={() => setShareModalOpen(false)}>{tx("取消", "Cancel")}</Button>
              <Button
                onClick={async () => {
                  try {
                    await apiRequest(LINK_API, "/api/local/share/start", { method: "POST", body: { max_concurrency: maxConc, pace_millis: paceMs } });
                    setShareModalOpen(false);
                    setToast({ tone: "success", text: tx("共享节点已连入云端开始赚收益！", "Shared node online!") });
                    void refresh();
                  } catch (err) {
                    setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("启动共享失败", "Failed to start sharing") });
                  }
                }}
              >
                {tx("启动共享节点", "Start Sharing")}
              </Button>
            </>
          )
        }
      >
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Input label={tx("最大并发流数", "Max Concurrency")} type="number" value={maxConc} onChange={(e) => setMaxConc(Number(e.target.value))} />
          <Input label={tx("Pace 温和护号间隔 (ms)", "Pace Interval (ms)")} type="number" value={paceMs} onChange={(e) => setPaceMs(Number(e.target.value))} />
        </div>
      </Modal>

      <Toast toast={toast} onClose={() => setToast(null)} />
    </>
  );
}
