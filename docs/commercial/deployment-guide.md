# 部署指南（香港 / 海外服务器一键上线）

本文面向首次部署 cgcode API 的站长，从零开始讲清：买什么服务器、域名怎么解析、怎么安装、上线前检查什么、数据怎么备份与恢复。

> 适用版本：cgcode API 商业版（基于 New API v1.0.0-rc.51 二次开发）。命令在 Ubuntu / Debian 系 Linux 服务器上验证；其他发行版请对照调整包管理器命令。

## 1. 服务器选购建议

| 项目 | 起步配置（个人 / 小流量） | 推荐配置（正式运营） |
| --- | --- | --- |
| CPU | 2 核 | 4 核 |
| 内存 | 4 GB | 8 GB |
| 硬盘 | 40 GB SSD | 60 GB 以上 SSD（预留备份与日志空间） |
| 带宽 | 5 Mbps 或按量计费 | 5 Mbps 以上，按量 / 固定带宽按客户量选 |
| 地域 | 香港、新加坡、日本等海外节点 | 香港低延迟节点优先；面向境外用户可选美西 / 欧洲 |

要点：

- **免 ICP 备案**：选择香港或海外节点即可直接绑定域名提供 Web 服务，无需国内备案；若面向中国大陆境内公众经营性提供生成式 AI 服务，另有内容安全与资质要求，见私有运营手册《合规红线与风险须知》。
- 内存不要低于 2 GB：PostgreSQL + Redis + 网关进程同时运行，内存不足会触发 OOM 被杀。
- 系统建议 Ubuntu 22.04 LTS / 24.04 LTS 或 Debian 12。

## 2. 域名解析

1. 在域名服务商处添加一条 **A 记录**：主机记录填 `@`（或子域名如 `api`），记录值填服务器公网 IP。
2. 如需 `www` 或其他子域名，各加一条 A 记录指向同一 IP。
3. 等待解析生效（本地 `ping api.example.com` 能解析到服务器 IP 即可）。

## 3. 安全组 / 防火墙放行端口

在云厂商控制台的安全组中放行：

| 端口 | 用途 | 是否必须 |
| --- | --- | --- |
| TCP 80 | HTTP，用于 Caddy 申请与续签 HTTPS 证书 | 必须放行 |
| TCP 443 | HTTPS 网站访问 | 必须放行 |
| TCP 22 | SSH 远程登录 | 必须放行，但建议限制来源 IP |

注意：

- 如果服务器内部还启用了 `ufw` 防火墙，也要在服务器本机放行 80 / 443：

```bash
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 22/tcp   # 别把 SSH 关在门外
sudo ufw reload
```

- 3000 端口是网关容器内部端口，**不需要**对公网开放；对外只暴露 80 / 443，由 Caddy 反代。

## 4. 方式一：一键脚本安装（推荐）

### 4.1 执行脚本

```bash
# 克隆仓库（如服务器已按 Git 方式部署，可跳过克隆）
git clone https://github.com/chengpt2025-hub/cgcode-api.git
cd cgcode-api/deploy/server

# 交互安装
sudo bash install.sh

# 或非交互模式（指定域名）
# sudo bash install.sh --domain api.example.com --non-interactive
```

### 4.2 脚本自动完成的事项

1. 检查并安装 Docker Engine 与 Docker Compose 插件；
2. 生成数据库强密码、`SESSION_SECRET`、`CHANNEL_KEY_SECRET` 等随机密钥，写入 `deploy/server/.env`；
3. 启动 PostgreSQL 16、Redis 7 与网关容器；
4. 配置 Caddy 按域名自动申请并续签 HTTPS 证书；
5. 配置定时任务：每日自动备份数据库到 `./backups/`，保留 14 天；
6. 运行商业初始化脚本 `scripts/commercial-init.py`：创建管理员账号、确认支付合规开关、关闭自用模式、关闭新用户注册赠送。

### 4.3 查看管理员凭据

安装完成后，脚本会在部署目录生成管理员凭据文件（`.admin-credentials.txt`），查看方式：

```bash
cd /home/user/cgcode-api/deploy/server   # 以实际部署目录为准
cat .admin-credentials.txt
```

文件内包含初始管理员用户名与随机密码。**请立即登录后台修改密码，并把该文件从服务器删除或离线妥善保存**，不要长期留在可被读取的目录里。

## 5. 方式二：Docker Compose 手动安装

```bash
git clone https://github.com/chengpt2025-hub/cgcode-api.git
cd cgcode-api

# 1. 复制并编辑环境变量
cp deploy/server/.env.example deploy/server/.env
vi deploy/server/.env
```

