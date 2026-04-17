# adortb-mmp SDK 集成指南

## 概述

adortb-mmp 是一个 MMP（Mobile Measurement Partner）服务，提供移动广告归因能力，兼容 AppsFlyer / Adjust 风格的回调接口。

## iOS 集成（Swift）

### 1. 追踪安装事件

```swift
import Foundation

/// Adortb MMP iOS SDK 示例（非正式 SDK，仅演示 API 调用方式）
class AdortbMMP {

    static let baseURL = "https://mmp.adortb.com"

    /// 追踪 App 安装
    /// - Parameters:
    ///   - appID: App Bundle ID（如 "com.example.myapp"）
    ///   - deviceID: IDFA（需请求 ATT 权限后获取）
    ///   - skanToken: SKAdNetwork attribution token（iOS 14.5+）
    static func trackInstall(appID: String, deviceID: String?, skanToken: String? = nil) {
        var payload: [String: Any] = [
            "app_id": appID,
            "first_open": true,
            "install_time": ISO8601DateFormatter().string(from: Date())
        ]

        if let deviceID = deviceID {
            payload["device_id"] = deviceID
        }

        guard let url = URL(string: "\(baseURL)/v1/install"),
              let body = try? JSONSerialization.data(withJSONObject: payload) else { return }

        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.httpBody = body
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")

        URLSession.shared.dataTask(with: request) { data, response, error in
            if let error = error {
                print("[AdortbMMP] install track failed: \(error)")
                return
            }
            if let data = data,
               let result = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                print("[AdortbMMP] attributed: \(result)")
            }
        }.resume()
    }

    /// 追踪广告点击（通常由服务端点击链接触发，客户端无需调用）
    /// click URL 格式：https://mmp.adortb.com/v1/click?campaign_id=X&device_id=Y&deep_link=Z
    static func buildClickURL(campaignID: Int64, deviceID: String?, deepLink: String) -> URL? {
        var components = URLComponents(string: "\(baseURL)/v1/click")
        components?.queryItems = [
            URLQueryItem(name: "campaign_id", value: "\(campaignID)"),
            URLQueryItem(name: "deep_link", value: deepLink),
            URLQueryItem(name: "os", value: "iOS"),
            URLQueryItem(name: "device_model", value: deviceModel())
        ]
        if let deviceID = deviceID {
            components?.queryItems?.append(URLQueryItem(name: "device_id", value: deviceID))
        }
        return components?.url
    }

    private static func deviceModel() -> String {
        var systemInfo = utsname()
        uname(&systemInfo)
        return withUnsafePointer(to: &systemInfo.machine) {
            $0.withMemoryRebound(to: CChar.self, capacity: 1) { String(cString: $0) }
        }
    }
}
```

### 2. SKAdNetwork 集成（iOS 14.5+）

```swift
import StoreKit

// 在 App 启动时注册 SKAdNetwork
func registerSKAdNetwork() {
    SKAdNetwork.registerAppForAdNetworkAttribution()
}

// 更新 conversion value（0-63）
func updateConversionValue(_ value: Int) {
    if #available(iOS 14.0, *) {
        SKAdNetwork.updateConversionValue(value)
    }
}
```

### 3. IDFA 获取（iOS 14.5+，需 ATT 权限）

```swift
import AppTrackingTransparency
import AdSupport

func requestIDFA(completion: @escaping (String?) -> Void) {
    ATTrackingManager.requestTrackingAuthorization { status in
        switch status {
        case .authorized:
            let idfa = ASIdentifierManager.shared().advertisingIdentifier.uuidString
            completion(idfa)
        default:
            completion(nil) // 用户拒绝或未知，使用指纹匹配
        }
    }
}
```

---

## Android 集成（Kotlin）

```kotlin
import android.content.Context
import android.provider.Settings
import kotlinx.coroutines.*
import okhttp3.*
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.io.IOException

object AdortbMMP {

    private const val BASE_URL = "https://mmp.adortb.com"
    private val client = OkHttpClient()
    private val JSON = "application/json".toMediaType()

    /**
     * 追踪 App 安装
     * @param context Application context
     * @param appID App 包名（如 "com.example.myapp"）
     * @param gaid Google Advertising ID（用户未限制追踪时可获取）
     */
    fun trackInstall(context: Context, appID: String, gaid: String? = null) {
        val payload = JSONObject().apply {
            put("app_id", appID)
            put("first_open", true)
            put("install_time", java.time.Instant.now().toString())
            gaid?.let { put("device_id", it) }
        }

        val request = Request.Builder()
            .url("$BASE_URL/v1/install")
            .post(payload.toString().toRequestBody(JSON))
            .build()

        client.newCall(request).enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) {
                // 记录日志，不影响 App 启动
            }
            override fun onResponse(call: Call, response: Response) {
                response.use { /* 处理归因结果 */ }
            }
        })
    }

    /**
     * 获取 GAID（需在非主线程调用）
     */
    suspend fun getGAID(context: Context): String? = withContext(Dispatchers.IO) {
        try {
            val adInfo = com.google.android.gms.ads.identifier.AdvertisingIdClient
                .getAdvertisingIdInfo(context)
            if (!adInfo.isLimitAdTrackingEnabled) adInfo.id else null
        } catch (e: Exception) {
            null
        }
    }
}
```

---

## API 参考

### 点击追踪

```
GET /v1/click?campaign_id=123&device_id=IDFA&deep_link=myapp://home&os=iOS&device_model=iPhone14
```

服务端返回 302 重定向到 `deep_link`，同时记录点击。

### 展示追踪

```
POST /v1/impression
Content-Type: application/json

{
  "campaign_id": 123,
  "creative_id": 456,
  "device_id": "IDFA_HASHED",
  "os": "iOS",
  "device_model": "iPhone14"
}
```

### 安装事件

```
POST /v1/install
Content-Type: application/json

{
  "app_id": "com.example.app",
  "device_id": "IDFA_HASHED",
  "install_time": "2026-04-18T10:00:00Z",
  "first_open": true
}
```

响应：

```json
{
  "install_id": "uuid",
  "attribution_type": "click",
  "campaign_id": 123,
  "click_id": "click-uuid"
}
```

### SKAdNetwork Postback

```
POST /v1/skan/postback
Content-Type: application/json

{
  "version": "4.0",
  "ad-network-id": "example.skadnetwork",
  "campaign-id": 42,
  "transaction-id": "...",
  "attribution-signature": "...",
  "source-app-id": 12345,
  "app-id": 67890,
  "conversion-value": 10
}
```

### 查询归因结果

```
GET /v1/attribution/{device_id}
```

---

## 归因逻辑

| 优先级 | 匹配方式         | 窗口   |
|--------|-----------------|--------|
| 1      | 设备 ID 精确匹配 | 7 天   |
| 2      | 指纹匹配（ip+ua）| 24 小时|
| 3      | View-through    | 24 小时|
| 4      | Organic（未匹配）| -      |
