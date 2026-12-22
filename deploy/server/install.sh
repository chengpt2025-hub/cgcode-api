#!/usr/bin/env bash
# =============================================================================
# cgcode API 一键部署脚本（海外 Linux 服务器，Docker Compose + Caddy 自动 HTTPS）
#
# 用法：
#   sudo bash install.sh [--domain api.example.com] [--non-interactive] [--build]
#
# 参数：
#   --domain <域名>   站点域名（也可用环境变量 DOMAIN 传入；不带 https:// 前缀）
#   --non-interactive 非交互模式：未提供域名时自动取服务器公网/内网 IP，不再 read 询问
#   --build           强制从本地源码构建镜像（默认先拉预构建镜像，拉不到自动降级本地构建）
#   --help            显示帮助
# =============================================================================
set -euo pipefail

# -----------------------------------------------------------------------------
# 路径定位：本脚本位于 deploy/server/ 下，仓库根目录为上两级
# -----------------------------------------------------------------------------
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
ENV_FILE="${SCRIPT_DIR}/.env"
CRED_FILE="${SCRIPT_DIR}/.admin-credentials.txt"
INIT_PY="${REPO_ROOT}/scripts/commercial-init.py"

# -----------------------------------------------------------------------------
# 参数解析
# -----------------------------------------------------------------------------
DOMAIN="${DOMAIN:-}"
NON_INTERACTIVE=0
FORCE_BUILD=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain)
      DOMAIN="${2:-}"
      shift 2
      ;;
    --non-interactive)
      NON_INTERACTIVE=1
      shift
      ;;
    --build)
      FORCE_BUILD=1
      shift
      ;;
    --help|-h)
      grep '^#' "$0" | sed 's/^# \?//'
      exit 0
      ;;
    *)
      echo "未知参数：$1" >&2
      exit 2
      ;;
  esac
done

# -----------------------------------------------------------------------------
# 工具函数
# -----------------------------------------------------------------------------
log()  { echo -e "\033[1;36m[install]\033[0m $*"; }
warn() { echo -e "\033[1;33m[install][警告]\033[0m $*" >&2; }
die()  { echo -e "\033[1;31m[install][错误]\033[0m $*" >&2; exit 1; }

gen_hex() {
  # 生成 64 位十六进制随机串（openssl 优先，/dev/urandom 兜底）
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
  else
    head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'
  fi
}

gen_admin_password() {
  # 16 位大小写字母+数字，避免特殊字符在 URL / SQL / 配置文件中引发转义问题
  local alphabet='ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789'
  local pw=""
  local i
  for i in $(seq 1 16); do
    pw+="${alphabet:$((RANDOM % ${#alphabet})):1}"
  done
  echo "$pw"
}

# 读取 .env 中的某个值（未设置返回空）
env_get() {
  local key="$1"
  [[ -f "$ENV_FILE" ]] || return 0
  grep -E "^${key}=" "$ENV_FILE" | tail -n 1 | cut -d= -f2- || true
}

# 仅当 .env 中不存在该键（或值为空）时写入，绝不覆盖已有密钥/密码
env_set_if_missing() {
  local key="$1"
  local value="$2"
  local existing
  existing="$(env_get "$key")"
  if [[ -z "$existing" ]]; then
    echo "${key}=${value}" >> "$ENV_FILE"
  fi
}

# -----------------------------------------------------------------------------
# 1. 权限与系统检查
# -----------------------------------------------------------------------------
if [[ "$(id -u)" -ne 0 ]] && ! command -v sudo >/dev/null 2>&1; then
  die "请以 root 身份运行，或在有 sudo 权限的用户下执行：sudo bash install.sh"
fi

SYS_ID="$(. /etc/os-release 2>/dev/null && echo "${ID:-unknown}")"
case "$SYS_ID" in
  ubuntu|debian|pop|linuxmint|raspbian|unknown)
    log "检测到操作系统：${SYS_ID}，继续安装。"
    ;;
  *)
    warn "当前系统 ${SYS_ID} 未在官方测试列表内；脚本仍会尝试继续，如遇包管理问题请改用 Ubuntu 22.04/24.04 或 Debian 12。"
    ;;
esac

# -----------------------------------------------------------------------------
# 2. Docker 与 Compose 插件安装（缺失才装）
# -----------------------------------------------------------------------------
if ! command -v docker >/dev/null 2>&1; then
  log "未检测到 Docker，使用官方脚本安装…"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL https://get.docker.com | sh
  elif command -v wget >/dev/null 2>&1; then
    wget -qO- https://get.docker.com | sh
  else
    die "需要 curl 或 wget 以下载 Docker 安装脚本。"
  fi
  if command -v systemctl >/dev/null 2>&1; then
    systemctl enable --now docker || true
  fi