`.env` 中至少需要填写 / 确认：

- 站点公网域名（Caddy 申请证书与回调地址使用）；
- 数据库密码（PostgreSQL 用户密码）；
- `SESSION_SECRET`：会话签名密钥，改成长随机字符串；
- `CHANNEL_KEY_SECRET`：渠道密钥加密主密钥，长随机字符串，**一旦启用加密不可随意更换**（见 [安全说明](security.md)）；
- Redis 密码。

```bash
# 2. 启动服务（首次会构建镜像，耗时较长）
docker compose -f deploy/server/docker-compose.yml --env-file deploy/server/.env up -d --build

# 3. 查看容器状态
docker compose -f deploy/server/docker-compose.yml ps
```

服务启动后，运行商业初始化脚本（不运行则卡密、在线支付、订阅、邀请奖励全部不可用）：

```bash
python3 scripts/commercial-init.py \
  --base-url "http://127.0.0.1:3000" \
  --username admin \
  --password "<你的强密码>" \
  --site-name "cgcode API"
```

### 5.1 后续升级

```bash
cd cgcode-api
# 1. 升级前先手动备份（见第 8 节）
bash deploy/server/backup.sh

# 2. 拉取新版代码
git pull

# 3. 重新构建并启动
docker compose -f deploy/server/docker-compose.yml --env-file deploy/server/.env up -d --build
```

> 升级代码时**不要更换 `.env` 里的 `CHANNEL_KEY_SECRET` 和数据库密码**；更换加密主密钥会导致已加密的渠道 Key 无法解密。

## 6. 首次上线检查清单

用浏览器**无痕窗口**打开 `https://你的域名`，逐项确认：

1. 浏览器地址栏出现锁标志，HTTPS 证书有效（不是「不安全」警告）；
2. 页面页脚可见 New API 英文署名、原项目链接与本修改版源码链接；
3. 打开引导页 `https://你的域名/guide`，确认客户端接入教程正常显示；
4. 用管理员账号登录后台，左侧菜单可见：概览、数据看板、API 密钥、使用日志、钱包、渠道、模型、用户、兑换码、订阅、系统设置等；
5. 完成一笔测试充值（卡密或小额在线支付），并创建一个测试令牌发一次流式与非流式请求，核对额度扣减正常。

## 7. 部署目录与关键文件

| 路径 | 说明 |
| --- | --- |
| `deploy/server/docker-compose.yml` | PostgreSQL / Redis / 网关 / Caddy 编排文件 |
| `deploy/server/.env.example` | 环境变量模板，复制为 `.env` 后填写 |
| `deploy/server/Caddyfile` | Caddy 反向代理与自动 HTTPS 配置 |
| `deploy/server/install.sh` | 一键安装脚本 |
| `deploy/server/backup.sh` | 手动数据库备份脚本 |
| `./backups/` | 自动 / 手动备份产物目录（默认保留 14 天） |

## 8. 备份与恢复

### 8.1 备份机制

- 系统每日自动备份数据库到部署目录下的 `./backups/`，默认保留 14 天；
- 手动备份：在部署目录执行 `bash backup.sh`，生成一份带时间戳的备份文件；
- **不要把 `.env` 放进备份目录或数据库备份压缩包内**：`.env` 里有加密主密钥与数据库密码，若随备份一起泄露，数据库加密便失去意义。

### 8.2 异地备份（建议）

备份文件只放在同一台服务器上风险很高，请定期下载到本地电脑或另一处存储。

Mac / Linux 终端执行 `scp` 下载：

```bash
scp root@服务器IP:/路径/to/backups/cgcode-YYYYMMDD-HHMMSS.sql.gz ~/Downloads/
```

Windows PowerShell 执行：

```powershell
scp root@服务器IP:/路径/to/backups/cgcode-YYYYMMDD-HHMMSS.sql.gz $HOME\Downloads\
```

### 8.3 恢复演练（上线前务必做一次）

在一台测试环境（或新数据库实例）上验证备份可用：

1. 准备一个空的 PostgreSQL 数据库；
2. 解压备份文件并导入：

```bash
gunzip -c cgcode-YYYYMMDD-HHMMSS.sql.gz | \
  psql "postgresql://<用户>:<密码>@<主机>:5432/<新库名>"
```

3. 用恢复后的库启动网关，登录后台确认渠道、用户、卡密、令牌数据完整；
4. 确认恢复流程跑通后，再把备份节奏固化到日常运维。

> 恢复时数据库连接信息（`SQL_DSN`）与 `.env` 中的 `CHANNEL_KEY_SECRET` 必须与备份时一致，否则加密的渠道 Key 无法解密。
