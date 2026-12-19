# T18-00　Kong OSS 3.9.5 外掛基線

共 45 種，handler 版本均為 3.9.5。**全部預設拒絕讀寫**。[Go 清單](../../backend/gateway/plugin_catalog.go) 只描述 schema。查到名稱與版本不代表環境已載入，也不授予任何操作。未知、缺漏、版本不符或額外外掛（含 `king-demo`）均不計入基線，不套用近似名稱或回退至 Global。

## 判讀方式

- 依 [Kong 3.9.5 原始碼](https://github.com/Kong/kong/tree/3.9.5/kong) 的 `constants.lua` 取 bundled 名稱，循 handler 至 `meta.lua` 核對版本。AI 外掛另查 `llm/plugin/base.lua`。
- 以 `db/schema/entities/plugins.lua` 的可空外鍵為基礎，逐一扣除 `plugins/<name>/schema.lua` 的 `no_service`、`no_route`、`no_consumer`。前後置函式共用 `plugins/pre-function/_schema.lua`。
- G、S、R、C 分別代表 Global、Service、Route、Consumer 單一範圍。G 表示無父項。未驗證複合範圍、協定、環境模式或執行行為。風險與依賴列出後續驗證重點，依實際設定適用。
- [T18-01](replacement-tasks.md) 須另核對載入狀態、版本、schema、欄位、操作、回退與授權，依 [B18-01](replacement-acceptance.md) 逐類留證。缺相依服務標受阻，缺少與新增類型分列。沿用 [B18 契約](../api/replacement.md)，本批不變更既有權限。

## 預設拒絕清單

| 精確名稱 | Schema 範圍 | 風險 | 依賴與驗證條件 |
| --- | --- | --- | --- |
| `acl` | GSR | 授權繞過 | 身分驗證、Consumer ACL 群組 |
| `acme` | G | 私鑰與憑證更新 | ACME CA、網域驗證與儲存後端 |
| `ai-prompt-decorator` | GSRC | 提示詞注入 | 相容的 LLM 請求格式 |
| `ai-prompt-guard` | GSRC | 誤擋或漏擋提示詞 | 提示詞格式與正規表示式 |
| `ai-prompt-template` | GSRC | 模板變數洩漏 | 模板與請求參數 |
| `ai-proxy` | GSRC | 金鑰與提示詞外送 | 模型端點與供應商驗證 |
| `ai-request-transformer` | GSR | 請求內容外送與改寫 | 模型端點與供應商驗證 |
| `ai-response-transformer` | GSRC | 回應內容外送與改寫 | 模型端點與供應商驗證 |
| `aws-lambda` | GSRC | 雲端憑證與函式執行 | AWS IAM、區域與 Lambda 函式 |
| `azure-functions` | GSRC | 函式金鑰與遠端執行 | Azure Functions 端點與驗證 |
| `basic-auth` | GSR | 帳密外洩 | Consumer 帳密與 TLS |
| `bot-detection` | GSR | 偽造 User-Agent 或誤擋 | User-Agent 規則 |
| `correlation-id` | GSRC | 識別碼偽造或跨系統追蹤 | 上下游標頭約定 |
| `cors` | GSR | 跨來源資料外洩 | 瀏覽器預檢與來源政策 |
| `datadog` | GSRC | 指標與標籤外送 | DogStatsD 接收端 |
| `file-log` | GSRC | 自訂 Lua、敏感紀錄與磁碟耗盡 | 可寫路徑與輪替 |
| `grpc-gateway` | GSRC | 本機檔案讀取與轉碼錯誤 | proto 檔與 gRPC 上游 |
| `grpc-web` | GSRC | 跨來源存取與轉碼錯誤 | gRPC 上游，轉碼時需 proto |
| `hmac-auth` | GSR | 簽章密鑰與重放 | Consumer 憑證與時鐘同步 |
| `http-log` | GSRC | 自訂 Lua、驗證資訊與紀錄外送 | HTTP 接收端與網路政策 |
| `ip-restriction` | GSRC | 來源偽造或誤擋 | 可信代理與實際來源 IP |
| `jwt` | GSR | 金鑰與權杖驗證錯誤 | Consumer JWT 憑證與簽章演算法 |
| `key-auth` | GSR | API 金鑰外洩 | Consumer 金鑰與傳輸保護 |
| `ldap-auth` | GSR | 目錄帳密外洩 | LDAP 目錄與 TLS |
| `loggly` | GSRC | 自訂 Lua、權杖與紀錄外送 | Loggly 接收端與權杖 |
| `oauth2` | GSR | 用戶端密鑰與權杖發放 | 傳統資料庫模式、OAuth 應用與 HTTPS |
| `opentelemetry` | GSRC | 追蹤內容與驗證標頭外送 | OTLP 接收端與追蹤設定 |
| `post-function` | GSR | 任意 Lua 程式碼執行 | 非受信任程式碼政策與執行階段 |
| `pre-function` | GSR | 任意 Lua 程式碼執行 | 非受信任程式碼政策與執行階段 |
| `prometheus` | GSRC | 指標曝露與高基數 | 指標端點與抓取權限 |
| `proxy-cache` | GSRC | 跨使用者快取洩漏 | 共享記憶體與快取鍵 |
| `rate-limiting` | GSRC | 誤限流與 Redis 憑證外洩 | 依政策使用本機計數、資料庫或 Redis |
| `redirect` | GSRC | 開放重新導向 | 目標網址與路徑規則 |
| `request-size-limiting` | GSRC | 誤擋或資源耗盡 | 請求大小與長度標頭政策 |
| `request-termination` | GSRC | 中斷流量或回傳敏感內容 | 狀態碼與回應內容 |
| `request-transformer` | GSRC | 覆寫驗證標頭與請求內容 | 請求格式與轉換順序 |
| `response-ratelimiting` | GSRC | 配額誤算與 Redis 憑證外洩 | 上游配額標頭與計數後端 |
| `response-transformer` | GSRC | 回應內容與標頭洩漏 | 回應格式與轉換順序 |
| `session` | GSR | 工作階段密鑰與 Cookie 洩漏 | 驗證外掛與工作階段儲存策略 |
| `standard-webhooks` | GSR | 簽章密鑰與重放 | Webhook 發送端與時鐘同步 |
| `statsd` | GSRC | 指標外送與高基數 | StatsD 接收端 |
| `syslog` | GSRC | 自訂 Lua 與敏感紀錄 | 本機 syslog |
| `tcp-log` | GSRC | 自訂 Lua 與紀錄外送 | TCP 接收端 |
| `udp-log` | GSRC | 自訂 Lua、紀錄外送與遺失 | UDP 接收端 |
| `zipkin` | GSRC | 追蹤資料外送 | Zipkin 接收端與取樣設定 |
