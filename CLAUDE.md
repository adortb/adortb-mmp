# adortb-mmp — Claude 开发指南

> adortb 平台移动归因服务，提供 AppsFlyer / Adjust 风格的 MMP 能力。

## 快速理解

- **本项目做什么**：追踪广告点击/展示，接收 App SDK 的 install 事件，执行归因决策，发送广告主回调
- **架构位置**：平台移动链路的归因层（广告 SDK 上报 → MMP 归因 → 广告主 postback）
- **核心入口**：
  - 服务启动：`cmd/mmp/main.go`
  - 归因引擎：`internal/attribution/engine.go:Engine.Attribute`
  - HTTP 路由：`internal/api/handler.go:Handler.RegisterRoutes`

## 技术规范

- **Go 版本**: 1.25.3（路径：`~/.goenv/versions/1.25.3/bin/go`）
- **HTTP 端口**: 8094（环境变量 `MMP_PORT` 或 `PORT`）
- **持久化**: PostgreSQL (lib/pq v1.12.3)
- **热缓存**: Redis (go-redis v9.18.0)
- **监控**: Prometheus (v1.23.2)

## 目录结构

```
adortb-mmp/
├── cmd/mmp/main.go                 # 主程序：初始化组件/注册路由/优雅关闭
├── migrations/001_mmp.up.sql       # 数据库表结构
├── docs/SDK_INTEGRATION.md         # iOS/Android SDK 集成示例
└── internal/
    ├── models.go                   # 共享数据结构（Click/Install/Attribution 等）
    ├── config/config.go            # 环境变量配置加载，禁止其他包直接 os.Getenv
    ├── store/store.go              # PG + Redis 连接初始化
    ├── click/
    │   ├── tracker.go              # 点击追踪：生成 click_id，构建指纹哈希
    │   └── store.go                # Redis TTL 缓存（TTL 对齐归因窗口）+ PG 持久化
    ├── impression/
    │   └── tracker.go              # 展示追踪（view-through 归因依赖）
    ├── install/
    │   └── receiver.go             # Install 幂等接收（UUID 去重）
    ├── attribution/
    │   ├── engine.go               # 归因决策（设备 ID > 指纹 > VTA > organic）
    │   └── window.go               # 归因时间窗口常量（click 7天 / fingerprint 24h / VTA 1天）
    ├── skadnetwork/
    │   ├── postback_parser.go      # 解析 Apple SKAN v4.0 postback
    │   └── signer.go               # ECDSA 签名验证（占位，待生产实现）
    ├── postback/
    │   └── sender.go               # 广告主回调（宏替换 + 异步 HTTP 发送）
    ├── api/
    │   └── handler.go              # HTTP Handler（所有路由，不含业务逻辑）
    └── metrics/
        └── metrics.go              # Prometheus 指标定义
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

## 核心概念

### 归因算法（优先级从高到低）

1. **设备 ID 精确匹配**（IDFA/GAID + 7 天 click 窗口）→ CTA（高置信度）
2. **指纹匹配**（IP + UA + OS + Model SHA256 + 24h click 窗口）→ CTA（低置信度）
3. **View-through**（设备 ID + 1 天 impression 窗口）→ VTA
4. **Organic**（无任何命中）

详细时序图见 [docs/architecture.md](docs/architecture.md)。

### Postback 宏替换

广告主回调 URL 模板中支持以下 8 个宏，发送时自动替换：

```
{device_id}  {campaign_id}  {click_id}   {install_id}
{click_time} {install_time} {attribution_type}  {app_id}
```

### 关键类型（internal/models.go）

| 类型 | 说明 |
|------|------|
| `Click` | 点击记录（click_id, campaign_id, device_id, fingerprint_hash） |
| `Install` | 安装事件（install_id, app_id, device_id, install_time） |
| `Attribution` | 归因结果（install_id, click_id/impression_id, attribution_type） |
| `AttributionType` | 枚举：CTA / VTA / organic |
| `PostbackConfig` | 广告主回调配置（url, method, template） |

## 开发约定

### 错误处理

- 所有 error 必须向上传递，不得在中间层 `log + return nil`
- HTTP handler 层统一格式化错误响应，禁止泄露内部堆栈
- DB/Redis 错误必须记录操作名 + 关键参数上下文

### 并发与性能

- Click 数据优先读写 Redis（TTL 与归因窗口对齐），持久化异步写 PostgreSQL
- attribution/engine.go 按优先级短路，首次命中立即返回，避免多余查询
- postback/sender.go 使用 goroutine 异步发送，不阻塞 install 响应链路
- /v1/click 和 /v1/impression 热路径，禁止同步 DB 写

### 幂等性

- install/receiver.go 以 (device_id, app_id, install_time 时间窗口) 为幂等键
- install_id 由 google/uuid v4 生成

### 归因窗口与 Redis TTL 一致性

修改 `attribution/window.go` 常量时，必须同步更新 `click/store.go` 的 Redis TTL 设置：

| 常量 | 值 | Redis TTL |
|------|----|-----------|
| ClickWindowDevice | 7d | 7d + buffer |
| ClickWindowFingerprint | 24h | 24h + buffer |
| ImpressionWindowVTA | 1d | 1d + buffer |

### 降级策略

- DB/Redis 不可用时服务降级启动而非退出，记录 warn 日志
- 降级期间归因结果回退为 Organic

### SKAN 签名验证

`skadnetwork/signer.go` 为占位实现。生产上线前必须：
1. 配置 `SKAN_PUBLIC_KEY_PATH` 指向 Apple 公钥 PEM 文件
2. 实现 ECDSA P-256 签名校验
3. 验签失败返回 400 并记录 metrics

## 单元测试要求

- 每个 `internal/` 包必须有对应 `_test.go`，覆盖率 ≥ 80%
- attribution/engine.go 需覆盖全部 4 种归因路径
- postback/sender.go 宏替换用表驱动测试覆盖所有 8 个宏
- Redis/DB 依赖使用 interface + mock 注入，不依赖真实外部服务

```bash
# 运行所有测试（含竞态检测）
go test ./... -short -race
```

## 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `MMP_PORT` | `8094` | HTTP 监听端口 |
| `MMP_DATABASE_DSN` | `postgres://postgres:postgres@localhost:5432/adortb?sslmode=disable` | PG 连接串 |
| `MMP_REDIS_ADDR` | `localhost:6379` | Redis 地址 |
| `MMP_REDIS_DB` | `0` | Redis 数据库编号 |
| `MMP_POSTBACK_TIMEOUT` | `5s` | Postback HTTP 请求超时 |
| `MMP_SKAN_NETWORK_ID` | — | Apple SKAN 网络 ID（可选）|
| `SKAN_PUBLIC_KEY_PATH` | — | SKAN 签名公钥 PEM 路径（空=宽松验证）|

