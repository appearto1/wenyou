import React, { useEffect, useState } from "react";
import {
  ArrowRight,
  Bookmark,
  CheckCircle2,
  EyeOff,
  Gift,
  Layers,
  Play,
  Plus,
  Save,
  Search,
  Share2,
  Shield,
  Sliders,
  Sparkles,
  Trash2,
  Wallet as WalletIcon,
} from "lucide-react";
import { apiRequest, type Wallet } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
  AlertBanner,
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  Modal,
  ProgressBar,
  Select,
  StatCard,
  formatMicroCredits,
} from "@mtsec/ui";

type ToastSetter = (t: { tone: "info" | "success" | "warning" | "danger"; text: string } | null) => void;

// =============================================================================
// 1. 用户个人意图路由（Intent Routing + 实时决策模拟）
// =============================================================================
export function PortalIntentView({
  apiBase,
  token,
  intentCfg,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  intentCfg: any;
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [prompt, setPrompt] = useState("帮我重构这个 TypeScript 模块架构并写好单元测试");
  const [simResult, setSimResult] = useState<any>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [editId, setEditId] = useState("");
  const [name, setName] = useState("");
  const [desc, setDesc] = useState("");
  const [keywords, setKeywords] = useState("");
  const [targetModel, setTargetModel] = useState("claude-sonnet-4-6");
  const [targetGroup, setTargetGroup] = useState("grp_official");
  const [priority, setPriority] = useState(5);

  if (!intentCfg) return <EmptyState title={tx("正在加载意图路由配置...", "Loading intent routing...")} />;

  async function saveRule() {
    const rule = {
      id: editId,
      name,
      description: desc,
      keywords: keywords.split(",").map((s) => s.trim()).filter(Boolean),
      target_model: targetModel,
      target_group: targetGroup,
      priority,
      enabled: true,
    };
    const exists = (intentCfg.rules || []).some((r: any) => r.id === editId && editId !== "");
    const nextRules = exists
      ? intentCfg.rules.map((r: any) => (r.id === editId ? rule : r))
      : [...(intentCfg.rules || []), rule];
    await apiRequest(apiBase, "/api/v1/portal/intent", {
      method: "PUT",
      token,
      body: { ...intentCfg, rules: nextRules },
    });
    setModalOpen(false);
    setToast({ tone: "success", text: tx(`意图路由规则「${name}」已保存并生效！`, `Intent rule ${name} saved!`) });
    await onRefresh();
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-slate-500">
          {tx(
            "按每轮对话意图自动智能选模型：复杂架构/重构走旗舰强模型，简单问答/摘要自动走高性价比经济池，兼顾质量与省钱。",
            "Automatically dispatch complex turns to flagship models and quick prompts to economical models."
          )}
        </p>
        <div className="flex items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            onClick={async () => {
              await apiRequest(apiBase, "/api/v1/portal/intent", {
                method: "PUT",
                token,
                body: { ...intentCfg, enabled: !intentCfg.enabled },
              });
              setToast({ tone: "info", text: intentCfg.enabled ? tx("已暂停意图路由", "Intent routing paused") : tx("已开启意图路由", "Intent routing enabled") });
              await onRefresh();
            }}
          >
            <Badge dot tone={intentCfg.enabled ? "emerald" : "neutral"}>
              {intentCfg.enabled ? tx("意图路由已开启", "Enabled") : tx("已暂停", "Paused")}
            </Badge>
          </Button>
          <Button
            size="sm"
            onClick={() => {
              setEditId("");
              setName("");
              setDesc("");
              setKeywords("重构, 架构, review");
              setTargetModel("claude-sonnet-4-6");
              setTargetGroup("grp_official");
              setPriority((intentCfg.rules?.length || 0) + 1);
              setModalOpen(true);
            }}
          >
            <Plus className="h-4 w-4" /> {tx("新增意图规则", "New Rule")}
          </Button>
        </div>
      </div>

      <Card
        title={tx("实时意图分类决策模拟器（Try Intent）", "Live Intent Routing Simulator")}
        subtitle={tx(`分类模型：${intentCfg.classifier_model || "deepseek-chat"} · 输入任意提示词即时验证命中哪条规则与目标模型`, `Classifier: ${intentCfg.classifier_model}`)}
        action={
          <Button
            size="sm"
            onClick={async () => {
              const res = await apiRequest<any>(apiBase, "/api/v1/portal/intent/simulate", {
                method: "POST",
                token,
                body: { prompt },
              });
              setSimResult(res);
            }}
          >
            <Play className="h-3.5 w-3.5" /> {tx("模拟本轮路由决策", "Simulate Turn")}
          </Button>
        }
      >
        <input
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
        />
        {simResult && (
          <div className="mt-3 rounded-xl border border-indigo-200 bg-indigo-50/70 px-4 py-3 text-xs dark:border-indigo-800 dark:bg-indigo-950/30">
            <div className="font-semibold text-indigo-900 dark:text-indigo-200">{simResult.reason}</div>
            <div className="mt-1.5 flex flex-wrap gap-1.5">
              <Badge tone="indigo">{tx("命中规则：", "Rule: ")}{simResult.matched_rule_name}</Badge>
              <Badge tone="emerald">{tx("分发目标：", "Target: ")}{simResult.selected_target}</Badge>
              <Badge tone="sky">{simResult.latency_ms}ms</Badge>
            </div>
          </div>
        )}
      </Card>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {(intentCfg.rules || []).map((r: any) => (
          <Card key={r.id} title={r.name} subtitle={r.description} action={<Badge tone="indigo">#{r.priority}</Badge>}>
            <div className="mb-3 flex flex-wrap items-center gap-2 text-xs">
              <Badge tone="emerald">{r.target_model}</Badge>
              <ArrowRight className="h-3.5 w-3.5 text-slate-400" />
              <Badge tone="sky">{r.target_group}</Badge>
            </div>
            <div className="mb-4 flex flex-wrap gap-1">
              {(r.keywords || []).map((kw: string) => (
                <span key={kw} className="rounded-md bg-slate-100 px-2 py-0.5 font-mono text-[11px] text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                  {kw}
                </span>
              ))}
            </div>
            <div className="flex justify-end gap-2">
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  setEditId(r.id);
                  setName(r.name);
                  setDesc(r.description);
                  setKeywords((r.keywords || []).join(", "));
                  setTargetModel(r.target_model);
                  setTargetGroup(r.target_group);
                  setPriority(r.priority);
                  setModalOpen(true);
                }}
              >
                {tx("编辑", "Edit")}
              </Button>
              <Button
                size="sm"
                variant="danger"
                onClick={async () => {
                  await apiRequest(apiBase, "/api/v1/portal/intent", {
                    method: "PUT",
                    token,
                    body: { ...intentCfg, rules: intentCfg.rules.filter((x: any) => x.id !== r.id) },
                  });
                  await onRefresh();
                }}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          </Card>
        ))}
      </div>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editId ? tx("编辑个人意图路由规则", "Edit Intent Rule") : tx("新增个人意图路由规则", "Add Intent Rule")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void saveRule()}>{tx("保存规则", "Save Rule")}</Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("规则名称", "Rule Name")} value={name} onChange={(e) => setName(e.target.value)} />
          <Input label={tx("规则说明", "Description")} value={desc} onChange={(e) => setDesc(e.target.value)} />
          <Input label={tx("触发关键词（英文逗号分隔）", "Trigger Keywords (comma separated)")} value={keywords} onChange={(e) => setKeywords(e.target.value)} />
          <div className="grid grid-cols-3 gap-3">
            <Input label={tx("目标模型", "Target Model")} value={targetModel} onChange={(e) => setTargetModel(e.target.value)} />
            <Select label={tx("目标线路池", "Target Pool")} value={targetGroup} onChange={(e) => setTargetGroup(e.target.value)}>
              <option value="grp_official">{tx("官稳高可用池", "Official")}</option>
              <option value="grp_economy">{tx("峰谷经济池", "Economy")}</option>
              <option value="grp_community">{tx("社区共享池", "Community")}</option>
            </Select>
            <Input label={tx("优先级", "Priority")} type="number" value={priority} onChange={(e) => setPriority(Number(e.target.value))} />
          </div>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 2. 用户个人网关中间件管线（Model Map / Param Override / Word Guard / Think Tags / Squeeze）
