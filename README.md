# OwlayAI · 猫头鹰 AI 智算中心

> **高并发云端 AI 中转站 + 内置 Magpie 插件生态 + 纯 Go 原生桌面连接器（OwlayAI Link）+ P2P 算力共享网络**

OwlayAI（猫头鹰 AI 智算中心）是一套基于 **Go（微内核 + 万物皆插件）+ Gin v1.12 + React 19 / Tailwind CSS v4 + Pure-Go MyGo 原生桌面引擎** 构建的一体化 AI 算力调度与分发平台。云端中转站与本机客户端 **共享同一套 Layer 0 微内核与 Tier 1 原生插件**，全面兼容 OpenAI、Anthropic、Gemini 与多模态协议，无缝接入 Magpie 官方及社区插件生态。

---

## 核心特性

### 1. 云端高并发 AI 中转站（`server/` + `web/`）
- **多协议原生透传与跨协议翻译**：同时暴露 OpenAI Chat（`/v1/chat/completions`）、OpenAI Responses（`/v1/responses`）、Anthropic Messages（`/v1/messages`，完整保留思考签名与 5m/1h Prompt Cache 断点）、Gemini 与多模态（图像/视频/语音）端点；支持 Anthropic ↔ OpenAI 双向流式翻译。
- **万物皆插件 & Magpie 生态深度集成**：内置 Magpie Core 引擎 + 独立隔离的 `plugin-host v2.1` 运行时，支持 270+ Magpie 社区及官方供应商插件（WorkBuddy、ZCode、Qoder、Trae 等）在线 OAuth / API 登录、热度排行榜与云端 Ed25519 签名分发 + 全局 Kill-Switch 熔断。
- **完整商业化计费与风控**：整数微积分台账（`1 credit = 1,000,000 micro`）、并发预扣防透支、5m/1h 缓存定价、>200K 长上下文阶梯计费、峰谷费率、会员等级（普通 / VIP / SVIP）与批次卡密系统、6 层并发/RPM/TPM 限流与毛利底线保护。
- **P2P 闲置算力共享**：支持 OwlayAI Link 客户端通过加密 WSS 反向隧道共享本机已签名算力，上游密钥 **100% 留存客户端本机永不上传**，云端自动按分成比例结算共享收益。
- **物理隔离双前端（中英双语，默认中文）**：
  - **开发者工作台（Portal）**：模型广场（对话/图像/视频/语音分区）、令牌管理、钱包与卡密、意图路由与隐私脱敏在线试测、共享收益中心。
  - **独立运营后台（Admin）**：物理端口隔离、全站流量与上下文剖析、用户/等级/卡密治理、Magpie 市场与插件签名库、共享节点分成与风控。

### 2. OwlayAI Link 纯 Go 原生桌面连接器（`link/`）
- **零 WebUI · 纯 Go 原生渲染 + Windows 系统托盘**：`CGO_ENABLED=0` 单文件编译（MyGo 原生 GPU 绘制），支持「曜石琥珀深色」与「暖瓷琉璃浅色」双主题，关闭可最小化至托盘后台稳定运行。
- **三模式无缝热切换**：**纯本地模式**（零账号离线隐私） / **云端直连模式** / **云地混编模式**（本地插件优先，限流或耗尽自动切入云端兜底）。
- **Magpie 同款插件详情与模型治理**：每个已安装插件均支持多账号多窗口额度条、文件导入账号、按模型厂商勾选对话/图像/视频/语音模型、在线连通性测试、`只通过路由分组使用` 以及原生插件选项开关（如 `仅免费模型` 发前硬拦截、`隐去标识` 等）。
- **可用模型与多账号自动切号中枢**：客户端默认按模型厂商（Claude / GPT / Gemini / DeepSeek / 智谱 GLM / Kimi / 通义 Qwen / 混元等）聚合展示同一模型的全部可用供应商及余量；内置低额阈值与 429/402 自动切号引擎；调用统计实时记录 **来源、供应商、模型、输入/输出 Token、缓存命中率、费用、首字与吐字速度**。
- **Coding Agent 一键拉起与无损还原**：自动检测并一键拉起 **OpenCode、OpenAI Codex、Claude Desktop / CLI、Grok Build、DeepSeek Harness (DSH)** 的桌面客户端与 CLI，按供应商分组注入全部可用模型（含 OpenCode Desktop 自动启用可见性），托管前自动字节级备份原配置，随时一键 **「恢复原配置 / 恢复全部原配置」** 原样还原。
- **合规原生客户端多账号隔离**：基于官方标准 `CODEX_HOME`（Codex）与 `--user-data-dir`（Antigravity / Cursor）实现多账号独立目录隔离启动，不触碰任何系统密钥链。

