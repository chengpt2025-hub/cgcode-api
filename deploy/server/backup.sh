#!/usr/bin/env bash
# =============================================================================
# cgcode API 手动立即备份脚本
# 在 deploy/server/ 目录下执行：bash backup.sh
# 备份文件输出到 ./backups/manual-YYYYmmdd-HHMMSS.sql.gz
# =============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# 读取 .env（若存在）
if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
fi

POSTGRES_USER="${POSTGRES_USER:-cgcode}"
POSTGRES_DB="${POSTGRES_DB:-cgcode}"
BACKUP_DIR="./backups"
mkdir -p "$BACKUP_DIR"

TS="$(date +%Y%m%d-%H%M%S)"
OUT="${BACKUP_DIR}/manual-${TS}.sql.gz"

echo "[backup] 正在导出数据库 ${POSTGRES_DB} …"
docker compose exec -T postgres \
  pg_dump -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" \
  | gzip > "$OUT"

SIZE="$(du -h "$OUT" | awk '{print $1}')"
echo "[backup] 备份完成：${OUT}（${SIZE}）"
echo "[backup] 自动定时备份由 backup 容器每 24 小时执行一次，保留最近 14 天。"
