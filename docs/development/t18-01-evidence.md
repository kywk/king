# T18-01 外掛驗證紀錄

2026-12-20 在獨立 PostgreSQL 與 Kong OSS 3.9.5 上驗證。45 種基線皆載入，無缺項。額外載入的 king-demo 1.0.0 不計分。

## S07–S10 驗證範圍

- 每列取自根資訊與 GET `/schemas/plugins/{name}`。核對版本、非空 fields 與各外鍵的 eq 限制。摘要為首次讀取的完整 schema 依物件鍵排序、緊密 JSON 編碼後的 SHA-256 前 12 碼，陣列保持原序。後端以完整摘要檢查首批三種，僅正規化 Kong 驗證後補上的 protocols.elements.required=true 和 len_min=1。
- G、S、R、C 分別代表 Global、Service、Route、Consumer，單次只選一個。表中範圍是 schema 支援值。只有「首批」完成本次寫入測試。唯讀限實體摘要與已登錄的安全欄位，實際操作仍查 King capabilities。既有類型維持原授權，認證和 ACL 見下方整合紀錄。
- 首批每一範圍都經 King Write 正式環境預覽、建立、重讀、停用、啟用、部分修改、重讀、刪除並確認清單清空，共 11 組。使用測試授權與記憶體預覽儲存，未測正式登入或稽核資料庫。另逐類以 PATCH 從 G 移到 S、R 再回 G，重讀確認 ID 不變。Consumer 僅支援獨立範圍，拒絕遷移。
- Chrome、WebKit 開啟外掛清單和三張官方表單。Chrome 另以預設值送出 schema 驗證及預覽，確認後各回 201。使用 Node 22.23.1、pnpm 9.9.0 與本機瀏覽器快取。
- Route 行為以 5 bytes POST、User-Agent testbot 測試。特意使用未監聽的隔離上游，未攔截時回 502。各類停用後恢復基準，啟用後重現效果。未驗證正常上游內容或 Consumer 身分流量。
- 查重使用三個全域外掛加 105 個 Service 實例。首頁 100 筆，針對第二頁同名同 Service 建立預覽回 409。循環 offset、不同範圍、無效關聯與版本拒絕測試可在 backend 執行 `env -u GOROOT go test ./gateway -run 'TestPluginAbsent|TestPluginRelease'`。

## 逐類證據

