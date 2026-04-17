# adortb-mmp

> adortb 平台移动归因服务，提供 AppsFlyer / Adjust 风格的 MMP 能力。

## 快速理解

- **本项目做什么**：追踪广告点击/展示，接收 App SDK 的 install 事件，执行归因决策，发送广告主回调
- **架构位置**：平台移动链路的归因层（广告 SDK 上报 → MMP 归因 → 广告主 postback）
- **核心入口**：
  - 服务启动：`cmd/mmp/main.go`
  - 归因引擎：`internal/attribution/engine.go:Engine.Attribute`
  - HTTP 路由：`internal/api/handler.go:Handler.RegisterRoutes`

## 目录结构

```
adortb-mmp/
├── cmd/mmp/main.go                 # 主程序：初始化组件/注册路由/优雅关闭
├── migrations/001_mmp.up.sql       # 数据库表结构
├── docs/SDK_INTEGRATION.md         # iOS/Android SDK 集成示例
└── internal/
    ├── models.go                   # 共享数据结构（Click/Install/Attribution 等）
    ├── config/config.go            # 环境变量配置加载
    ├── store/store.go              # PG + Redis 连接初始化
    ├── click/
    │   ├── tracker.go              # 点击追踪：生成 click_id，构建指纹哈希
    │   └── store.go                # Redis 30min 缓存 + PG 归档
    ├── impression/
    │   └── tracker.go              # 展示追踪（view-through 归因依赖）
    ├── install/
    │   └── receiver.go             # install 事件接收与持久化
    ├── attribution/
    │   ├── engine.go               # 归因决策（设备ID > 指纹 > view > organic）
    │   └── window.go               # 归因时间窗口（click 7天 / view 1天）
    ├── skadnetwork/
    │   ├── postback_parser.go      # 解析 Apple SKAN v4 postback
    │   └── signer.go               # 签名验证（占位，待生产实现）
    ├── postback/
    │   └── sender.go               # 广告主回调（宏替换 + HTTP 发送）
    ├── api/
    │   └── handler.go              # HTTP Handler（所有路由）
    └── metrics/
        └── metrics.go              # Prometheus 指标
```

## 核心概念

### 归因算法（优先级从高到低）

1. **设备 ID 精确匹配**（IDFA/GAID + 7天 click 窗口）
2. **指纹匹配**（ip+ua+os+model + 24h click 窗口，置信度低）
3. **View-through**（设备 ID + 1天 impression 窗口）
4. **Organic**（无命中）

### API 端口

- 业务 API：`:8094`（可通过 `PORT` 或 `MMP_PORT` 覆盖）
- Metrics：`/metrics`（同端口）

### 关键类型

| 类型 | 位置 | 说明 |
|------|------|------|
| `Click` | `internal/models.go` | 点击记录 |
| `Install` | `internal/models.go` | 安装事件 |
| `Attribution` | `internal/models.go` | 归因结果 |
| `AttributionType` | `internal/models.go` | click/view/organic |
| `PostbackConfig` | `internal/models.go` | 广告主回调配置 |

## 开发指南

### Go 版本

```bash
export PATH="$HOME/.goenv/versions/1.25.3/bin:$PATH"
```

### 运行测试

```bash
cd adortb-mmp
go test ./... -short -race
```

### 本地运行（无外部依赖）

```bash
# DB/Redis 不可用时服务降级启动，不退出
go run cmd/mmp/main.go
```

### 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `MMP_PORT` | `8094` | HTTP 监听端口 |
| `MMP_DATABASE_DSN` | `postgres://...` | PG 连接串 |
| `MMP_REDIS_ADDR` | `localhost:6379` | Redis 地址 |
| `SKAN_PUBLIC_KEY_PATH` | 空 | Apple SKAN 公钥路径（空=宽松验证）|
| `LOG_LEVEL` | `info` | 日志级别（debug/info）|

## 代码约定

- `internal/` 包严格分层：api（HTTP）/ attribution（业务）/ click,impression,install（基础设施）
- 指纹哈希使用 `click.BuildFingerprintHash(ip, ua, os, model)` 统一生成（两包共享）
- Postback 回调必须异步发送（`go sender.send(...)`），不阻塞响应路径
- DB/Redis 不可用时服务降级而非退出（warn 级别日志）
- SKAN 签名当前为占位实现，生产需补充 ECDSA P-256 验证
