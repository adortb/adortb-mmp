# adortb-mmp 架构文档

## 目录

- [系统组件概览](#系统组件概览)
- [归因决策流程](#归因决策流程)
- [点击追踪时序图](#点击追踪时序图)
- [Install 归因时序图](#install-归因时序图)
- [SKAN 4.0 处理流程](#skan-40-处理流程)
- [Postback 宏替换流程](#postback-宏替换流程)
- [数据库 ER 图](#数据库-er-图)

---

## 系统组件概览

```
┌──────────────────────────────────────────────────────────────┐
│                    移动 SDK (iOS / Android)                   │
│          click / impression / install / event 事件上报        │
└───────────┬──────────────┬─────────────────┬─────────────────┘
            │ GET /v1/click│ POST /v1/install │ POST /v1/skan/postback
            ↓              ↓                  ↓
┌──────────────────────────────────────────────────────────────┐
│                    adortb-mmp  :8094                         │
│                                                              │
│  ┌─────────────┐   ┌──────────────────┐   ┌──────────────┐  │
│  │ api/handler │──►│ attribution/     │──►│ postback/    │  │
│  │  (路由层)   │   │ engine.go        │   │ sender.go    │  │
│  └─────────────┘   │ (归因决策引擎)   │   │ (异步回调)   │  │
│         │          └────────┬─────────┘   └──────┬───────┘  │
│         │                   │                    │           │
│  ┌──────┴──────┐    ┌───────┴──────────┐         │           │
│  │click/tracker│    │ click/store      │         │ HTTP      │
│  │impression/  │    │ impression/      │         ↓           │
│  │tracker      │    │ tracker          │   广告主服务器       │
│  │install/     │    └───────┬──────────┘                     │
│  │receiver     │            │                                │
│  └─────────────┘            ↓                                │
│                   ┌──────────────────┐                       │
│                   │  store/store.go  │                       │
│                   └────────┬─────────┘                       │
│                            │                                 │
│              ┌─────────────┼─────────────┐                  │
│              ↓             ↓             ↓                   │
│         ┌────────┐   ┌──────────┐  ┌──────────┐            │
│         │  PG    │   │  Redis   │  │Prometheus│            │
│         │(持久化)│   │ (热缓存) │  │ (指标)   │            │
│         └────────┘   └──────────┘  └──────────┘            │
└──────────────────────────────────────────────────────────────┘
            │
            ↓ Kafka (adortb.mmp.installs / 归因事件)
┌───────────────────────────────┐
│  CDPConsumer  │  Billing      │
└───────────────────────────────┘
```

---

## 归因决策流程

归因引擎（`internal/attribution/engine.go`）对每个 install 事件按优先级依次尝试，首次命中即短路返回。

```
Install 事件到达
      │
      ▼
┌─────────────────────────────────────────────────────────┐
│ 步骤 1：精确设备 ID 匹配 (CTA 高置信度)                  │
│                                                         │
│  条件：IDFA 或 GAID 不为空                              │
│  查询：Redis/PG 中 click_time ∈ [now-7d, now]          │
│        且 device_id = install.device_id                 │
│                                                         │
│  命中 ──────────────────────────────► AttributionType:  │
│                                        CTA (click)      │
└─────────────┬───────────────────────────────────────────┘
              │ 未命中
              ▼
┌─────────────────────────────────────────────────────────┐
│ 步骤 2：指纹匹配 (CTA 低置信度)                          │
│                                                         │
│  条件：IP + User-Agent + OS + DeviceModel 均有值        │
│  计算：fingerprint_hash = SHA256(ip|ua|os|model)        │
│  查询：Redis/PG 中 click_time ∈ [now-24h, now]         │
│        且 fingerprint_hash 匹配                         │
│                                                         │
│  命中 ──────────────────────────────► AttributionType:  │
│                                        CTA (fingerprint)│
└─────────────┬───────────────────────────────────────────┘
              │ 未命中
              ▼
┌─────────────────────────────────────────────────────────┐
│ 步骤 3：View-through 归因 (VTA)                          │
│                                                         │
│  条件：device_id 不为空                                 │
│  查询：PG 中 impression_time ∈ [now-1d, now]           │
│        且 device_id = install.device_id                 │
│                                                         │
│  命中 ──────────────────────────────► AttributionType:  │
│                                        VTA (impression) │
└─────────────┬───────────────────────────────────────────┘
              │ 未命中
              ▼
┌─────────────────────────────────────────────────────────┐
│ 步骤 4：Organic                                          │
│                                                         │
│  以上策略均未命中                                       │
│                                                         │
│  直接返回 ──────────────────────────► AttributionType:  │
│                                        organic          │
└─────────────────────────────────────────────────────────┘
              │
              ▼
      写入 mmp_attributions
              │
              ▼
      异步发送 Postback
```

### 时间窗口常量（attribution/window.go）

| 常量 | 值 | 策略 |
|------|----|------|
| ClickWindowDevice | 7 天 | 精确设备 ID 匹配 |
| ClickWindowFingerprint | 24 小时 | 指纹匹配 |
| ImpressionWindowVTA | 1 天 | View-through 归因 |

---

## 点击追踪时序图

```
移动 SDK                MMP /v1/click            Redis            PostgreSQL
    │                        │                      │                  │
    │  GET /v1/click         │                      │                  │
    │  ?device_id=...        │                      │                  │
    │  &campaign_id=...      │                      │                  │
    │  &deep_link=...        │                      │                  │
    │ ──────────────────────►│                      │                  │
    │                        │                      │                  │
    │                        │ 生成 click_id (UUID) │                  │
    │                        │ 计算 fingerprint_hash│                  │
    │                        │ (SHA256 IP+UA+OS+    │                  │
    │                        │  Model)              │                  │
    │                        │                      │                  │
    │                        │ SET click:{click_id} │                  │
    │                        │ TTL=7d+buffer        │                  │
    │                        │ ─────────────────────►                  │
    │                        │                      │                  │
    │                        │ SET fp:{hash}        │                  │
    │                        │ TTL=24h+buffer       │                  │
    │                        │ ─────────────────────►                  │
    │                        │                      │                  │
    │                        │ (async) INSERT INTO  │                  │
    │                        │ mmp_clicks           │                  │
    │                        │ ──────────────────────────────────────►│
    │                        │                      │                  │
    │  HTTP 302              │                      │                  │
    │  Location: {deep_link} │                      │                  │
    │ ◄──────────────────────│                      │                  │
    │                        │                      │                  │
    │  (浏览器/App 跟随重定向)│                      │                  │
    │  ──────────────────────►  App Store / 落地页  │                  │
```

---

## Install 归因时序图

```
移动 SDK          MMP /v1/install       Redis/PG        广告主服务器
    │                    │                  │                 │
    │  POST /v1/install  │                  │                 │
    │  {device_id,       │                  │                 │
    │   app_id,          │                  │                 │
    │   ip, ua, ...}     │                  │                 │
    │ ───────────────────►                  │                 │
    │                    │                  │                 │
    │                    │ 幂等检查          │                 │
    │                    │ (device_id +     │                 │
    │                    │  app_id + 时间窗)│                 │
    │                    │ ─────────────────►                 │
    │                    │                  │                 │
    │                    │ [如已存在] 返回   │                 │
    │                    │ 已有归因结果      │                 │
    │                    │ ◄─────────────── │                 │
    │                    │                  │                 │
    │                    │ [新 install]      │                 │
    │                    │ 归因决策引擎      │                 │
    │                    │ (4 步优先级查询)  │                 │
    │                    │ ─────────────────►                 │
    │                    │ ◄─────────────── │                 │
    │                    │                  │                 │
    │                    │ INSERT mmp_installs               │
    │                    │ INSERT mmp_attributions           │
    │                    │ ─────────────────►                 │
    │                    │                  │                 │
    │  200 OK            │                  │                 │
    │  {install_id,      │                  │                 │
    │   attribution_type}│                  │                 │
    │ ◄───────────────── │                  │                 │
    │                    │                  │                 │
    │                    │ (goroutine)       │                 │
    │                    │ Postback 宏替换  │                 │
    │                    │ HTTP POST/GET    │                 │
    │                    │ ──────────────────────────────────►
    │                    │                  │     200 OK      │
    │                    │                  │ ◄──────────────│
    │                    │                  │                 │
    │                    │ (Kafka)          │                 │
    │                    │ adortb.mmp.installs               │
    │                    │ ──────────────────► CDPConsumer   │
    │                    │                  │  Billing        │
```

---

## SKAN 4.0 处理流程

Apple SKAdNetwork 服务器在用户安装后，向广告网络注册的 postback URL 发送 HTTP POST。

```
Apple 服务器           MMP /v1/skan/postback          PostgreSQL
     │                         │                           │
     │  POST /v1/skan/postback │                           │
     │  Content-Type:          │                           │
     │    application/json     │                           │
     │  {                      │                           │
     │    "version": "4.0",    │                           │
     │    "ad-network-id": .., │                           │
     │    "campaign-id": ...,  │                           │
     │    "transaction-id": ..,│                           │
     │    "conversion-value":  │                           │
     │      {...},             │                           │
     │    "attribution-signature": ..                      │
     │  }                      │                           │
     │ ────────────────────────►                           │
     │                         │                           │
     │                         │ skadnetwork/              │
     │                         │ postback_parser.go        │
     │                         │ 解析字段：                 │
     │                         │  - version                │
     │                         │  - ad-network-id          │
     │                         │  - campaign-id            │
     │                         │  - transaction-id         │
     │                         │  - conversion-value       │
     │                         │  - attribution-signature  │
     │                         │                           │
     │                         │ skadnetwork/signer.go     │
     │                         │ 签名验证                  │
     │                         │ ┌─────────────────────┐  │
     │                         │ │ 生产：ECDSA P-256    │  │
     │                         │ │ 当前：占位实现       │  │
     │                         │ │ 需配置:             │  │
     │                         │ │ SKAN_PUBLIC_KEY_PATH│  │
     │                         │ └─────────────────────┘  │
     │                         │                           │
     │                         │ [验签失败] 400            │
     │ ◄────────────────────── │ record metrics            │
     │                         │                           │
     │                         │ [验签成功]                │
     │                         │ INSERT mmp_skan_postbacks │
     │                         │ ──────────────────────────►
     │                         │                           │
     │  200 OK                 │                           │
     │ ◄────────────────────── │                           │

┌─────────────────────────────────────────────────────────────┐
│ SKAN 4.0 关键字段说明                                        │
│                                                             │
│  version            SKAN 版本号（当前 "4.0"）               │
│  ad-network-id      广告网络 ID（对应 MMP_SKAN_NETWORK_ID）  │
│  campaign-id        广告活动标识                             │
│  transaction-id     Apple 生成的唯一事务 ID（去重用）        │
│  conversion-value   转化值（Fine-grained / Coarse 模式）     │
│  attribution-signature  ECDSA 签名（Apple 私钥签名）         │
└─────────────────────────────────────────────────────────────┘
```

---

## Postback 宏替换流程

广告主在 `/v1/config/postback` 配置回调 URL 模板，MMP 在归因完成后异步发送，自动替换模板中的宏占位符。

```
归因决策完成
      │
      ▼
┌─────────────────────────────────────────────────────────────┐
│                    postback/sender.go                        │
│                                                             │
│  1. 查询 mmp_postback_configs                               │
│     WHERE advertiser_id = attribution.campaign.advertiser   │
│       AND event = 'install'                                 │
│                                                             │
│  2. 宏替换（strings.Replacer）                              │
│                                                             │
│  模板示例：                                                  │
│  https://advertiser.example/cb                              │
│    ?did={device_id}                                         │
│    &cid={campaign_id}                                       │
│    &click={click_id}                                        │
│    &install={install_id}                                    │
│    &ct={click_time}                                         │
│    &it={install_time}                                       │
│    &type={attribution_type}                                 │
│    &app={app_id}                                            │
└──────────────────────┬──────────────────────────────────────┘
                       │
                       ▼
┌─────────────────────────────────────────────────────────────┐
│                    宏替换对照表                               │
│                                                             │
│  宏占位符              替换为                                │
│  ─────────────────────────────────────────────             │
│  {device_id}          设备唯一标识（IDFA / GAID）            │
│  {campaign_id}        广告活动 ID                            │
│  {click_id}           点击事件 UUID                          │
│  {install_id}         Install 事件 UUID                      │
│  {click_time}         点击时间（RFC3339 格式）                │
│  {install_time}       Install 时间（RFC3339 格式）            │
│  {attribution_type}   归因类型（CTA / VTA / organic）        │
│  {app_id}             应用 ID                                │
└──────────────────────┬──────────────────────────────────────┘
                       │
                       ▼
┌─────────────────────────────────────────────────────────────┐
│                    异步 HTTP 发送                             │
│                                                             │
│  go func() {                                                │
│      req, _ := http.NewRequest(config.Method,               │
│                                renderedURL, body)           │
│      client.Timeout = MMP_POSTBACK_TIMEOUT (默认 5s)        │
│      resp, err := client.Do(req)                            │
│      // 记录 Prometheus metrics                             │
│      // 失败时记录日志，不影响主链路                          │
│  }()                                                        │
│                                                             │
│  主链路立即返回 install 响应，不等待 postback 完成            │
└─────────────────────────────────────────────────────────────┘
```

---

## 数据库 ER 图

```
mmp_clicks
  click_id        UUID  PK
  campaign_id     TEXT
  device_id       TEXT
  fingerprint_hash TEXT
  click_time      TIMESTAMPTZ
  ip              TEXT
  user_agent      TEXT
  deep_link       TEXT

mmp_impressions
  impression_id   UUID  PK
  campaign_id     TEXT
  device_id       TEXT
  impression_time TIMESTAMPTZ

mmp_installs
  install_id      UUID  PK
  app_id          TEXT
  device_id       TEXT
  install_time    TIMESTAMPTZ
  ip              TEXT
  user_agent      TEXT

mmp_attributions
  install_id      UUID  FK → mmp_installs.install_id
  click_id        UUID  FK → mmp_clicks.click_id     (nullable)
  impression_id   UUID  FK → mmp_impressions.impression_id (nullable)
  attribution_type TEXT  (CTA/VTA/organic)
  campaign_id     TEXT
  created_at      TIMESTAMPTZ

mmp_postback_configs
  advertiser_id   TEXT
  event           TEXT
  url             TEXT
  method          TEXT  (GET/POST)
  template        TEXT
  PRIMARY KEY (advertiser_id, event)

mmp_skan_postbacks
  transaction_id  TEXT  PK
  ad_network_id   TEXT
  campaign_id     TEXT
  version         TEXT
  conversion_value JSONB
  raw_payload     JSONB
  received_at     TIMESTAMPTZ
```

---

## Prometheus 指标

| 指标名 | 类型 | 说明 |
|--------|------|------|
| mmp_clicks_total | Counter | 点击事件总数 |
| mmp_impressions_total | Counter | 展示事件总数 |
| mmp_installs_total | Counter | Install 事件总数 |
| mmp_attributions_total | Counter | 归因结果总数（按 type 分 label）|
| mmp_postback_sent_total | Counter | Postback 发送总数 |
| mmp_postback_errors_total | Counter | Postback 失败总数 |
| mmp_attribution_duration_seconds | Histogram | 归因决策耗时 |
| mmp_http_request_duration_seconds | Histogram | HTTP 请求处理耗时 |

采集端点：`GET /metrics`（Prometheus 格式）