| 外掛 | 版本 | 範圍 | schema 摘要 | 操作或受阻原因 |
| --- | --- | --- | --- | --- |
| acl | 3.9.5 | GSR | `0a36e85f56a8` | T14-02 外掛 GSR，Consumer 子資源 acls |
| acme | 3.9.5 | G | `bb5186eed30e` | 唯讀。待驗ACME CA、網域驗證與儲存後端，風險為私鑰與憑證更新 |
| ai-prompt-decorator | 3.9.5 | GSRC | `be4b2774169d` | 唯讀。待驗相容的 LLM 請求格式，風險為提示詞注入 |
| ai-prompt-guard | 3.9.5 | GSRC | `fc0cbe6527cb` | 唯讀。待驗提示詞格式與正規表示式，風險為誤擋或漏擋提示詞 |
| ai-prompt-template | 3.9.5 | GSRC | `178c279a69dd` | 唯讀。待驗模板與請求參數，風險為模板變數洩漏 |
| ai-proxy | 3.9.5 | GSRC | `dfa2da8811b3` | 唯讀。待驗模型端點與供應商驗證，風險為金鑰與提示詞外送 |
| ai-request-transformer | 3.9.5 | GSR | `d44c1a092e0f` | 唯讀。待驗模型端點與供應商驗證，風險為請求內容外送與改寫 |
| ai-response-transformer | 3.9.5 | GSRC | `a55ca9fde498` | 唯讀。待驗模型端點與供應商驗證，風險為回應內容外送與改寫 |
| aws-lambda | 3.9.5 | GSRC | `5211491d91ef` | 唯讀。待驗AWS IAM、區域與 Lambda 函式，風險為雲端憑證與函式執行 |
| azure-functions | 3.9.5 | GSRC | `cd0db21e18ff` | 唯讀。待驗Azure Functions 端點與驗證，風險為函式金鑰與遠端執行 |
| basic-auth | 3.9.5 | GSR | `d612c35a837c` | T14-02 外掛 GSR，Consumer 子資源 basic-auth |
| bot-detection | 3.9.5 | GSR | `4b77f4c500a5` | 首批 GSR。allow、deny 限字面值。deny 依序寫入 Example、testbot 回 403，改為 Other、Example 後回 502，重讀順序一致 |
| correlation-id | 3.9.5 | GSRC | `58fcd5bdf39d` | 首批 GSRC。header_name 設 X-Correlation-ID、generator 設 uuid、echo_downstream 開啟時收到標頭，關閉後消失 |
| cors | 3.9.5 | GSR | `45136730668e` | 既有 GSR，未重驗跨來源政策 |
| datadog | 3.9.5 | GSRC | `f2b56dd38e01` | 唯讀。待驗DogStatsD 接收端，風險為指標與標籤外送 |
| file-log | 3.9.5 | GSRC | `7b20cdeb8010` | 唯讀。待驗可寫路徑與輪替，風險為自訂 Lua、敏感紀錄與磁碟耗盡 |
| grpc-gateway | 3.9.5 | GSRC | `bc82e17d72a7` | 唯讀。待驗proto 檔與 gRPC 上游，風險為本機檔案讀取與轉碼錯誤 |
| grpc-web | 3.9.5 | GSRC | `780343f07fed` | 唯讀。待驗gRPC 上游，轉碼時需 proto，風險為跨來源存取與轉碼錯誤 |
| hmac-auth | 3.9.5 | GSR | `a053697a6529` | T14-02 外掛 GSR，Consumer 子資源 hmac-auth |
| http-log | 3.9.5 | GSRC | `620da66116c2` | 唯讀。待驗HTTP 接收端與網路政策，風險為自訂 Lua、驗證資訊與紀錄外送 |
| ip-restriction | 3.9.5 | GSRC | `b70c01064b18` | 唯讀。待驗可信代理與實際來源 IP，風險為來源偽造或誤擋 |
| jwt | 3.9.5 | GSR | `c1763398a353` | T14-02 外掛 GSR，Consumer 子資源 jwt |
| key-auth | 3.9.5 | GSR | `50e260fcf677` | T14-02 外掛 GSR，Consumer 子資源 key-auth |
| ldap-auth | 3.9.5 | GSR | `3515aadc4715` | 唯讀。LDAP 不屬於 T14-02，待驗目錄與 TLS |
| loggly | 3.9.5 | GSRC | `fb0dd0880102` | 唯讀。待驗Loggly 接收端與權杖，風險為自訂 Lua、權杖與紀錄外送 |
| oauth2 | 3.9.5 | GSR | `e873db736559` | T14-02 外掛 GSR，Consumer 子資源 oauth2 |
| opentelemetry | 3.9.5 | GSRC | `4aa03e598b38` | 唯讀。待驗OTLP 接收端與追蹤設定，風險為追蹤內容與驗證標頭外送 |
| post-function | 3.9.5 | GSR | `965e38421523` | 唯讀。待驗非受信任程式碼政策與執行階段，風險為任意 Lua 程式碼執行 |
| pre-function | 3.9.5 | GSR | `965e38421523` | 唯讀。待驗非受信任程式碼政策與執行階段，風險為任意 Lua 程式碼執行 |
| prometheus | 3.9.5 | GSRC | `8c6bf30d28cc` | 唯讀。待驗指標端點與抓取權限，風險為指標曝露與高基數 |
| proxy-cache | 3.9.5 | GSRC | `d439c3804ea7` | 唯讀。待驗共享記憶體與快取鍵，風險為跨使用者快取洩漏 |
| rate-limiting | 3.9.5 | GSRC | `a7b2ccde5ae4` | 既有 GSRC，維持 local／cluster 限制，Redis 未開放 |
| redirect | 3.9.5 | GSRC | `8e06746dc607` | 唯讀。待驗目標網址與路徑規則，風險為開放重新導向 |
| request-size-limiting | 3.9.5 | GSRC | `56045d8fcbb1` | 首批 GSRC。size_unit 為 bytes、require_content_length 為 false，allowed_payload_size 從 3 改為 10 後由 413 轉回 502 |
| request-termination | 3.9.5 | GSRC | `9fc72eb56322` | 唯讀。待驗狀態碼與回應內容，風險為中斷流量或回傳敏感內容 |
| request-transformer | 3.9.5 | GSRC | `15985c03dedc` | 唯讀。待驗請求格式與轉換順序，風險為覆寫驗證標頭與請求內容 |
| response-ratelimiting | 3.9.5 | GSRC | `59ea1de0696c` | 唯讀。待驗上游配額標頭與計數後端，風險為配額誤算與 Redis 憑證外洩 |
| response-transformer | 3.9.5 | GSRC | `e93328aedd2d` | 唯讀。待驗回應格式與轉換順序，風險為回應內容與標頭洩漏 |
| session | 3.9.5 | GSR | `c1169c1da3cb` | 唯讀。待驗驗證外掛與工作階段儲存策略，風險為工作階段密鑰與 Cookie 洩漏 |
| standard-webhooks | 3.9.5 | GSR | `dcf3bbc5807e` | 唯讀。待驗Webhook 發送端與時鐘同步，風險為簽章密鑰與重放 |
| statsd | 3.9.5 | GSRC | `84baab960f79` | 唯讀。待驗StatsD 接收端，風險為指標外送與高基數 |
| syslog | 3.9.5 | GSRC | `0e8b79376f5f` | 唯讀。待驗本機 syslog，風險為自訂 Lua 與敏感紀錄 |
| tcp-log | 3.9.5 | GSRC | `d808e844e41f` | 唯讀。待驗TCP 接收端，風險為自訂 Lua 與紀錄外送 |
| udp-log | 3.9.5 | GSRC | `2f1cd9c9718f` | 唯讀。待驗UDP 接收端，風險為自訂 Lua、紀錄外送與遺失 |
| zipkin | 3.9.5 | GSRC | `178c71efa626` | 唯讀。待驗Zipkin 接收端與取樣設定，風險為追蹤資料外送 |

## T14-02 整合紀錄

依 [B14-02 驗收案例](replacement-acceptance.md)，五種認證及 ACL 共六項。外掛的新增、修改、刪除依 plugins 權限限於 G、S、R。Consumer 下的憑證及 ACL 成員另依 consumers 權限操作，僅限該 Consumer。兩種寫入都須載入外掛並取得 schema。有版本資訊時須符合 3.9.5，保留舊式布林及名稱清單的相容性。

在 backend 執行 `env -u GOROOT go test ./gateway -run 'Test(CapabilitiesIntersect|PluginAbsent|PluginRelease|PluginCreate|ConsumerAuth|OAuthProvision|ConsumerIdentity)'`，以本機模擬回應核對能力、範圍、版本拒絕、去敏及跨頁查重。這批未重驗 Proxy 的有效、無效、撤銷與 ACL 成員差異。

## 回退

首批三種可各自從 `backend/gateway/plugin_release.go` 的 pluginReleases 移除並重新部署。既有實例仍留在 Kong。若要復原流量，先以原 ID 預覽停用、還原原範圍與設定或刪除本次新增實例，再撤下該類寫入。其餘唯讀類型無寫入需回退。