## 本地启动

```bash
export PATH="$HOME/.goenv/versions/1.25.3/bin:$PATH"

# 依赖服务
docker run -d --name pg -e POSTGRES_DB=adortb -e POSTGRES_PASSWORD=postgres -p 5432:5432 postgres:15
docker run -d --name redis -p 6379:6379 redis:7

# 迁移
psql "$MMP_DATABASE_DSN" -f migrations/001_mmp.up.sql

# 启动
go run ./cmd/mmp

# 验证
curl http://localhost:8094/health
```

## 与其他服务的接口契约

| 方向 | 接口 | 备注 |
|------|------|------|
| 上游 → MMP | POST /v1/install | 移动 SDK 发送，需幂等处理 |
| MMP → 下游 | Kafka: adortb.mmp.installs | CDPConsumer 订阅 |
| MMP → 下游 | Kafka: 归因事件 | Billing 订阅 |
| MMP → 广告主 | HTTP Postback | 异步，超时 MMP_POSTBACK_TIMEOUT |

修改 Kafka 事件结构前，必须与 CDPConsumer / Billing 团队协商兼容性。

## 数据库变更规范

1. 在 `migrations/` 新建编号文件（如 `002_xxx.up.sql`）
2. 同步更新 `internal/models.go` 对应结构体
3. 同步更新 `internal/store/store.go` 查询函数
