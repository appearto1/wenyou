# 部署运维指南

本文档涵盖 **一键 Docker Compose 部署**、**预编译独立安装包部署** 以及 **多平面高并发生产部署**。

---

## 方式一：Docker Compose 一键部署（推荐）

### 1. 快速启动
```bash
# Linux / macOS（自动生成高强度随机 .env 并构建启动）
./scripts/docker-up.sh
```
```powershell
# Windows PowerShell
.\scripts\docker-up.ps1
```

### 2. 手动配置与启动
```bash
cp .env.example .env
# 修改 .env 中的 MTSEC_MASTER_KEY、MTSEC_ADMIN_BOOTSTRAP_TOKEN、PLUGIN_HOST_TOKEN、POSTGRES_PASSWORD
docker compose up -d --build
```

### 3. 容器与持久化卷说明
| 容器名 | 端口 | 职责 | 持久化卷 |
| --- | --- | --- | --- |
| `server` | `8080` | Go 微内核中转网关、控制面 API、WSS 隧道枢纽 | `owlay_server_data` (`/app/data`) |
| `plugin-host` | 内部 `9090` | 隔离 Node Magpie 插件宿主 v2.1 | `owlay_plugins`, `owlay_magpie_installed` |
| `portal` | `5173` | 开发者控制台（Nginx 托管并反代 `/v1`、`/api`、`/edge`） | — |
| `admin` | `5174` | 物理隔离独立运营后台（Nginx 托管并反代 `/api`） | — |
| `postgres` | 内部 `5432` | PostgreSQL 17 账本与元数据存储 | `owlay_pgdata` |
| `redis` | 内部 `6379` | Valkey 8 分布式限流与缓存 | `owlay_redisdata` |

### 4. 常用运维命令
```bash
# 查看实时日志
docker compose logs -f server plugin-host

# 检查健康状态
curl -fsS http://localhost:8080/healthz

# 升级更新（保留所有数据库与加密保险库数据）
git pull
docker compose up -d --build

# 停止服务
docker compose down
```

---

## 方式二：预编译独立服务端包（无 Docker）

适用于轻量 VPS、内网服务器或 Windows 服务器：

1. 使用 `scripts/package-release.ps1` 或 `scripts/package-release.sh` 构建，或从 GitHub Releases 下载对应平台的压缩包：
   - Linux：`owlayai-server-<ver>-linux-amd64.tar.gz`
   - Windows：`owlayai-server-<ver>-windows-amd64.zip`
2. 解压后复制 `.env.example` 为 `.env` 并填写强密钥：
   ```bash
   tar -xzf owlayai-server-v1.0.0-linux-amd64.tar.gz
   cd owlayai-server-linux-amd64
   cp .env.example .env
   chmod +x start.sh owlayai-server
   ./start.sh
   ```
3. 启动后单二进制服务端会自动托管打包好的前端静态资源：
   - **开发者控制台 + API 网关**：`http://<server-ip>:8080`
   - **独立运营后台**：`http://<server-ip>:8081`（可通过 `MTSEC_ADMIN_UI_ADDR` 调整或限制仅监听 `127.0.0.1:8081`）
   - 若本机已安装 Node.js >= 20，`start.sh` / `start.ps1` 会自动拉起同目录 `plugin-host/server.mjs`（`:9090`）。

---

## 方式三：生产级四平面水平扩展

源码内置 5 个拆分入口（`server/cmd/`），可在高并发场景独立扩缩容：
- `server/cmd/gateway`：无状态推理数据面（可前置 L7 负载均衡水平扩展多实例）
- `server/cmd/edge-hub`：P2P 共享节点 WSS 反向隧道面
- `server/cmd/control`：控制台与云端插件库控制面
- `server/cmd/worker`：异步结算成熟与健康探测任务面
- `server/cmd/all-in-one`：中小规模单进程全功能合一模式

---

## 核心环境变量一览

| 变量名 | 默认值 | 说明 |
| --- | --- | --- |
| `MTSEC_ROLE` | `all-in-one` | 部署角色：`all-in-one` / `gateway` / `edge-hub` / `control` / `worker` |
| `MTSEC_HTTP_ADDR` | `:8080` | HTTP 服务监听地址 |
| `MTSEC_ADMIN_UI_ADDR` | `:8081` | 独立打包模式运营后台静态页监听地址 |
| `MTSEC_MASTER_KEY` | *(务必修改)* | AES-256-GCM 加密保险库主密钥（建议 32+ 字节随机值） |
| `MTSEC_ADMIN_BOOTSTRAP_TOKEN` | *(务必修改)* | 独立运营后台管理员登录密钥 |
| `MTSEC_PLUGIN_HOST_URL` | `http://127.0.0.1:9090` | Magpie 插件宿主地址 |
| `MTSEC_PLUGIN_HOST_TOKEN` | *(务必修改)* | 与 `plugin-host` 通信的内部鉴权令牌（需与 `PLUGIN_HOST_TOKEN` 一致） |
| `MTSEC_DATABASE_URL` | 空（内存演示） | PostgreSQL 连接串，配置后启用数据库持久化 |
| `MTSEC_REDIS_ADDR` | 空 | Valkey / Redis 地址 |
| `MTSEC_ALLOWED_ORIGINS` | `*` | CORS 允许来源（生产建议限定为实际域名） |
| `MAGPIE_PLUGIN_CACHE_DIR` | `./plugin-host/installed` | Magpie 社区 npm 插件安装缓存目录 |

---

## 生产反向代理与 HTTPS 建议

- 在公网部署时，建议前置 Caddy / Nginx / Cloudflare 启用 HTTPS，并**关闭流式响应缓冲**（`proxy_buffering off;`）以保证 SSE 吐字零延迟。
- 强烈建议将独立运营后台端口（`5174` / `8081`）限定在内网、VPN 或 IP 白名单下访问。
