# adortb-mmp — Mobile Measurement Partner (MMP)

移动端归因与测量服务，负责接收 click/impression/install 事件，执行归因决策，并向广告主下发 postback 通知。

## 系统架构

```
              ┌─────────────────────────────────────────┐
              │     Web SDK / iOS / Android / CTV       │
              └────────────────┬────────────────────────┘
                               ↓
                       ┌───────────────┐
                       │   ADX Core    │◀──外部 DSP─┐
                       └───────┬───────┘            │
                   ┌───────────┼───────────┐        │
                   ↓           ↓           ↓        │
              ┌────────┐ ┌────────┐ ┌────────┐     │
              │  DSP   │ │ ★MMP  │ │  SSAI  │─────┘
              └───┬────┘ └───┬────┘ └────────┘
                  ↓          ↓
              ┌───────────────────────────┐
              │  Event Pipeline (Kafka)   │
              └───────┬───────────────────┘
        ┌─────────────┼─────────────┐
        ↓             ↓             ↓
  ┌─────────┐   ┌──────────┐   ┌──────────┐
  │ Billing │   │   DMP    │   │   CDP    │
  └─────────┘   └──────────┘   └──────────┘
```

**MMP 所处位置**：接收移动 SDK 上报的事件流，执行归因决策，将结果写入 PostgreSQL，并通过 Kafka 向下游 Billing / CDP 发送 install 归因事件。

## 技术栈

| 组件 | 版本 |
|------|------|
| Go | 1.25.3 |
| PostgreSQL (lib/pq) | 1.12.3 |
| Redis (go-redis) | 9.18.0 |
| Prometheus | 1.23.2 |
| google/uuid | 1.6.0 |

## 目录结构

```
adortb-mmp/
├── cmd/mmp/main.go                          # 程序入口
├── internal/
│   ├── api/handler.go                       # HTTP 路由（9 个端点）
│   ├── attribution/engine.go                # 归因决策引擎
│   ├── attribution/window.go                # 时间窗口常量
│   ├── click/tracker.go                     # 点击追踪
│   ├── click/store.go                       # Redis 缓存 + PostgreSQL 持久化
│   ├── impression/tracker.go                # 展示追踪
│   ├── install/receiver.go                  # Install 接收（幂等去重）
│   ├── postback/sender.go                   # 异步 Postback（宏替换）
│   ├── skadnetwork/postback_parser.go       # SKAN v4.0 解析
│   ├── skadnetwork/signer.go                # SKAN 签名验证
│   ├── config/config.go                     # 环境变量配置
│   ├── store/store.go                       # DB/Redis 连接管理
│   ├── metrics/metrics.go                   # Prometheus 指标
│   └── models.go                            # 共享数据结构
├── migrations/001_mmp.up.sql                # 数据库迁移
└── docs/
    ├── architecture.md                      # 架构与流程图
    └── SDK_INTEGRATION.md                   # SDK 接入指南
```

## HTTP 端点

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /v1/click | 广告点击追踪，302 重定向至 deep_link |
| POST | /v1/impression | 广告展示上报 |
| POST | /v1/install | App install 归因决策 |
| POST | /v1/event | Post-install 事件上报 |
| POST | /v1/skan/postback | Apple SKAdNetwork v4.0 postback 接收 |
| GET | /v1/attribution/{device_id} | 查询设备归因结果 |
| POST | /v1/config/postback | Postback 配置管理 |
| GET | /health | 健康检查 |
| GET | /metrics | Prometheus 指标 |

## 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| MMP_PORT | 8094 | HTTP 监听端口（兼容 PORT） |
| MMP_DATABASE_DSN | postgres://postgres:postgres@localhost:5432/adortb?sslmode=disable | PostgreSQL 连接串 |
| MMP_REDIS_ADDR | localhost:6379 | Redis 地址 |
| MMP_REDIS_DB | 0 | Redis 数据库编号 |
| MMP_POSTBACK_TIMEOUT | 5s | Postback HTTP 请求超时 |
| MMP_SKAN_NETWORK_ID | — | Apple SKAN 网络 ID（可选） |
| SKAN_PUBLIC_KEY_PATH | — | SKAN 签名公钥 PEM 路径（可选） |

