# 安全架构与密钥合规规范

OwlayAI 在设计上遵循 **零凭据泄漏、最小权限隔离与可审计回滚** 原则。

---

## 1. 凭据与密钥隔离机制

1. **云端 AES-256-GCM 加密保险库**：所有云端挂载的供应商 API Key 与 Magpie OAuth Token 均经由 `MTSEC_MASTER_KEY` 派生的 AES-256-GCM 密钥加密后原子写入本地 `data/owlay-vault.enc.json`（文件权限 `0600`）。
2. **Tier 2 插件宿主零持久凭据**：`plugin-host` 进程仅在单次推理调用时通过内存接收临时凭据，不访问数据库、不落盘保存用户凭据；若插件在请求中静默续期 OAuth Token，仅通过响应头回传主服务更新加密保险库。
3. **P2P 算力共享零密钥外泄**：客户端开启 P2P 算力共享时，上游 API Key / OAuth 凭证始终保存在共享者本机 `~/.mtsec-link/state.json`，推理请求通过 WSS 加密反向隧道回流本机执行；本机未签名开发者调试插件（`dev_unsigned`）在内核层被硬隔离，禁止加入 P2P 共享池或企业工作区。
4. **插件签名与全局熔断（Kill-Switch）**：云端插件库使用 Ed25519 对插件清单签名，客户端安装与调度前严格验签并实时同步云端 Kill-Switch 熔断列表。
5. **双向隐私脱敏防火墙**：支持出站自动替换 API Key、JWT、PEM 私钥、手机号、邮箱、内网 IP 及自定义敏感词，并在流式 SSE 返回时于本地毫秒级无损还原。
6. **原生客户端合规边界**：多账号隔离功能仅使用官方公开参数（`CODEX_HOME`、`--user-data-dir`），绝不读取、解密或篡改其他应用的私密凭据存储。

---

## 2. 生产部署安全检查清单

- [ ] **切勿使用 `.env.example` 中的占位符密钥**，生产环境务必为 `MTSEC_MASTER_KEY`、`MTSEC_ADMIN_BOOTSTRAP_TOKEN`、`PLUGIN_HOST_TOKEN`、`POSTGRES_PASSWORD` 生成独立高强度随机字符串（使用 `./scripts/docker-up.sh` 或 `./scripts/docker-up.ps1` 会自动生成）。
- [ ] 将独立运营后台端口（`5174` / `8081`）置于内网、VPN 或防火墙 IP 白名单保护之下。
- [ ] 配置 `MTSEC_ALLOWED_ORIGINS` 为实际业务域名而非 `*`。
- [ ] 定期备份 PostgreSQL 数据库与 `data/owlay-vault.enc.json`（连同妥善离线保管的 `MTSEC_MASTER_KEY`）。

---

## 3. 代码仓库防泄漏保护

仓库 `.gitignore` 已默认屏蔽所有敏感运行数据与凭据文件，提交或发版前请务必确认以下内容未被追踪：
- `.env` / `.env.*`（仅允许模板 `.env.example`）
- `data/`、`*.enc.json`、`owlay-vault*`、`state.json`、`telemetry.json`
- `plugin-host/installed/`、`*.pem`、`*.key`、`*.secret`、`*.sqlite*`、`*.db`
- `*.mtsec-backup`、`*.mtsec-absent`
