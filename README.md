<div align="center">

# cgcode API — 商业级大模型 API 中转与分发平台

**基于 [New API](https://github.com/QuantumNous/new-api)（v1.0.0-rc.51）二次开发增强的商业运营版本**

多渠道负载均衡 · 卡密兑换充值 · 易支付扫码收款 · 渠道密钥落库加密 · 海外服务器一键部署

[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-brightgreen.svg)](LICENSE)
[![Base: New API v1.0.0-rc.51](https://img.shields.io/badge/Base-New%20API%20v1.0.0--rc.51-blue.svg)](https://github.com/QuantumNous/new-api)
[![Status: Commercial Build](https://img.shields.io/badge/Status-Commercial%20Build-orange.svg)](#)

</div>

---

## 目录

- [产品简介](#产品简介)
- [核心特性](#核心特性)
- [快速开始](#快速开始)
- [使用流程（三步开店）](#使用流程三步开店)
- [文档索引](#文档索引)
- [开源协议与版权声明](#开源协议与版权声明)

---

## 产品简介

**cgcode API** 是一套面向 API 中转 / 分发运营场景的大模型网关系统：站长在上游渠道（官方或合规供应商）接入模型 Key，平台统一以 OpenAI 兼容协议对外提供 `/v1/chat/completions` 等接口；客户在站内注册、充值（卡密兑换或在线扫码支付）、创建 API 令牌，按实际 token 用量按量扣费，余额不足自动拒绝调用。

本期核心闭环：**注册登录 → 充值（卡密 / 易支付）→ 创建令牌 → 调用 `/v1/...` 按量扣费 → 余额不足拒绝**。部署目标为香港或海外云服务器（免 ICP 备案），Docker Compose 一键上线（PostgreSQL 16 + Redis 7 + 自动 HTTPS + 定时备份）。

## 核心特性

### 底座原生能力（继承自 New API）

- **OpenAI 兼容接口**：提供 `/v1/chat/completions`、`/v1/completions`、`/v1/embeddings`、`/v1/images/generations` 等标准接口，可直接对接 Cherry Studio、Cline、Dify、Chatbox、各类 SDK 与客户端。
- **多渠道负载均衡**：渠道按优先级（Priority）与权重（Weight）分流，支持自动重试、故障切换与后台主动探测。
- **令牌管理**：按令牌设置额度上限、过期时间、可用模型限制与 IP 限制。
- **额度计费**：按模型倍率、补全倍率、缓存倍率、分组倍率进行 token 计费；支持固定单价模型与倍率模型两种计价方式。
- **兑换码（卡密）**：批量生成卡密，客户凭卡密兑换额度。
- **订阅套餐、用户分组、签到奖励、邀请奖励**等底座运营能力（按需开启）。

### 本版本商业增强

1. **渠道 API Key AES-256-GCM 落库加密**：渠道密钥以 `enc:v1:` 前缀密文存储，数据库备份泄露后在缺少主密钥的情况下无法直接还原上游 Key（详见 [安全文档](docs/commercial/security.md)）。
2. **易支付回调金额严格核验 + 幂等防重入账**：回调先验签、再校验订单与支付方式，数据库行锁 + 事务状态校验保证同一笔订单不会重复入账；签名失败、金额不符、订单不存在均记录日志并拒绝。
3. **商业安全初始化**：默认关闭自用模式、新用户注册 0 赠送（防羊毛党）、支付合规开关一键确认、在线支付默认仅保留支付宝 / 微信。
4. **新手接入引导页 `/guide`**：面向客户的接入说明，提供 Cherry Studio / Cline / Dify / Chatbox / SDK 等客户端的配置示例与一键复制信息。
5. **合规可见页脚署名与源码链接**：页脚保留 New API 英文署名、原项目链接与本修改版源码仓库链接（合规要求，不可移除）。
6. **海外一键部署与自动打包**：Docker Compose 编排 PostgreSQL + Redis + Caddy（自动 HTTPS）+ 定时备份；GitHub Actions 自动构建镜像。

> 说明：以上为合并完成后的目标形态。当前仓库各模块正在并行集成，以最终可运行版本为准。

## 快速开始

### 方式一：一键部署脚本（推荐正式运营）

适用于一台全新的香港 / 海外云服务器。

```bash
# 1. 克隆本仓库
git clone https://github.com/chengpt2025-hub/cgcode-api.git
cd cgcode-api

# 2. 进入部署目录并运行一键脚本
cd deploy/server
sudo bash install.sh
# 非交互模式（指定域名与管理员账号）：
# sudo bash install.sh --domain api.example.com --non-interactive
```

脚本会自动完成：安装 Docker / Compose 依赖 → 生成强密码与环境配置 → 启动 PostgreSQL、Redis 与网关服务 → 配置 Caddy 自动 HTTPS → 运行商业初始化脚本（创建管理员、确认支付合规开关、关闭自用模式、关闭新用户赠送）。安装完成后按提示查看管理员凭据文件。

> 详细参数、端口、备份与上线检查见 [部署指南](docs/commercial/deployment-guide.md)。

### 方式二：Docker Compose 手动部署

```bash
git clone https://github.com/chengpt2025-hub/cgcode-api.git
cd cgcode-api

# 1. 复制环境变量模板并编辑（域名、数据库密码、密钥等）
cp deploy/server/.env.example deploy/server/.env
# 编辑 deploy/server/.env，至少填写：站点域名、数据库密码、SESSION_SECRET、CHANNEL_KEY_SECRET

# 2. 启动服务
docker compose -f deploy/server/docker-compose.yml --env-file deploy/server/.env up -d --build
```

服务启动后，**必须**再运行商业初始化脚本确认支付合规开关（否则卡密、在线支付、订阅、邀请奖励全部不可用）：

```bash
python3 scripts/commercial-init.py \
  --base-url "http://127.0.0.1:3000" \
  --username admin \
  --password "<你的强密码>" \
  --site-name "cgcode API"
# 可选透传易支付参数：--epay-address https://pay.example.com --epay-id <PID> --epay-key <KEY>
```

### 方式三：从源码本地编译运行（开发 / 测试）

环境要求：

- Go **1.26.10**（以仓库根目录 `go.mod` 为准，`GOTOOLCHAIN=auto` 可自动拉取工具链）
- Bun **1.4.4** 及以上（前端构建，`web/package.json` 中 `packageManager` 为 `bun@1.4.4`）
- Node.js 用于前端构建配套工具链

```bash
# 1. 构建前端
cd web
bun install --frozen-lockfile
bun run build
cd ..

# 2. 写入版本号并编译后端
echo "v1.0.0-commercial" > VERSION
CGO_ENABLED=0 go build -ldflags "-s -w" -o cgcode-api .

# 3. 启动（本地测试可使用 SQLite）
export SESSION_SECRET="<至少 16 位随机字符串>"
export CHANNEL_KEY_SECRET="<渠道密钥加密主密钥，至少 16 位随机字符串>"
export SQLITE_PATH=./data/cgcode.db
./cgcode-api --port 3000

# 4. 商业初始化（另开终端）
python3 scripts/commercial-init.py \
  --base-url http://127.0.0.1:3000 \
  --username admin --password "<你的强密码>"
```

## 使用流程（三步开店）

1. **添加上游渠道**：后台「渠道」页面添加各模型的上游 Key、可用模型与分组，配置优先级 / 权重与模型重定向。
2. **设置定价与收款**：在「系统设置 → 计费与支付」中配置模型定价、分组倍率、充值汇率与易支付参数；详见 [易支付配置](docs/commercial/epay-setup.md) 与 [定价与倍率说明](docs/commercial/pricing-and-ratio.md)。
3. **生成卡密 / 开放充值**：在「兑换码」页面批量生成卡密售卖，或开放在线扫码充值，客户在「钱包」页面充值并到「API 密钥」页面创建令牌调用接口。新客户可访问引导页 `/guide` 查看客户端接入教程。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [部署指南](docs/commercial/deployment-guide.md) | 服务器选购、域名解析、一键脚本 / Compose 安装、首次上线检查、备份与恢复演练 |
| [易支付配置](docs/commercial/epay-setup.md) | 卡密与在线收款的关系、易支付三参数填写、回调地址核对、金额汇率与小额真实测试 SOP |
| [安全说明](docs/commercial/security.md) | 渠道密钥保险库原理、密钥备份纪律、生产安全基线与常见攻击防护 |
| [定价与倍率说明](docs/commercial/pricing-and-ratio.md) | 额度单位、充值汇率、模型 / 补全 / 缓存 / 分组倍率的计费公式与数值示例 |
| [MODIFICATIONS.md](MODIFICATIONS.md) | 本修改版相对上游 New API 的商业修改清单（合规留痕） |

## 开源协议与版权声明

### 许可证

本项目基于 [New API](https://github.com/QuantumNous/new-api) 二次开发，遵循 **GNU Affero General Public License v3.0（AGPLv3）** 及仓库内 `NOTICE` 文件第 7 条（Section 7）附加条款。上游版权信息：Copyright (c) QuantumNous and contributors。

### 必须保留的署名与链接（合规硬要求）

修改版网站 UI 必须在页脚或显著的「关于 / 法律 / 署名」位置保留以下三项，**不得删除、篡改或隐藏**：

- 英文原句：`Frontend design and development by New API contributors.`
- 原项目可见链接：`https://github.com/QuantumNous/new-api`
- 本修改版源码仓库可见链接：`https://github.com/chengpt2025-hub/cgcode-api`（文字如 `Source / 源码`）

去除上述署名与源码链接将违反许可证附加条款。

### AGPLv3 第 13 条（网络服务提供源码）

按 AGPLv3 第 13 条，通过网络使用本软件的用户有权获取该服务对应的完整源代码。本仓库即为本修改版的公开源代码仓库；部署对外提供服务时，请保持仓库公开，或在服务中向用户提供同等可获取的源码渠道。**不要在将仓库设为私有后仍不向服务用户提供源码。**

如需闭源或商业授权方案，请联系 New API 官方（以官方 `README` 与 `NOTICE` 说明为准）。

### 保留的法律文件

仓库根目录以下文件均已完整保留，不得删除或篡改：

- `LICENSE` — AGPLv3 许可证全文
- `NOTICE` — 上游署名、附加条款与第三方声明
- `THIRD-PARTY-LICENSES.md` — 第三方依赖许可证清单