---

## 系统架构

```mermaid
flowchart LR
  subgraph Clients["客户端与 Coding Agents"]
    A1["OpenCode / Codex / Claude / Grok / DSH"]
    A2["OwlayAI Link 原生桌面端<br/>127.0.0.1:3425 · 系统托盘"]
    A3["开发者控制台 (:5173)<br/>独立运营后台 (:5174)"]
  end

  subgraph Core["OwlayAI 云端微内核智算中心 (:8080)"]
    G1["Gin v1.12 协议入口<br/>OpenAI / Anthropic / Gemini / Media"]
    G2["统一高并发管线<br/>6层限流 · 双向脱敏 · 智能路由 · 精确计费"]
    G3["控制面与云端插件库<br/>Ed25519 签名 · Kill-Switch · 运营台账"]
    G4["WSS 反向隧道枢纽 (/edge/tunnel)"]
  end

  subgraph Runtime["插件运行与持久化层"]
    R1["Magpie Plugin Host v2.1 (:9090)<br/>独立隔离 Node ESM 运行时"]
    R2["PostgreSQL 17 + Valkey 8"]
    R3["AES-256-GCM 加密保险库<br/>data/owlay-vault.enc.json"]
  end

  A1 --> A2
  A2 -- "本地/混编推理或云端插件同步" --> G1
  A2 -. "P2P 算力共享 WSS 反向隧道" .-> G4
  A3 --> G3
  G1 --> G2 --> R1
  G2 --> G4
  G3 --> R2
  G3 --> R3
```

---

## 30 秒一键 Docker 部署（推荐）

系统要求：已安装 **Docker** 与 **Docker Compose v2**。

### Linux / macOS
```bash
git clone https://github.com/appearto1/wenyou.git
cd wenyou
chmod +x scripts/docker-up.sh
./scripts/docker-up.sh
```

### Windows PowerShell
```powershell
git clone https://github.com/appearto1/wenyou.git
cd wenyou
.\scripts\docker-up.ps1
```

> 一键脚本会在首次运行时自动生成包含高强度随机密钥的本地 `.env`（已加入 `.gitignore`，切勿上传），随后拉起全部 6 个容器：`postgres`、`redis (Valkey)`、`plugin-host`、`server`、`portal`、`admin`。

或直接手动使用 Docker Compose：
```bash
cp .env.example .env
# 编辑 .env 替换 MTSEC_MASTER_KEY、MTSEC_ADMIN_BOOTSTRAP_TOKEN、PLUGIN_HOST_TOKEN、POSTGRES_PASSWORD
docker compose up -d --build
```

启动完成后访问：
| 服务 | 默认地址 | 说明 |
| --- | --- | --- |
| **API 网关与中转入口** | `http://localhost:8080` | 兼容 OpenAI (`/v1/*`)、Anthropic (`/v1/messages`)、Gemini、健康检查 `/healthz` |
| **开发者控制台 (Portal)** | `http://localhost:5173` | 个人工作台、模型广场、API Key、钱包、共享节点收益 |
| **独立运营后台 (Admin)** | `http://localhost:5174` | 物理端口隔离；使用 `.env` 中的 `MTSEC_ADMIN_BOOTSTRAP_TOKEN` 登录 |