else
  log "Docker 已安装：$(docker --version)"
fi

# docker compose 插件（新版）；老版独立 docker-compose 不作为依赖目标
if ! docker compose version >/dev/null 2>&1; then
  die "未检测到 Docker Compose 插件。请先安装：apt-get install -y docker-compose-plugin（或按官方文档安装 compose 插件）。"
fi
log "Compose 插件可用：$(docker compose version | head -n 1)"

# -----------------------------------------------------------------------------
# 3. 域名确认（交互 / 非交互）
# -----------------------------------------------------------------------------
strip_scheme() {
  local d="$1"
  d="${d#http://}"
  d="${d#https://}"
  d="${d%/}"
  echo "$d"
}

detect_server_ip() {
  local ip=""
  ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  [[ -z "$ip" ]] && ip="$(curl -fsS --max-time 5 https://ifconfig.me 2>/dev/null || true)"
  echo "${ip:-127.0.0.1}"
}

DOMAIN="$(strip_scheme "${DOMAIN:-}")"

if [[ -z "$DOMAIN" ]]; then
  if [[ "$NON_INTERACTIVE" -eq 1 ]]; then
    DOMAIN="$(detect_server_ip)"
    warn "非交互模式且未提供域名，使用服务器地址：${DOMAIN}（HTTPS 证书需要正式域名，正式上线请通过 --domain 指定）。"
  else
    read -rp "请输入站点域名（例如 api.example.com，不要带 https:// 前缀）: " DOMAIN
    DOMAIN="$(strip_scheme "${DOMAIN:-}")"
  fi
fi
[[ -z "$DOMAIN" ]] && die "未提供站点域名，无法继续。"

# -----------------------------------------------------------------------------
# 4. 生成 / 补齐 .env（已有密钥与密码一律不覆盖，避免重装导致密钥轮换解不开数据）
# -----------------------------------------------------------------------------
log "准备环境变量文件：${ENV_FILE}"
[[ -f "$ENV_FILE" ]] || touch "$ENV_FILE"
chmod 600 "$ENV_FILE"

env_set_if_missing "DOMAIN" "$DOMAIN"
env_set_if_missing "ADMIN_USER" "${ADMIN_USER:-admin}"
env_set_if_missing "POSTGRES_USER" "cgcode"
env_set_if_missing "POSTGRES_DB" "cgcode"
env_set_if_missing "TZ" "Asia/Shanghai"
env_set_if_missing "GATEWAY_IMAGE" "ghcr.io/chengpt2025-hub/cgcode-api:latest"

# 数据库 / Redis 密码（缺失才生成）
env_set_if_missing "POSTGRES_PASSWORD" "$(gen_hex)"
env_set_if_missing "REDIS_PASSWORD" "$(gen_hex)"

# 会话 / 加密 / 渠道主密钥（缺失才生成；已存在的 .env 绝不改动）
env_set_if_missing "SESSION_SECRET" "$(gen_hex)"
env_set_if_missing "CRYPTO_SECRET" "$(gen_hex)"
env_set_if_missing "CHANNEL_KEY_SECRET" "$(gen_hex)"

# 管理员密码：优先环境变量 ADMIN_PASSWORD，其次 .env 已有值，最后自动生成
ADMIN_USER="$(env_get ADMIN_USER)"
ADMIN_PASSWORD="${ADMIN_PASSWORD:-$(env_get ADMIN_PASSWORD)}"
if [[ -z "$ADMIN_PASSWORD" ]]; then
  ADMIN_PASSWORD="$(gen_admin_password)"
fi
env_set_if_missing "ADMIN_PASSWORD" "$ADMIN_PASSWORD"

# 易支付可选参数（留空即不启用在线支付）
env_set_if_missing "EPAY_ADDRESS" ""
env_set_if_missing "EPAY_ID" ""
env_set_if_missing "EPAY_KEY" ""

EPAY_ADDRESS="$(env_get EPAY_ADDRESS)"
EPAY_ID="$(env_get EPAY_ID)"
EPAY_KEY="$(env_get EPAY_KEY)"

# -----------------------------------------------------------------------------
# 5. 拉取 / 构建镜像并启动服务
# -----------------------------------------------------------------------------
cd "$SCRIPT_DIR"

PULL_IMAGE="${PULL_IMAGE:-true}"
IMAGE_PULLED=0

