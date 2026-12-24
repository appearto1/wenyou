#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-v1.0.0}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${ROOT_DIR}/releases/${VERSION}"
STAGE_DIR="${OUT_DIR}/_stage"

rm -rf "$OUT_DIR"
mkdir -p "$STAGE_DIR"

echo "[1/3] Building Web frontends (Portal & Admin)..."
(cd "${ROOT_DIR}/web" && pnpm --filter @mtsec/portal build && pnpm --filter @mtsec/admin build)

echo "[2/3] Building OwlayAI Server (linux/amd64 & linux/arm64)..."
for ARCH in amd64 arm64; do
  TARGET="${STAGE_DIR}/owlayai-server-linux-${ARCH}"
  mkdir -p "${TARGET}/plugin-host/examples"
  (cd "${ROOT_DIR}/server" && GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" \
    go build -trimpath -ldflags="-s -w" -o "${TARGET}/owlayai-server" ./cmd/all-in-one)
  cp "${ROOT_DIR}/plugin-host/package.json" "${ROOT_DIR}/plugin-host/server.mjs" "${ROOT_DIR}/plugin-host/magpie_runtime.mjs" "${TARGET}/plugin-host/"
  cp -r "${ROOT_DIR}/web/apps/portal/dist" "${TARGET}/web-portal"
  cp -r "${ROOT_DIR}/web/apps/admin/dist" "${TARGET}/web-admin"
  cp "${ROOT_DIR}/.env.example" "${TARGET}/.env.example"
  tar -czf "${OUT_DIR}/owlayai-server-${VERSION}-linux-${ARCH}.tar.gz" -C "$STAGE_DIR" "owlayai-server-linux-${ARCH}"
done

rm -rf "$STAGE_DIR"
echo "[3/3] Generating SHA256SUMS.txt..."
(cd "$OUT_DIR" && sha256sum *.tar.gz > SHA256SUMS.txt)
ls -lh "$OUT_DIR"
