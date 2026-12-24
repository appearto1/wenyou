#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

gen_secret() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 24
  else
    LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 40
  fi
}

if [ ! -f ".env" ]; then
  echo "[OwlayAI] 未检测到 .env，正在自动生成高强度随机密钥..."
  MASTER_KEY="$(gen_secret)"
  ADMIN_TOKEN="owlay-admin-$(gen_secret | cut -c1-20)"
  HOST_TOKEN="owlay-ph-$(gen_secret | cut -c1-20)"
  DB_PASS="$(gen_secret | cut -c1-24)"

  cat > .env <<EOF
SERVER_PORT=8080
PORTAL_PORT=5173
ADMIN_PORT=5174
MTSEC_MASTER_KEY=${MASTER_KEY}
MTSEC_ADMIN_BOOTSTRAP_TOKEN=${ADMIN_TOKEN}
PLUGIN_HOST_TOKEN=${HOST_TOKEN}
POSTGRES_USER=owlay
POSTGRES_PASSWORD=${DB_PASS}
POSTGRES_DB=owlay
MTSEC_ALLOWED_ORIGINS=*
EOF
  chmod 600 .env
  echo "[OwlayAI] 已生成安全配置 .env（切勿提交到 Git！）"
fi

# shellcheck disable=SC1091
source .env

echo "[OwlayAI] 正在构建并一键启动全部 Docker 容器..."
docker compose up -d --build

echo ""
echo "====================================================================="
echo "  OwlayAI · 猫头鹰 AI 智算中心 Docker 一键部署成功！"
echo "====================================================================="
echo "  API 网关地址   : http://localhost:${SERVER_PORT:-8080}  (OpenAI / Anthropic / Gemini)"
echo "  开发者控制台   : http://localhost:${PORTAL_PORT:-5173}"
echo "  独立运营后台   : http://localhost:${ADMIN_PORT:-5174}"
echo "  运营后台密钥   : ${MTSEC_ADMIN_BOOTSTRAP_TOKEN}"
echo "---------------------------------------------------------------------"
echo "  查看日志 : docker compose logs -f server plugin-host"
echo "  停止服务 : docker compose down"
echo "====================================================================="