if [[ "$FORCE_BUILD" -eq 0 && "$PULL_IMAGE" == "true" ]]; then
  log "尝试拉取预构建镜像…"
  if docker compose pull; then
    IMAGE_PULLED=1
  else
    warn "镜像拉取失败（首次发布前可能尚未推送），将降级为本地源码构建。"
  fi
fi

log "启动容器（docker compose up -d）…"
if [[ "$IMAGE_PULLED" -eq 1 && "$FORCE_BUILD" -eq 0 ]]; then
  docker compose up -d
else
  # 拉不到镜像或 --build：本地源码构建，确保一定能起服务
  docker compose up -d --build
fi

# -----------------------------------------------------------------------------
# 6. 等待网关健康（仅 127.0.0.1 可达，公网不暴露 3000）
# -----------------------------------------------------------------------------
log "等待网关就绪（最多 120 秒）…"
READY=0
for _ in $(seq 1 120); do
  if curl -fsS --max-time 3 "http://127.0.0.1:3000/api/status" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 1
done
[[ "$READY" -eq 1 ]] || die "网关 120 秒内未就绪，请执行 docker compose logs gateway 排查。"
log "网关已就绪：http://127.0.0.1:3000"

# -----------------------------------------------------------------------------
# 7. 商业初始化（调用 W2 提供的 scripts/commercial-init.py，参数按总契约固定）
# -----------------------------------------------------------------------------
if [[ -f "$INIT_PY" ]]; then
  log "执行商业初始化脚本…"
  INIT_ARGS=(
    --base-url "http://127.0.0.1:3000"
    --username "$ADMIN_USER"
    --password "$ADMIN_PASSWORD"
    --site-name "cgcode API"
  )
  if [[ -n "$EPAY_ADDRESS" && -n "$EPAY_ID" && -n "$EPAY_KEY" ]]; then
    INIT_ARGS+=(--epay-address "$EPAY_ADDRESS" --epay-id "$EPAY_ID" --epay-key "$EPAY_KEY")
  fi
  python3 "$INIT_PY" "${INIT_ARGS[@]}"
else
  warn "未找到 ${INIT_PY}（W2 脚本尚未并入）。请在合并后手动执行："
  echo "    python3 ${INIT_PY} --base-url http://127.0.0.1:3000 --username \"$ADMIN_USER\" --password \"<管理员密码>\" --site-name \"cgcode API\"" >&2
fi

# -----------------------------------------------------------------------------
# 8. HTTPS 状态检查与最终信息输出
# -----------------------------------------------------------------------------
log "检查 HTTPS 站点（证书首次申请可能需要数十秒）…"
HTTPS_OK=0
for _ in $(seq 1 6); do
  if curl -fsSI --max-time 5 "https://${DOMAIN}" >/dev/null 2>&1; then
    HTTPS_OK=1
    break
  fi
  sleep 10
done

if [[ "$HTTPS_OK" -eq 1 ]]; then
  log "HTTPS 站点可访问：https://${DOMAIN}"
else
  warn "暂未检测到 HTTPS 访问。请确认：DNS A 记录已指向本服务器 IP；安全组/防火墙已放行 80、443；域名未被墙。"
fi

# 管理员凭据写入 600 权限文件
cat > "$CRED_FILE" <<EOF
cgcode API 初始管理员凭据（请立即保存并登录后台修改密码）
生成时间: $(date '+%Y-%m-%d %H:%M:%S')
站点地址: https://${DOMAIN}（登录后进入控制台）
用户名:   ${ADMIN_USER}
密码:     ${ADMIN_PASSWORD}

注意：
- 本文件仅保存在服务器本地，权限 600，请勿公开分享该目录。
- 渠道密钥主密钥 CHANNEL_KEY_SECRET 已写入 .env，必须与数据库一起备份，切勿更换。
EOF
chmod 600 "$CRED_FILE"

echo ""
echo "================================================================"
log "部署完成！"
echo "  站点地址:       https://${DOMAIN}"
echo "  管理后台:       https://${DOMAIN}（登录后进入控制台）"
echo "  管理员用户名:   ${ADMIN_USER}"
echo "  管理员密码文件: ${CRED_FILE}"
echo "  易支付配置:     $([[ -n "$EPAY_ADDRESS" ]] && echo 已启用 || echo 未启用（仅卡密充值）)"
echo ""
echo "日常维护命令（在 ${SCRIPT_DIR} 目录下执行）："
echo "  查看日志:   docker compose logs -f gateway"
echo "  重启服务:   docker compose restart gateway"
echo "  升级镜像:   docker compose pull && docker compose up -d"
echo "  手动备份:   bash backup.sh"
echo "  备份目录:   ./backups/（保留最近 14 天）"
echo "================================================================"
