# cgcode API 服务器部署指南（一键部署 + 自动 HTTPS）

面向海外 Linux 服务器（免 ICP 备案）的生产部署包。所有服务跑在 Docker 容器内，对外只暴露 80/443，由 Caddy 自动申请并续期 HTTPS 证书。

---

## 一、部署前准备

### 1. 买一台海外服务器

- 推荐配置：**2 核 4G 起步**；渠道多、流量大时选 **4 核 8G**。
- 系统：**Ubuntu 22.04 / 24.04** 或 **Debian 12**。
- 可选服务商（按自身网络与价格选择，仅通用建议）：阿里云/腾讯云香港轻量、雨云、RackNerd、Vultr、DigitalOcean 等。
- 节点尽量选离目标客户近、网络稳定的地区；面向国内客户优先香港、新加坡。

### 2. 准备一个域名并解析

1. 在域名服务商后台添加一条 **A 记录**：
   - 主机记录：`api`（或其他前缀）
   - 记录值：服务器公网 IP
2. 等待 DNS 生效（可用 `dig api.example.com` 或 `nslookup` 确认已解析到服务器 IP）。

> 证书由 Caddy 自动申请（Let's Encrypt），必须是正式域名，不能直接用 IP 申请 HTTPS 证书。

### 3. 放行防火墙端口（两层都要开！）

- **云厂商安全组**：在控制台防火墙/安全组规则里放行 **80** 和 **443** 端口（TCP）。
- **服务器系统防火墙**：
  - Ubuntu/Debian（ufw）：`sudo ufw allow 80/tcp && sudo ufw allow 443/tcp && sudo ufw reload`
  - 若用 firewalld：`sudo firewall-cmd --permanent --add-service=http --add-service=https && sudo firewall-cmd --reload`

> 只放行 22（SSH）、80、443 即可；PostgreSQL、Redis、网关 3000 端口都不要对外暴露。

---

## 二、一键部署

### 方式 A：交互式（首次部署推荐）

SSH 登录服务器后，进入本目录（`deploy/server/`）执行：

```bash
sudo bash install.sh
```

脚本会提示输入域名；自动安装 Docker（如缺失）、生成 `.env` 与强随机密钥、拉取/构建镜像、启动容器、等待网关就绪并完成商业初始化。

### 方式 B：非交互（自动化 / CI 场景）

```bash
sudo DOMAIN=api.example.com bash install.sh --non-interactive
```

可选参数：

| 参数 | 说明 |
|---|---|
| `--domain <域名>` | 指定站点域名（也可用环境变量 `DOMAIN`） |
| `--non-interactive` | 非交互模式，未提供域名时自动取服务器 IP |
| `--build` | 强制从本地源码构建镜像（默认先拉预构建镜像，拉不到自动降级本地构建） |

### 环境变量说明（`.env`）

`install.sh` 会自动生成 `.env`，已存在的密钥/密码**不会被覆盖**（重装、升级时务必保留原 `.env`）。关键变量：

| 变量 | 说明 |
|---|---|
| `DOMAIN` | 站点域名，不带 `https://` 前缀 |
| `ADMIN_USER` / `ADMIN_PASSWORD` | 管理员账号；未指定密码时自动生成 16 位随机密码 |
| `POSTGRES_PASSWORD` / `REDIS_PASSWORD` | 数据库与 Redis 密码，自动生成 |
| `SESSION_SECRET` | 会话签名密钥 |
| `CRYPTO_SECRET` | 上游通用加密密钥 |
| `CHANNEL_KEY_SECRET` | **渠道密钥保险库主密钥**，与数据库持久绑定，启用后不可更换，否则已加密的渠道密钥无法解密！ |
| `EPAY_ADDRESS` / `EPAY_ID` / `EPAY_KEY` | 易支付参数，三项同时填写才启用在线扫码充值；留空则只保留卡密充值 |

> ⚠️ **最高优先级警告**：`CHANNEL_KEY_SECRET` 必须与数据库备份一起离线保管。更换该值 = 渠道密钥全部无法解密，渠道不可用。

### 部署完成后

- 站点：`https://<域名>`
- 管理员账号与初始密码写入部署目录下的 `.admin-credentials.txt`（权限 600），请立即保存并登录后台修改密码。

---

## 三、首次登录后的配置清单

1. **登录后台**：浏览器打开站点域名，用管理员账号登录。
2. **添加渠道**：在「渠道」页面添加上游模型渠道（OpenAI 兼容接口），填写渠道 Key、Base URL、可用模型。
3. **检查模型价格倍率**：在「模型价格」页面确认各模型的倍率与分组，避免计费亏损。
4. **设置充值汇率**：配置美元额度与人民币的兑换比例（`QuotaPerUnit` 对应 500000 额度 = $1）。
5. **充值方式**：
   - 卡密：在「卡密」页面生成卡密（名称、数量、面额），发给客户兑换充值。
   - 易支付（可选）：填写支付网关地址、商户 ID、商户密钥；并在系统选项里配置回调域名。
6. **回调域名（易支付）**：在后台系统选项中设置 `CustomCallbackAddress` 为正式站点地址（如 `https://api.example.com`），确保支付回调走对域名；留空则默认取请求域名。
7. **真实充值验证**：拿一个测试账号，充 1 张卡密（或 $1 额度），创建一个 API 令牌，发一条测试模型请求，确认扣费正常、余额扣减正确。

---

## 四、日常维护命令（在 `deploy/server/` 目录执行）

```bash
# 查看网关日志
docker compose logs -f gateway

# 重启网关
docker compose restart gateway

# 升级到最新镜像
docker compose pull && docker compose up -d

# 手动立即备份
bash backup.sh

# 查看容器状态
docker compose ps
```

- 自动定时备份由 `backup` 容器每 24 小时执行一次，备份文件在 `./backups/`，保留最近 **14 天**。
- 数据持久化目录：`./data`（应用数据）、`./logs`（日志）、`./backups`（备份）、`pg_data` 等命名卷（PostgreSQL 数据）。
- 修改 `.env` 后执行 `docker compose up -d` 即可重读配置并重建变更的容器。

---

## 五、常见问题

**Q：HTTPS 证书申请失败 / 站点打不开？**
- 确认 DNS A 记录已指向本机 IP；
- 确认 80、443 两层防火墙都已放行；
- 确认域名未被服务商屏蔽或被墙；
- 查看 Caddy 日志：`docker compose logs caddy`。

**Q：拉取预构建镜像失败？**
- 脚本会自动降级为本地源码构建（`docker compose up -d --build`）。
- 若 GHCR 镜像为私有，服务器可先 `docker login ghcr.io`（使用具备 `read:packages` 权限的 GitHub PAT），或直接走本地源码构建。

**Q：迁移 / 重装需要注意什么？**
- 完整复制 `.env`（尤其 `CHANNEL_KEY_SECRET`、`SESSION_SECRET`、数据库密码）；
- 迁移 PostgreSQL 数据卷或先备份 `./backups` 里的 SQL 备份；
- 密钥值必须与原库一致，否则渠道密钥解不开。