---

## 预编译服务端与 Link 客户端打包

无需 Docker 也可直接运行打包好的单机服务端与原生桌面客户端：

```powershell
# Windows 一键打包 Linux 服务端 (.tar.gz)、Windows 服务端 (.zip) 与 OwlayAI Link 桌面端 (.zip)
.\scripts\package-release.ps1 -Version v1.0.0
```
```bash
# Linux / macOS 一键打包多架构服务端 (.tar.gz)
./scripts/package-release.sh v1.0.0
```

打包产物位于 `releases/v1.0.0/`（含 `SHA256SUMS.txt` 校验和）：
- **`owlayai-server-v1.0.0-linux-amd64.tar.gz`**：解压后执行 `./start.sh`，内置静态托管开发者控制台（`:8080`）与独立运营后台（`:8081`），自动拉起 `plugin-host`。
- **`owlayai-server-v1.0.0-windows-amd64.zip`**：解压后执行 `.\start.ps1`，开箱即用。
- **`owlayai-link-v1.0.0-windows-amd64.zip`**：包含 `owlayai-link-gui.exe`（纯 Go 原生桌面与托盘端）与 `owlayai-link-cli.exe`（命令行守护进程）。

> **安全提醒**：运行服务端前请通过 `.env` 配置自己的随机密钥；所有运行数据、加密保险库和登录凭据均仅保存在本地 `data/` 或 `~/.mtsec-link/` 目录中，永不纳入代码仓库。

---

## 本地开发与测试

```bash
# 1. 运行全量 Go 单元测试（内核 / 插件 / 服务端 / 客户端与 UI 渲染）
cd kernel  && go test ./...
cd plugins && go test ./...
cd server  && go test ./...
cd link    && CGO_ENABLED=0 go test ./...

# 2. 启动本地开发环境
node ./plugin-host/server.mjs        # Magpie 插件宿主 :9090
go run ./server/cmd/all-in-one       # 云端中转站 :8080
cd web && pnpm install
pnpm dev:portal                      # 开发者控制台 :5173
pnpm dev:admin                       # 运营后台 :5174

# 3. 启动 OwlayAI Link 原生桌面客户端
cd link && CGO_ENABLED=0 go run ./cmd/link-gui
```

---

## 目录结构

```text
.
├── kernel/          # Layer 0 受信任微内核（插件生命周期、统一管线、加密、WSS 隧道）
├── plugins/         # Tier 1 Go 原生插件（协议编解码、上游驱动、路由、脱敏、限流、计费、Agent 适配器）
├── plugin-host/     # Tier 2 隔离 Node Magpie 插件宿主 v2.1（零凭证持久化）
├── server/          # 云端中转站（支持 all-in-one / gateway / edge-hub / control / worker 拆平面部署）
├── link/            # OwlayAI Link 本地连接器（纯 Go MyGo 原生桌面端 + CLI + 系统托盘）
├── web/             # 前端 Monorepo（React 19 + Tailwind CSS v4：portal / admin / link-ui）
├── deploy/          # 生产 Dockerfile 与 Nginx 反向代理配置
├── scripts/         # 一键 Docker 启动脚本与跨平台发版打包脚本
├── docs/            # 完整部署、架构、客户端使用与安全文档
├── docker-compose.yml
└── .env.example
```

## 延伸文档

- [部署运维指南（Docker / 独立安装包 / 四平面高可用）](docs/DEPLOYMENT.md)
- [系统架构与插件生态设计](docs/ARCHITECTURE.md)
- [OwlayAI Link 原生桌面客户端使用手册](docs/LINK_CLIENT.md)
- [安全架构与密钥合规规范](docs/SECURITY.md)