// =============================================================================
export function PortalMiddlewaresView({
  apiBase,
  token,
  middlewares,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  middlewares: any[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [modalOpen, setModalOpen] = useState(false);
  const [editItem, setEditItem] = useState<any>(null);
  const [name, setName] = useState("");
  const [pkg, setPkg] = useState("");
  const [desc, setDesc] = useState("");
  const [hooksText, setHooksText] = useState("onRequest, onResponse");
  const [priority, setPriority] = useState(50);
  const [optionsJSON, setOptionsJSON] = useState("{}");

  function openNew() {
    setEditItem(null);
    setName("");
    setPkg("@magpie-community/middleware-custom");
    setDesc("");
    setHooksText("onRequest, onResponse");
    setPriority(50);
    setOptionsJSON('{\n  "enabled": true\n}');
    setModalOpen(true);
  }

  function openEdit(m: any) {
    setEditItem(m);
    setName(m.name);
    setPkg(m.package);
    setDesc(m.description);
    setHooksText((m.hooks || []).join(", "));
    setPriority(m.priority);
    setOptionsJSON(m.options_json || "{}");
    setModalOpen(true);
  }

  async function saveMiddleware() {
    await apiRequest(apiBase, "/api/v1/portal/middlewares", {
      method: "POST",
      token,
      body: {
        id: editItem?.id || "",
        package: pkg,
        name,
        description: desc,
        hooks: hooksText.split(",").map((s) => s.trim()).filter(Boolean),
        priority,
        enabled: editItem ? editItem.enabled : true,
        options_json: optionsJSON,
      },
    });
    setModalOpen(false);
    setToast({ tone: "success", text: tx(`个人中间件「${name}」已热生效！`, `Middleware ${name} saved!`) });
    await onRefresh();
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-slate-500">
          {tx(
            "按您的账号独立生效：配置模型别名映射（Model Map）、参数覆写（Param Override）、思考块清洗（Think Tags）与上下文压缩（Squeeze）。",
            "Per-account gateway middleware pipeline for Model Map, Param Override, Think Tags, and Squeeze."
          )}
        </p>
        <Button size="sm" onClick={openNew}>
          <Plus className="h-4 w-4" /> {tx("新增中间件规则", "Add Middleware")}
        </Button>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {middlewares.map((m) => (
          <Card
            key={m.id}
            title={m.name}
            subtitle={`${m.package} · ${tx("优先级", "Priority")} #${m.priority}`}
            action={
              <button
                type="button"
                className="cursor-pointer"
                onClick={async () => {
                  await apiRequest(apiBase, "/api/v1/portal/middlewares", {
                    method: "POST",
                    token,
                    body: { ...m, enabled: !m.enabled },
                  });
                  await onRefresh();
                }}
              >
                <Badge dot tone={m.enabled ? "emerald" : "neutral"}>
                  {m.enabled ? tx("运行中", "Active") : tx("已停用", "Off")}
                </Badge>
              </button>
            }
          >
            <p className="mb-3 text-xs text-slate-600 dark:text-slate-400">{m.description}</p>
            <div className="mb-3 flex flex-wrap gap-1.5">
              {(m.hooks || []).map((h: string) => (
                <Badge key={h} tone={h === "onRequest" ? "indigo" : h === "onEvent" ? "sky" : "violet"}>{h}</Badge>
              ))}
            </div>
            <pre className="mb-4 max-h-24 overflow-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] text-slate-300">
              {m.options_json}
            </pre>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="secondary" onClick={() => openEdit(m)}>
                <Sliders className="h-3.5 w-3.5" /> {tx("编辑 JSON 参数", "Configure")}
              </Button>
              <Button
                size="sm"
                variant="danger"
                onClick={async () => {
                  await apiRequest(apiBase, `/api/v1/portal/middlewares/${m.id}`, { method: "DELETE", token });
                  await onRefresh();
                }}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          </Card>
        ))}
      </div>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        size="xl"
        title={editItem ? tx("编辑中间件 JSON 参数", "Edit Middleware") : tx("新建个人中间件", "New Middleware")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void saveMiddleware()}>{tx("保存生效", "Save")}</Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Input label={tx("名称", "Name")} value={name} onChange={(e) => setName(e.target.value)} />
            <Input label={tx("包名 / 标识", "Package")} value={pkg} onChange={(e) => setPkg(e.target.value)} />
          </div>
          <Input label={tx("说明", "Description")} value={desc} onChange={(e) => setDesc(e.target.value)} />
          <div className="grid grid-cols-2 gap-3">
            <Input label={tx("钩子（逗号分隔）", "Hooks")} value={hooksText} onChange={(e) => setHooksText(e.target.value)} />
            <Input label={tx("优先级", "Priority")} type="number" value={priority} onChange={(e) => setPriority(Number(e.target.value))} />
          </div>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-slate-600 dark:text-slate-300">{tx("参数配置 JSON", "Options JSON")}</span>
            <textarea rows={5} value={optionsJSON} onChange={(e) => setOptionsJSON(e.target.value)} className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-emerald-300 dark:border-slate-700" />
          </label>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 3. 用户隐私脱敏规则与在线试测（Try-It 沙箱 + 零明文审计）
// =============================================================================
export function PortalMaskingView({
  apiBase,
  token,
  policy,
  audit,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  policy: any;
  audit: any[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [sampleText, setSampleText] = useState(
    "测试本地密钥保护：OPENAI_API_KEY=sk-user-secret9876543210abc，联系邮箱 dev@myteam.io，手机 13900139000，核心词 PROD_MASTER_SECRET。"
  );
  const [tryRes, setTryRes] = useState<any>(null);
  const [wordsModal, setWordsModal] = useState(false);
  const [customWordsStr, setCustomWordsStr] = useState("");
  const [customRegexStr, setCustomRegexStr] = useState("");
  const [neverMaskStr, setNeverMaskStr] = useState("");

  if (!policy) return <EmptyState title={tx("正在加载隐私脱敏策略...", "Loading masking policy...")} />;

  async function updatePolicy(next: any, msg?: string) {
    await apiRequest(apiBase, "/api/v1/portal/masking", { method: "PUT", token, body: next });
    if (msg) setToast({ tone: "success", text: msg });
    await onRefresh();
  }

  async function runTryMask() {
    const res = await apiRequest<any>(apiBase, "/api/v1/portal/masking/try", {
      method: "POST",
      token,
      body: { text: sampleText },
    });
    setTryRes(res);
    setToast({
      tone: res.blocked ? "danger" : "success",
      text: res.blocked
        ? tx(`命中拦截规则：已阻止 ${res.hits.length} 处敏感信息发往上游！`, `Blocked ${res.hits.length} secrets!`)
        : tx(`脱敏试测通过：已打码 ${res.hits.length} 处并验证流式无损还原！`, `Masked ${res.hits.length} values & verified restore!`),
    });
    await onRefresh();
  }

  return (
    <div className="space-y-6">
      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <StatCard label={tx("双向隐私脱敏", "Privacy Masking")} value={policy.enabled ? tx("已开启", "ON") : tx("已关闭", "OFF")} hint={tx("发往上游自动打码，回包还原", "Mask outbound & restore inbound")} icon={<EyeOff className="h-4 w-4" />} tone={policy.enabled ? "emerald" : "amber"} />
        <StatCard label={tx("异常保护策略", "Fail-Closed 503")} value={policy.fail_closed_503 ? tx("强阻断 503", "503 HOLD") : tx("放行", "PASS")} hint={tx("引擎异常绝不明文上云", "Never leaks plaintext")} icon={<Shield className="h-4 w-4" />} tone="indigo" />
        <StatCard label={tx("个人脱敏审计", "Audit Records")} value={String(audit.length)} hint={tx("零明文落盘，仅记脱敏摘要", "Metadata-only audit")} icon={<CheckCircle2 className="h-4 w-4" />} tone="violet" />
      </div>

      <Card
        title={tx("隐私脱敏在线试测沙箱（Try It）", "Live Privacy Masking Try-It Sandbox")}
        subtitle={tx("粘贴任意包含 API 密钥、邮箱、手机号或内部代号的 Prompt，实时对比上游看到的脱敏结果与回包还原效果", "Preview masked outbound text vs restored inbound text side-by-side")}
        action={
          <div className="flex gap-2">
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                setCustomWordsStr((policy.custom_words || []).join("\n"));
                setCustomRegexStr((policy.custom_regex || []).join("\n"));
                setNeverMaskStr((policy.never_mask || []).join("\n"));
                setWordsModal(true);
              }}
            >
              {tx("敏感词与白名单", "Words & Whitelist")}
            </Button>
            <Button size="sm" onClick={() => void runTryMask()}>
              <Play className="h-3.5 w-3.5" /> {tx("立即试测脱敏", "Run Try-It")}
            </Button>
          </div>
        }
      >
        <textarea
          rows={3}
          value={sampleText}
          onChange={(e) => setSampleText(e.target.value)}
          className="w-full rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
        />
        {tryRes && (
          <div className="mt-4 space-y-3">
            {tryRes.blocked && <AlertBanner tone="danger">{tx("触发 Block 拦截：该请求未发往任何外部模型！", "BLOCKED before leaving gateway.")}</AlertBanner>}
            <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
              <div className="rounded-xl border border-amber-200 bg-amber-50/60 p-3.5 dark:border-amber-800/70 dark:bg-amber-950/20">
                <div className="mb-1 text-[11px] font-semibold text-amber-800 dark:text-amber-300">{tx("上游模型收到的脱敏文本", "Sent to Upstream (Masked)")}</div>
                <div className="font-mono text-xs break-all text-slate-800 dark:text-slate-200">{tryRes.masked_text}</div>
              </div>
              <div className="rounded-xl border border-emerald-200 bg-emerald-50/60 p-3.5 dark:border-emerald-800/70 dark:bg-emerald-950/20">
                <div className="mb-1 text-[11px] font-semibold text-emerald-800 dark:text-emerald-300">{tx("客户端收到的流式还原文本", "Restored to Agent")}</div>
                <div className="font-mono text-xs break-all text-slate-800 dark:text-slate-200">{tryRes.restored_text}</div>
              </div>
            </div>
          </div>
        )}
      </Card>

      <Card
        title={tx("敏感数据检测规则（脱敏 / 告警 / 拦截）", "Detectors (Mask / Warn / Block)")}
        action={
          <Button size="sm" variant="secondary" onClick={() => void updatePolicy({ ...policy, enabled: !policy.enabled }, tx("已切换隐私脱敏开关", "Toggled masking"))}>
            {policy.enabled ? tx("暂停脱敏", "Pause") : tx("开启脱敏", "Enable")}
          </Button>
        }
      >
        <div className="divide-y divide-slate-100 dark:divide-slate-800">
          {(policy.detectors || []).map((det: any) => (
            <div key={det.id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-xs">
              <div>
                <div className="font-semibold text-slate-900 dark:text-white">{det.label}</div>
                <div className="text-slate-500">{det.description}</div>
              </div>
              <div className="flex items-center gap-2">
                <select
                  value={det.action}
                  onChange={(e) => {
                    const nextDet = policy.detectors.map((d: any) => (d.id === det.id ? { ...d, action: e.target.value } : d));
                    void updatePolicy({ ...policy, detectors: nextDet }, tx("已更新处置策略", "Updated action"));
                  }}
                  className="rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium dark:border-slate-700 dark:bg-slate-950"
                >
                  <option value="mask">{tx("占位符脱敏 (Mask)", "Mask")}</option>
                  <option value="warn">{tx("仅记录告警 (Warn)", "Warn")}</option>
                  <option value="block">{tx("直接拦截 (Block)", "Block")}</option>
                </select>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    const nextDet = policy.detectors.map((d: any) => (d.id === det.id ? { ...d, enabled: !d.enabled } : d));
                    void updatePolicy({ ...policy, detectors: nextDet });
                  }}
                >
                  <Badge dot tone={det.enabled ? "emerald" : "neutral"}>{det.enabled ? tx("开启", "ON") : tx("关闭", "OFF")}</Badge>
                </Button>
              </div>
            </div>
          ))}
        </div>
      </Card>

      <Modal
        open={wordsModal}
        onClose={() => setWordsModal(false)}
        title={tx("个人敏感词、正则与豁免白名单", "Custom Words, Regex & Never-Mask")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setWordsModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                const split = (s: string) => s.split("\n").map((x) => x.trim()).filter(Boolean);
                await updatePolicy(
                  { ...policy, custom_words: split(customWordsStr), custom_regex: split(customRegexStr), never_mask: split(neverMaskStr) },
                  tx("个人脱敏词典已保存！", "Masking words saved!")
                );
                setWordsModal(false);
              }}
            >
              {tx("保存词典", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5 text-xs">
          <label className="block space-y-1">
            <span className="font-medium">{tx("自定义敏感词（每行一个）", "Custom Words")}</span>
            <textarea rows={3} value={customWordsStr} onChange={(e) => setCustomWordsStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium">{tx("自定义正则（每行一条）", "Custom Regex")}</span>
            <textarea rows={3} value={customRegexStr} onChange={(e) => setCustomRegexStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium">{tx("Never Mask 白名单（不打码）", "Never-Mask Whitelist")}</span>
            <textarea rows={3} value={neverMaskStr} onChange={(e) => setNeverMaskStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 4. 用户联网搜索多 Key 池 & MCP 资源库（Library）
// =============================================================================
export function PortalSearchLibraryView({
  apiBase,
  token,
  searchProviders,
  library,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  searchProviders: any[];
  library: any[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [subTab, setSubTab] = useState<"search" | "library">("search");
  const [spModal, setSpModal] = useState(false);
  const [spEdit, setSpEdit] = useState<any>(null);
  const [spName, setSpName] = useState("");
  const [spEngine, setSpEngine] = useState("tavily");
  const [spEndpoint, setSpEndpoint] = useState("https://api.tavily.com/search");
  const [spKeysCount, setSpKeysCount] = useState(1);
  const [spPickMode, setSpPickMode] = useState("rotate");

  const [libModal, setLibModal] = useState(false);
  const [libEdit, setLibEdit] = useState<any>(null);
  const [libKind, setLibKind] = useState("mcp");
  const [libName, setLibName] = useState("");
  const [libDesc, setLibDesc] = useState("");
  const [libRef, setLibRef] = useState("");
  const [libContent, setLibContent] = useState("");

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 rounded-2xl border border-slate-200 bg-white p-1 dark:border-slate-800 dark:bg-slate-900">
          <button
            type="button"
            onClick={() => setSubTab("search")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "search" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            <Search className="h-3.5 w-3.5" /> {tx(`联网搜索池 (${searchProviders.length})`, `Web Search (${searchProviders.length})`)}
          </button>
          <button
            type="button"
            onClick={() => setSubTab("library")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "library" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            <Bookmark className="h-3.5 w-3.5" /> {tx(`MCP 与个人资源库 (${library.length})`, `MCP & Library (${library.length})`)}
          </button>
        </div>

        {subTab === "search" ? (
          <Button
            size="sm"
            onClick={() => {
              setSpEdit(null);
              setSpName("");
              setSpEngine("tavily");
              setSpEndpoint("https://api.tavily.com/search");
              setSpKeysCount(1);
              setSpPickMode("rotate");
              setSpModal(true);
            }}
          >
            <Plus className="h-4 w-4" /> {tx("添加搜索引擎", "Add Engine")}
          </Button>
        ) : (
          <Button
            size="sm"
            onClick={() => {
              setLibEdit(null);
              setLibKind("mcp");
              setLibName("");
              setLibDesc("");
              setLibRef("");
              setLibContent("");
              setLibModal(true);
            }}
          >
            <Plus className="h-4 w-4" /> {tx("新增 MCP / Skill / 指令", "Add Item")}
          </Button>
        )}
      </div>

      {subTab === "search" ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {searchProviders.map((sp) => {
            const pct = sp.quota_limit > 0 ? Math.min(100, Math.round((sp.quota_used / sp.quota_limit) * 100)) : 0;
            return (
              <Card
                key={sp.id}
                title={sp.name}
                subtitle={`${sp.endpoint} · #${sp.priority}`}
                action={
                  <button
                    type="button"
                    className="cursor-pointer"
                    onClick={async () => {
                      await apiRequest(apiBase, "/api/v1/portal/search-providers", { method: "POST", token, body: { ...sp, enabled: !sp.enabled } });
                      await onRefresh();
                    }}
                  >
                    <Badge dot tone={sp.enabled ? "emerald" : "neutral"}>{sp.enabled ? tx("已启用", "ON") : tx("停用", "OFF")}</Badge>
                  </button>
                }
              >
                <div className="mb-3 flex flex-wrap gap-1.5">
                  <Badge tone="indigo">{sp.engine}</Badge>
                  <Badge tone="sky">{sp.keys_count} Keys · {sp.pick_mode}</Badge>
                  {sp.mcp_exposed && <Badge tone="violet">MCP web_search</Badge>}
                </div>
                {sp.quota_limit > 0 && (
                  <div className="mb-3 space-y-1 text-xs">
                    <div className="flex justify-between text-slate-500">
                      <span>{tx("已用检索额度", "Used Quota")}</span>
                      <span className="font-mono">{sp.quota_used} / {sp.quota_limit}</span>
                    </div>
                    <ProgressBar value={pct} tone={pct < 75 ? "emerald" : "amber"} />
                  </div>
                )}
                <div className="flex justify-end gap-2">
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      setSpEdit(sp);
                      setSpName(sp.name);
                      setSpEngine(sp.engine);
                      setSpEndpoint(sp.endpoint);
                      setSpKeysCount(sp.keys_count);
                      setSpPickMode(sp.pick_mode);
                      setSpModal(true);
                    }}
                  >
                    {tx("配置", "Edit")}
                  </Button>
                  <Button
                    size="sm"
                    variant="danger"
                    onClick={async () => {
                      await apiRequest(apiBase, `/api/v1/portal/search-providers/${sp.id}`, { method: "DELETE", token });
                      await onRefresh();
                    }}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </Card>
            );
          })}
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {library.map((it) => (
            <Card key={it.id} title={it.name} subtitle={it.command_or_ref} action={<Badge tone="indigo">{String(it.kind).toUpperCase()}</Badge>}>
              <p className="mb-3 text-xs text-slate-600 dark:text-slate-400">{it.description}</p>
              <div className="mb-3 flex gap-1.5">
                {it.no_telemetry && <Badge tone="emerald">DO_NOT_TRACK=1</Badge>}
                <Badge dot tone={it.enabled ? "emerald" : "neutral"}>{it.enabled ? tx("同步至 Link", "Synced") : tx("停用", "Off")}</Badge>
              </div>
              <div className="flex justify-end gap-2">
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setLibEdit(it);
                    setLibKind(it.kind);
                    setLibName(it.name);
                    setLibDesc(it.description);
                    setLibRef(it.command_or_ref);
                    setLibContent(it.content);
                    setLibModal(true);
                  }}
                >
                  {tx("编辑", "Edit")}
                </Button>
                <Button
                  size="sm"
                  variant="danger"
                  onClick={async () => {
                    await apiRequest(apiBase, `/api/v1/portal/library/${it.id}`, { method: "DELETE", token });
                    await onRefresh();
                  }}
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}

      <Modal
        open={spModal}
        onClose={() => setSpModal(false)}
        title={spEdit ? tx("编辑搜索引擎", "Edit Search Provider") : tx("添加联网搜索引擎", "Add Search Provider")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setSpModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(apiBase, "/api/v1/portal/search-providers", {
                  method: "POST",
                  token,
                  body: {
                    id: spEdit?.id || "",
                    name: spName,
                    engine: spEngine,
                    endpoint: spEndpoint,
                    keys_count: spKeysCount,
                    pick_mode: spPickMode,
                    quota_used: spEdit?.quota_used || 0,
                    quota_limit: spEdit?.quota_limit || 2000,
                    priority: spEdit?.priority || searchProviders.length + 1,
                    enabled: true,
                    mcp_exposed: true,
                  },
                });
                setSpModal(false);
                setToast({ tone: "success", text: tx("搜索引擎配置已保存！", "Search provider saved!") });
                await onRefresh();
              }}
            >
              {tx("保存", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("名称", "Name")} value={spName} onChange={(e) => setSpName(e.target.value)} />
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("引擎", "Engine")} value={spEngine} onChange={(e) => setSpEngine(e.target.value)}>
              <option value="tavily">Tavily</option>
              <option value="brave">Brave Search</option>
              <option value="exa">Exa</option>
              <option value="doubao">火山豆包搜索</option>
              <option value="jina">Jina Reader</option>
              <option value="searxng">SearXNG</option>
            </Select>
            <Select label={tx("轮询方式", "Pick Mode")} value={spPickMode} onChange={(e) => setSpPickMode(e.target.value)}>
              <option value="rotate">rotate (轮询)</option>
              <option value="order">order (主备)</option>
            </Select>
          </div>
          <Input label="Endpoint URL" value={spEndpoint} onChange={(e) => setSpEndpoint(e.target.value)} />
          <Input label={tx("Key 数量", "Keys Count")} type="number" value={spKeysCount} onChange={(e) => setSpKeysCount(Number(e.target.value))} />
        </div>
      </Modal>

      <Modal
        open={libModal}
        onClose={() => setLibModal(false)}
        title={libEdit ? tx("编辑资源库项", "Edit Library Item") : tx("新增 MCP / Skill / 指令", "Add Library Item")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setLibModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(apiBase, "/api/v1/portal/library", {
                  method: "POST",
                  token,
                  body: {
                    id: libEdit?.id || "",
                    kind: libKind,
                    name: libName,
                    description: libDesc,
                    command_or_ref: libRef,
                    content: libContent,
                    no_telemetry: true,
                    enabled: true,
                  },
                });
                setLibModal(false);
                setToast({ tone: "success", text: tx("资源库条目已保存！", "Library item saved!") });
                await onRefresh();
              }}
            >
              {tx("保存", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("类型", "Kind")} value={libKind} onChange={(e) => setLibKind(e.target.value)}>
              <option value="mcp">MCP Server</option>
              <option value="skill">Agent Skill</option>
              <option value="instruction">系统指令 (CLAUDE.md / AGENTS.md)</option>
              <option value="subagent">Subagent 模板</option>
            </Select>
            <Input label={tx("名称", "Name")} value={libName} onChange={(e) => setLibName(e.target.value)} />
          </div>
          <Input label={tx("简介", "Description")} value={libDesc} onChange={(e) => setLibDesc(e.target.value)} />
          <Input label={tx("命令 / URL / 路径", "Command / URL")} value={libRef} onChange={(e) => setLibRef(e.target.value)} />
          <label className="block space-y-1 text-xs">
            <span className="font-medium">{tx("配置内容", "Content")}</span>
            <textarea rows={4} value={libContent} onChange={(e) => setLibContent(e.target.value)} className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-slate-200 dark:border-slate-700" />
          </label>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 5. 用户钱包台账与账单明细
// =============================================================================
export function PortalWalletLedgerView({
  wallet,
  recentUsage,
  sharerPayouts,
  swapBonusPct,
  onOpenRedeem,
  onOpenSwap,
  onSelectLog,
}: {
  wallet?: Wallet;
  recentUsage: any[];
  sharerPayouts: any[];
  swapBonusPct: number;
  onOpenRedeem: () => void;
  onOpenSwap: () => void;
  onSelectLog: (r: any) => void;
}) {
  const { tx } = useI18n();
  const [tab, setTab] = useState<"debits" | "payouts">("debits");

  return (
    <div className="space-y-6">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label={tx("永久可用积分", "Permanent Credits")} value={formatMicroCredits(wallet?.permanent_micro)} hint={tx("全站官稳/经济/共享池通花", "Valid on all pools")} icon={<WalletIcon className="h-4 w-4" />} tone="emerald" />
        <StatCard label={tx("活动/赠送积分", "Promo Credits")} value={formatMicroCredits(wallet?.promo_micro)} hint={tx("仅限平台自营池", "Platform pools only")} icon={<Gift className="h-4 w-4" />} tone="sky" />
        <StatCard label={tx("待结算共享收益", "Pending Earnings")} value={formatMicroCredits(wallet?.pending_earnings_micro)} hint={tx("T+N 冷静期结算中", "Pending T+N cooldown")} icon={<Share2 className="h-4 w-4" />} tone="violet" />
        <StatCard label={tx("可随时提取/转化收益", "Available Earnings")} value={formatMicroCredits(wallet?.available_earnings_micro)} hint={tx(`转积分额外 +${swapBonusPct}%`, `+${swapBonusPct}% swap bonus`)} icon={<Sparkles className="h-4 w-4" />} tone="indigo" />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 rounded-2xl border border-slate-200 bg-white p-1 dark:border-slate-800 dark:bg-slate-900">
          <button
            type="button"
            onClick={() => setTab("debits")}
            className={`cursor-pointer rounded-xl px-4 py-2 text-xs font-semibold transition ${
              tab === "debits" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            {tx(`模型调用扣费台账 (${recentUsage.length})`, `Usage Debits (${recentUsage.length})`)}
          </button>
          <button
            type="button"
            onClick={() => setTab("payouts")}
            className={`cursor-pointer rounded-xl px-4 py-2 text-xs font-semibold transition ${
              tab === "payouts" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            {tx(`共享节点分账台账 (${sharerPayouts.length})`, `Sharer Payouts (${sharerPayouts.length})`)}
          </button>
        </div>

        <div className="flex gap-2">
          <Button size="sm" variant="secondary" onClick={onOpenRedeem}>
            <Gift className="h-3.5 w-3.5" /> {tx("卡密充值", "Redeem Code")}
          </Button>
          <Button size="sm" onClick={onOpenSwap}>
            <Share2 className="h-3.5 w-3.5" /> {tx(`共享收益转积分 (+${swapBonusPct}%)`, `Swap Earnings (+${swapBonusPct}%)`)}
          </Button>
        </div>
      </div>

      {tab === "debits" ? (
        <Card title={tx("微积分消费扣费流水（整数精度零误差）", "Micro-Credit Debit Ledger")} subtitle={tx("点击任意流水行可在右侧抽屉查看详细 Token、缓存命中与计费明细", "Click any row for detailed billing drawer")}>
          {recentUsage.length === 0 ? (
            <EmptyState title={tx("暂无消费扣费流水", "No usage debits yet")} description={tx("发起模型调用或使用客户端 Link 后，每一笔整数微积分扣费将实时记账于此。", "Every model invocation debit will be recorded here in micro-credit precision.")} />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800">
                  <tr>
                    <th className="py-3 font-medium">{tx("流水号", "Request ID")}</th>
                    <th className="py-3 font-medium">{tx("模型", "Model")}</th>
                    <th className="py-3 font-medium">{tx("线路池", "Pool")}</th>
                    <th className="py-3 font-medium">{tx("输入 / 缓存 / 输出", "In / Cache / Out")}</th>
                    <th className="py-3 text-right font-medium">{tx("实扣积分", "Charged")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 font-mono dark:divide-slate-800">
                  {recentUsage.map((r) => (
                    <tr key={r.request_id} onClick={() => onSelectLog(r)} className="cursor-pointer hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="py-3 text-indigo-600 dark:text-indigo-400">{r.request_id}</td>
                      <td className="py-3 font-semibold text-slate-900 dark:text-white">{r.model}</td>
                      <td className="py-3"><Badge tone={r.tier === "community" ? "violet" : "emerald"}>{r.tier}</Badge></td>
                      <td className="py-3">{r.usage.input_tokens} / <span className="text-emerald-600">{r.usage.cache_read_tokens}</span> / {r.usage.output_tokens}</td>
                      <td className="py-3 text-right font-bold text-rose-600">-{formatMicroCredits(r.breakdown.total_micro)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      ) : (
        <Card title={tx("P2P 共享节点收益分账台账", "Shared Node Revenue Split Ledger")}>
          {sharerPayouts.length === 0 ? (
            <EmptyState title={tx("暂无共享收益流水", "No sharer payouts yet")} />
          ) : (
            <div className="space-y-2.5">
              {sharerPayouts.map((p) => (
                <div key={p.id} className="flex items-center justify-between rounded-xl border border-slate-200/80 bg-slate-50/70 px-4 py-3 text-xs dark:border-slate-800 dark:bg-slate-950">
                  <span className="font-mono">{p.request_id} · {p.edge_node_id}</span>
                  <div className="flex items-center gap-3">
                    <span className="font-mono font-bold text-emerald-600">+{formatMicroCredits(p.sharer_micro)}</span>
                    <Badge tone={p.status === "clawed_back" ? "rose" : "violet"}>{p.status}</Badge>
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>
      )}
    </div>
  );
}

// =============================================================================
// 6. 用户系统与网关偏好设置
// =============================================================================
export function PortalSettingsView({
  apiBase,
  token,
  settings,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  settings: any;
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [draft, setDraft] = useState<any>(settings);

  useEffect(() => {
    if (settings) setDraft(settings);
  }, [settings]);

  if (!draft) return <EmptyState title={tx("正在加载系统设置...", "Loading settings...")} />;

  async function save() {
    await apiRequest(apiBase, "/api/v1/portal/settings", { method: "PUT", token, body: draft });
    setToast({ tone: "success", text: tx("个人网关与系统偏好设置已保存！", "Preferences saved!") });
    await onRefresh();
  }

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
      <Card title={tx("对外协议兼容开关", "Protocol Compatibility Switches")}>
        <div className="space-y-2.5 text-xs">
          {(
            [
              ["enable_openai_chat", "OpenAI Chat Completions (/v1/chat/completions)"],
              ["enable_openai_responses", "OpenAI Responses API (/v1/responses · Codex 原生)"],
              ["enable_anthropic_messages", "Anthropic Messages (/v1/messages · 思考签名与缓存)"],
              ["enable_gemini_protocol", "Google Gemini 协议 (/v1beta/models/*)"],
              ["enable_media_async", "多模态视频 / 图像 / 语音异步接口"],
            ] as const
          ).map(([field, label]) => (
            <label key={field} className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
              <span>{label}</span>
              <input
                type="checkbox"
                checked={Boolean(draft[field])}
                onChange={(e) => setDraft({ ...draft, [field]: e.target.checked })}
                className="h-4 w-4 accent-indigo-600"
              />
            </label>
          ))}
        </div>
      </Card>

      <Card title={tx("限流保护、每日预热与个人加密备份", "Rate Limits, Daily Warm-Up & Backup Sync")}>
        <div className="space-y-3.5">
          <div className="grid grid-cols-2 gap-3">
            <Input label={tx("个人默认 RPM 上限", "Default RPM")} type="number" value={draft.default_rpm || 300} onChange={(e) => setDraft({ ...draft, default_rpm: Number(e.target.value) })} />
            <Input label={tx("默认最大并发流", "Max Concurrency")} type="number" value={draft.default_concurrency || 32} onChange={(e) => setDraft({ ...draft, default_concurrency: Number(e.target.value) })} />
          </div>
          <label className="flex cursor-pointer items-center gap-2 text-xs">
            <input type="checkbox" checked={Boolean(draft.daily_warmup_enabled)} onChange={(e) => setDraft({ ...draft, daily_warmup_enabled: e.target.checked })} className="h-4 w-4 accent-indigo-600" />
            <span>{tx("开启订阅每日自动预热（Daily Warm-up）", "Enable Daily Warm-up")}</span>
          </label>
          <label className="flex cursor-pointer items-center gap-2 text-xs">
            <input type="checkbox" checked={Boolean(draft.zero_retention_privacy)} onChange={(e) => setDraft({ ...draft, zero_retention_privacy: e.target.checked })} className="h-4 w-4 accent-indigo-600" />
            <span>{tx("严格零正文留存（仅保留元数据账单）", "Zero-Retention Metadata-Only Privacy")}</span>
          </label>
          <Select label={tx("跨设备配置同步后端", "Cross-Device Sync")} value={draft.backup_provider || "none"} onChange={(e) => setDraft({ ...draft, backup_provider: e.target.value })}>
            <option value="none">{tx("仅云端账号保存", "Cloud Account Only")}</option>
            <option value="webdav">WebDAV (坚果云 / Nextcloud)</option>
            <option value="s3">S3 / R2 / MinIO</option>
            <option value="github">Encrypted GitHub Private Repo</option>
          </Select>
          <Input label={tx("同步目标地址 / OTLP 端点", "Sync Target / OTLP")} value={draft.backup_target || ""} onChange={(e) => setDraft({ ...draft, backup_target: e.target.value })} placeholder="https://dav.jianguoyun.com/dav/owlayai" />
          <div className="flex justify-end pt-1">
            <Button onClick={() => void save()}>
              <Save className="h-4 w-4" /> {tx("保存系统设置", "Save Settings")}
            </Button>
          </div>
        </div>
      </Card>
    </div>
  );
}
