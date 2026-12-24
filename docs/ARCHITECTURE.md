# 系统架构设计

OwlayAI 采用 **Layer 0 受信任微内核 + 双层插件架构（Tier 1 Go 原生插件 + Tier 2 隔离 Magpie 插件宿主）**，云端中转站与本机客户端 Link 复用完全一致的内核与核心插件。

---

## 1. 分层架构

### Layer 0：受信任微内核（`kernel/`）
- **`kernel/host`**：DAG 依赖拓扑启动、逆序优雅排空停止、类型安全扩展注册中心与事件总线。
- **`kernel/pipeline`**：统一高并发推理管线，包含 6 层限流、预扣款防透支、请求前/响应后中间件钩子、Pre-TTFT 毫秒级故障转移、零拷贝 SSE 透传、跨协议规范翻译（Canonical IR）与流式实时用量嗅探。
- **`kernel/security`**：AES-256-GCM 凭据加密盒、Ed25519 插件清单签名与校验器、不可绕过的企业合规锁与 Kill-Switch。
- **`kernel/tunnel`**：多路复用 WSS 反向隧道协议，支持 P2P 共享节点并发流复用与 `DRAIN` 优雅排空。
- **`kernel/tokenizer`**：共享节点防作弊输出 Token 交叉核验与快速 Token 估算。

### Tier 1：Go 原生插件（`plugins/`，编译内嵌、零开销）
- **协议编解码（`plugins/protocol`）**：
  - `openai_chat`：`/v1/chat/completions`、`/v1/models`、`/v1/embeddings`
  - `openai_responses`：`/v1/responses`
  - `anthropic_messages`：`/v1/messages`（原生 Fast Path 零污染透传，保留思考签名与 5m/1h 缓存断点；同时支持无缝跨协议翻译为 OpenAI Chat）、`/v1/messages/count_tokens`
  - `gemini` & `media`：Gemini 原生接口及图像/视频/语音接口
- **上游驱动（`plugins/driver`）**：
  - `native_http`：HTTP/2 连接池直连驱动
  - `magpie_bridge`：跨进程调用 `plugin-host v2.1` 执行真实 Magpie 社区插件，并支持 `X-Owlay-Refreshed-Auth` 静默刷新 OAuth Token 回写加密保险库
  - `magpie_core`：内置嵌入式官方 Magpie Core 引擎托管插件
  - `edge_bridge`：云端经由 WSS 反向隧道向 P2P 共享节点派发推理任务
- **智能路由（`plugins/router`）**：支持 `smart`、`order`、`pace`、`rotate`、`usage`、`sticky`（Prompt Cache 会话粘性亲和）6 大策略与熔断冷却。
- **治理与安全中间件（`plugins/middleware`）**：双向隐私脱敏引擎（出站替换 + 流式入站无损还原）与 6 层限流器。
- **精确计费（`plugins/pricing`）**：微积分整数运算、缓存读写、>200K 长上下文阶梯、峰谷费率、三方收益分成及负毛利阻断校验。
- **Coding Agent 适配器（`plugins/agent`）**：Claude Code / Desktop、OpenAI Codex CLI / Desktop、OpenCode v2 CLI / Desktop（含 SQLite 模型可见性自动同步与原样还原）、Grok Build、DSH 的无损配置托管与一键还原。

### Tier 2：隔离 Magpie 插件宿主（`plugin-host/`）
- 独立 Node.js ESM 运行时（默认监听 `127.0.0.1:9090`），不持有数据库与长期密钥。
- 支持实时解析 npm Magpie 社区插件的 `auth`（OAuth / Device Code / Code Paste / API Key）、`auth.loader`、`chat.headers`、`chat.params`、`provider.models`、`auth.usage`、`auth.checkin` 及 `options` 插件选项。
- 统一将上游强制为 `stream: true` 兼容仅流式供应商（如 WorkBuddy、Qoder、Trae），并在调用方请求非流式时自动流式聚合为标准 JSON 响应。

---

## 2. 跨协议与模型别名路由流程

1. **同协议 Fast Path**：当入口协议与目标上游协议一致（如 Anthropic → Anthropic），跳过 JSON 转换直接零损透传并保留思考块与缓存断点。
2. **跨协议 Translate Path**：当 Claude Desktop / Claude Code 发送 Anthropic `/v1/messages` 而目标账号为 OpenAI 兼容插件（如 WorkBuddy）时，管线自动翻译请求体、将上游路径改写为 `/v1/chat/completions` 并实时翻译 SSE 流回标准 Anthropic 事件序列。
3. **客户端模型别名自动映射**：当 Claude Desktop 发送 `claude-opus-5-6` 等客户端固定校验模型名而本机仅有非 Claude 插件账号时，Link 自动将其安全映射到用户选定或最优可用模型，同时严格遵守插件的 `free_only` 与启用状态约束，永不绕过防扣费策略。