## 快速启动

### 依赖服务

```bash
# PostgreSQL
docker run -d --name pg \
  -e POSTGRES_DB=adortb \
  -e POSTGRES_PASSWORD=postgres \
  -p 5432:5432 postgres:15

# Redis
docker run -d --name redis -p 6379:6379 redis:7
```

### 数据库迁移

```bash
psql "$MMP_DATABASE_DSN" -f migrations/001_mmp.up.sql
```

### 运行服务

```bash
export MMP_DATABASE_DSN="postgres://postgres:postgres@localhost:5432/adortb?sslmode=disable"
export MMP_REDIS_ADDR="localhost:6379"

go run ./cmd/mmp
```

### 验证

```bash
curl http://localhost:8094/health
```

## 归因优先级算法

归因引擎按以下优先级依次匹配，首次命中即返回结果：

| 优先级 | 策略 | 匹配条件 | 时间窗口 | 归因类型 |
|--------|------|----------|----------|----------|
| 1 | 精确设备 ID 匹配 | IDFA / GAID 完全匹配 | 7 天 click | CTA（高置信度） |
| 2 | 指纹匹配 | IP + UA + OS + Model SHA256 | 24h click | CTA（低置信度） |
| 3 | View-through 归因 | 设备 ID 匹配 impression | 1 天 impression | VTA |
| 4 | Organic | 无任何命中 | — | Organic |

详细流程见 [docs/architecture.md](docs/architecture.md)。

## Postback 宏替换

广告主 Postback URL 模板支持以下宏，发送时自动替换为实际值：

```
{device_id}        设备唯一标识（IDFA/GAID）
{campaign_id}      广告活动 ID
{click_id}         点击事件 ID
{install_id}       Install 事件 ID
{click_time}       点击时间（RFC3339）
{install_time}     Install 时间（RFC3339）
{attribution_type} 归因类型（CTA/VTA/organic）
{app_id}           应用 ID
```

## 数据库表结构

| 表名 | 主要字段 | 说明 |
|------|----------|------|
| mmp_clicks | click_id, campaign_id, device_id, fingerprint_hash, click_time | 点击记录 |
| mmp_impressions | impression_id, campaign_id, device_id, impression_time | 展示记录 |
| mmp_installs | install_id, app_id, device_id, install_time | Install 记录 |
| mmp_attributions | install_id, click_id, impression_id, attribution_type, campaign_id | 归因结果 |
| mmp_postback_configs | advertiser_id, event, url, method, template | Postback 配置 |
| mmp_skan_postbacks | — | SKAN postback 原始记录 |

## 服务依赖关系

```
上游 (数据来源)
  移动 SDK (iOS / Android) ──► MMP

下游 (数据消费)
  MMP ──► Kafka topic: adortb.mmp.installs ──► CDPConsumer
  MMP ──► Kafka (归因事件) ──► Billing

中间件
  PostgreSQL  归因结果持久化
  Redis       点击数据热缓存（TTL 窗口对齐）
  Prometheus  /metrics 端点，指标采集
```

## Apple SKAdNetwork (SKAN) 4.0

- 接收 Apple 服务器推送的 SKAdNetwork postback
- 解析字段：version, ad-network-id, campaign-id, transaction-id, conversion-value
- 签名验证占位实现，生产环境需配置 `SKAN_PUBLIC_KEY_PATH`
- 详见 [docs/architecture.md#skan-40-处理流程](docs/architecture.md)

## 相关文档

- [docs/architecture.md](docs/architecture.md) — 详细架构、时序图与流程图
- [docs/SDK_INTEGRATION.md](docs/SDK_INTEGRATION.md) — 移动 SDK 接入指南
