# OSS 操作差異（靜態盤點）

目前導覽與實測範圍見 [Wave 1](wave1.md)。下方保留各版本盤點。

## 補上五項單筆詳情後（2026-12-20，整合版本 f5c2106）

以 be0c9ca 為比較基準，基本操作由 57/62 增至 **62/62**（詳情 5 → 10），專屬操作維持 13/13，OSS 合計 **75/75 可串接**。外掛新增仍為 **11/45**。只有以下五項新增隔離實測，其他項目沿用舊盤點，未驗收全部操作或實際 Gateway。

| 清單入口 | 單筆 GET（省略環境 admin 前綴） | 詳情顯示（另含 ID 與標籤） |
| --- | --- | --- |
| TLS → Certificates | `/certificates/{id}` | 指紋、效期、DNS 名稱 |
| TLS → CA certificates | `/ca_certificates/{id}` | 指紋、效期、DNS 名稱 |
| Keys & Vaults → Keys | `/keys/{id}` | 名稱、kid、格式、私鑰存在狀態及集合 ID |
| Keys & Vaults → Key Sets | `/key-sets/{id}` | 名稱，成員仍見清單 S13 |
| Keys & Vaults → Vaults | `/vaults/{id}` | 名稱、前綴、是否屬合成環境 |

具備對應 `.get` 能力時，由 [TLS](../../src/extensions/TLS.vue) 或 [Keys & Vaults](../../src/extensions/KeyVaultManager.vue) 的 **View details** 開啟[單筆對話框](../../src/extensions/resources/ResourceDetail.vue)，逐次查詢並核對 ID。Back to list 或 Esc 回到原分頁。不提供獨立網址。拒絕時顯示固定提示，不顯示上游錯誤本文。

- [Playwright](../../src/extensions/resources/ResourceDetail.spec.ts) 在本機 Vite 搭配模擬 API，Chrome、WebKit 各通過一次。五類逐一驗證成功與 403 各發一次指定 GET、顯示新資料、返回原清單及 DOM 無合成機密或殘留資料。
- Go httptest 以模擬上游驗證 [TLS 與 CA 指紋及 PEM 去敏](../../backend/gateway/tls_test.go)、[Keys、Key Sets、Vaults 單筆投影及拒絕本文去敏](../../backend/gateway/read_test.go)，並重跑[金鑰材料測試](../../backend/gateway/key_vault_test.go)。前後端分層驗證，未連共用服務。

## 舊盤點（以下保留變更前結果）

King HEAD `be0c9ca34b2daf9b0ac5cf6207aeccc4194a19cc`。沿用 [official-coverage.md](official-coverage.md) 的 Kong Manager OSS v3.9.0.0（`3430b0b`）、Gateway OSS 3.9.5 與分母。舊值來自 2026-12-19 的 `babe377` 加當時工作區，差額只比較兩次盤點。

| 項目 | 舊值 | HEAD 可串接 | 增加 |
| --- | ---: | ---: | ---: |
| 基本操作 | 17/62 | 57/62 | 40 |
| 專屬操作 | 7/13 | 13/13 | 6 |
| OSS 操作合計 | 24/75 | **70/75（93.3%）** | 46 |
| 外掛類型（另計新增） | 2/45 | **11/45（24.4%）** | 9 |

**此版當時仍缺 5 項獨立詳情，34 類外掛沒有寫入規則。** 本次 75 項與 45 類均未實測。未確認現場載入清單、套件實際送出的預設值、上游接受與重讀、流量效果或瀏覽器行為。不能據此判定 [B11–B18 驗收](replacement-acceptance.md)通過。

## 計分條件

- 每項至少有一種合法情境能從 UI 送出符合 BFF 的請求才計 1。假設已授權 Administrator、環境與資源開寫、PostgreSQL、role 為 traditional 或省略，所需 schema 可取得。TLS、金鑰與 Vault 須明列於 `KING_WRITE_RESOURCES`。部署預設唯讀。
- 依 [router](../../src/router.ts) 與 [session](../../src/extensions/session.ts) 判斷入口，沿 [apiService](../../src/services/apiService.ts) 對照 [能力](../../backend/gateway/capabilities.go)、[讀取](../../backend/gateway/read.go)、[回傳投影](../../backend/gateway/read_projection.go)、[寫入](../../backend/gateway/write.go)、[欄位](../../backend/gateway/write_fields.go)及[預覽](../../backend/gateway/preview.go)。下列路徑省略環境的 admin 前綴。[替代契約](../api/replacement.md)僅用於辨識限制。
- 清單、詳情分別要求集合 GET、可到達的單筆檢視與單筆 GET。新增、編輯、刪除分別核對 POST、PATCH、DELETE。整合頁的列卡片和編輯表單不重計詳情。關聯清單按可見結果判斷，允許前端合併已授權的集合。

## 基本操作（62 項）

「有」含受限情境，「缺」計 0，「—」不列分母。每列最後一欄列出 UI 與對應資源或額外 BFF 規則。

| 資源 | 清單 | 詳情 | 新增 | 編輯 | 刪除 | 小計 | 串接依據與限制 |
| --- | --- | --- | --- | --- | --- | ---: | --- |
| Gateway Services | 有 | 有 | 有 | 有 | 有 | 5/5 | [services](../../src/pages/services/) → services。可無名建立，以產生的 ID 查重，須有 host。URL 簡寫限 HTTP(S)、WS(S)，不含帳密、查詢或片段 |
| Routes | 有 | 有 | 有 | 有 | 有 | 5/5 | [routes](../../src/pages/routes/) → routes。新增須具名。[路由規則](../../backend/gateway/route_scope.go)依 router_flavor 限制來源與目的，Expressions 須併送優先序且不可混用傳統條件 |
| Consumers | 有 | 有 | 有 | 有 | 有 | 5/5 | [consumers](../../src/pages/consumers/) → [consumers](../../backend/gateway/consumer.go)。username、custom_id 至少保留一項，識別值須通過查重 |
| Consumer Credentials | 有 | — | 有 | 有 | 有 | 4/4 | [詳情面板](../../src/extensions/ConsumerAuthPanel.vue) → [consumers/{id}/{類型}](../../backend/gateway/consumer_auth.go)。Basic、Key、HMAC、JWT、OAuth2、ACL 合計一次。單筆限 UUID，JWT 憑證限 HS256/384/512，ACL 管群組關聯 |
| Plugins | 有 | 有 | 有 | 有 | 有 | 5/5 | [plugins](../../src/pages/plugins/) → plugins。以 Basic Auth 為可行例。設定只回傳允許欄位，拒絕同時指定 Service 與 Route，見下表 |
| Upstreams | 有 | 有 | 有 | 有 | 有 | 5/5 | [upstreams](../../src/pages/upstreams/) → [upstreams](../../backend/gateway/traffic.go)。限四種演算法，無法保留健康檢查或用戶端憑證參照時限制編輯 |
| Targets | 有 | — | 有 | 有 | 有 | 4/4 | [Targets 分頁](../../src/pages/upstreams/TargetList.vue) → upstreams/{id}/targets。驗父項、位址與權重，新增省略埠時補 8000 |
| Certificates | 有 | 缺 | 有 | 有 | 有 | 4/5 | [TLS](../../src/extensions/TLS.vue) → [certificates](../../backend/gateway/tls.go)。卡片列指紋、效期及 SNI。輪替須提供相符憑證與私鑰，無替代憑證輸入 |
| CA Certificates | 有 | 缺 | 有 | 有 | 有 | 4/5 | TLS → ca_certificates。須為有效 CA，刪除前檢查引用 |
| SNIs | 有 | — | 有 | 有 | 有 | 4/4 | TLS → snis。名稱綁定既有憑證 ID，變更經預覽 |
| Vaults | 有 | 缺 | 有 | 有 | 有 | 4/5 | [Keys & Vaults](../../src/extensions/KeyVaultManager.vue) → [vaults](../../backend/gateway/key_vault.go)。僅 env、設定前綴 KING_T17_ 的測試範圍，編輯限標籤，引用探測不加分 |
| Keys | 有 | 缺 | 有 | 有 | 有 | 4/5 | Keys & Vaults → keys。JWK 的 kid 須一致，PEM 須配對，限核准 RSA 或 P-256，可設定或解除集合 |
| Key Sets | 有 | 缺 | 有 | 有 | 有 | 4/5 | Keys & Vaults → key-sets。建立須有名稱，刪除檢查成員，關聯另見 S13 |
| 合計 | 13 | 5 | 13 | 13 | 13 | 57/62 | /tls 與 /secrets 各需三種清單能力。原單筆頁未列入 canOpen |

## 專屬操作（13 項）

| 編號 | 操作 | 串接 | UI 請求與限制 |
| --- | --- | --- | --- |
| S01 | Overview 查看 Gateway 資訊 | 有 | [Overview](../../src/pages/overview/Overview.vue) 讀根資訊，版本、資料庫等依投影，節點及監聽細節受限 |
| S02 | Service 清單啟停 | 有 | 清單 PATCH services/{id}，核對列 ID 後只送 enabled |
| S03 | Service → Routes | 有 | 關聯分頁 GET services/{id}/routes，須可讀父項及 Routes |
| S04 | Service → Plugins | 有 | GET services/{id}/plugins，設定欄位受投影限制 |
| S05 | Route → Plugins | 有 | GET routes/{id}/plugins。登入回跳後仍保有父項需另驗 |
| S06 | Consumer → Plugins | 有 | GET consumers/{id}/plugins，只有下表 C 類可在此範圍新增 |
| S07 | 選取已載入外掛 | 有 | [Select](../../src/pages/plugins/Select.vue) 讀根資訊，BFF 先篩 manageablePlugins，前端再依新增能力與範圍過濾 |
| S08 | Plugin 清單啟停 | 有 | [清單](../../src/pages/plugins/List.vue) 對全域或父項下的 plugins/{id} PATCH enabled，仍驗原外掛與範圍 |
| S09 | 全域改指定範圍 | 有 | [詳情轉移](../../src/extensions/ParentTransfer.vue) PATCH plugins/{id}，帶 king_from_scope 與單一 Service 或 Route，BFF 核對原範圍、新父項與衝突 |
| S10 | 指定範圍改全域 | 有 | 同一轉移入口明選 global，清空 service、route。雙向均不含 Consumer 或複合父項 |
| S11 | Target 標為健康 | 有 | [健康操作](../../src/extensions/useTargetHealth.ts) 讀 upstreams/{id}/health，僅 UNHEALTHY 可 PUT upstreams/{id}/targets/{tid}/healthy |
| S12 | Target 標為不健康 | 有 | 僅 HEALTHY 可 PUT 同一 Target 的 unhealthy。兩者須有動作能力，UI 查前 1000 筆，送出後重查 |
| S13 | Key Set → Keys | 有 | KeyVaultManager 逐頁 GET key-sets 與 keys，以 set.id 篩出各集合的 Members（kid 清單）。可看成員，缺官方分頁與逐筆導覽 |

## OSS 外掛（45 類）

基準逐名取自 [3.9.5 目錄](../../backend/gateway/plugin_catalog.go)。[盤點畫面](../../src/extensions/plugins/PluginInventory.vue)可列出未載入類型。讀得到 schema 或實例基本資料仍可能沒有 config 投影。下表「讀」指有登錄設定欄位，「增」指假設已載入時，[選擇與表單](../../src/pages/plugins/Form.vue)能組出至少一種合規 POST。未登錄者無設定投影、無新增卡片，也不能編輯、啟停、轉移或刪除。最後一欄對未開放者列相依條件，不推定現場缺少該服務。

G、S、R、C 分別代表全域、單一 Service、Route、Consumer。11 類均有新增、修改、刪除能力及 S08–S10 共用路徑，轉移只限 G/S/R。實例仍須通過舊值、父項與跨頁查重等適用檢查。設定無法保留時可能禁止修改。版本或 schema 不符時依能力撤下寫入，舊式載入旗標仍有相容分支。標 ★ 的三類由 [plugin_release.go](../../backend/gateway/plugin_release.go) 嚴格核對版本及 schema 摘要，既有設定亦須符合完整欄位規則。認證類另見 [consumer_auth.go](../../backend/gateway/consumer_auth.go)，C 另受 [consumerPlugin](../../backend/gateway/consumer.go) 限制。

| # | 類型 | 讀 | 增 | 可寫範圍 | 欄位限制或相依條件 |
| ---: | --- | --- | --- | --- | --- |
| 1 | acl | 有 | 有 | GSR | allow 或 deny 群組、群組標頭，須搭配認證 |
| 2 | acme | 缺 | 缺 | — | ACME CA、網域驗證與儲存後端 |
| 3 | ai-prompt-decorator | 缺 | 缺 | — | 相容的 LLM 請求格式 |
| 4 | ai-prompt-guard | 缺 | 缺 | — | 提示詞格式與正規表示式 |
| 5 | ai-prompt-template | 缺 | 缺 | — | 模板與請求參數 |
| 6 | ai-proxy | 缺 | 缺 | — | 模型端點與供應商驗證 |
| 7 | ai-request-transformer | 缺 | 缺 | — | 模型端點與供應商驗證 |
| 8 | ai-response-transformer | 缺 | 缺 | — | 模型端點與供應商驗證 |
| 9 | aws-lambda | 缺 | 缺 | — | AWS IAM、區域與 Lambda 函式 |
| 10 | azure-functions | 缺 | 缺 | — | Azure Functions 端點與驗證 |
| 11 | basic-auth | 有 | 有 | GSR | hide_credentials、anonymous、realm，帳密由 Consumer 管理 |
| 12 | bot-detection | 有 | 有 | GSR | ★ allow、deny 各至多 100 個受限字串，每個 1–128 字元 |
| 13 | correlation-id | 有 | 有 | GSRC | ★ 三種指定標頭，generator 限 uuid 或 uuid#counter |
| 14 | cors | 有 | 有 | GSR | origins、methods、credentials 等，方法限列舉值 |
| 15 | datadog | 缺 | 缺 | — | DogStatsD 接收端 |
| 16 | file-log | 缺 | 缺 | — | 可寫路徑與輪替 |
| 17 | grpc-gateway | 缺 | 缺 | — | proto 檔與 gRPC 上游 |
| 18 | grpc-web | 缺 | 缺 | — | gRPC 上游，轉碼時需 proto |
| 19 | hmac-auth | 有 | 有 | GSR | clock_skew、algorithms、enforce_headers 等，需同步時鐘 |
| 20 | http-log | 缺 | 缺 | — | HTTP 接收端與網路政策 |
| 21 | ip-restriction | 缺 | 缺 | — | 可信代理與實際來源 IP |
| 22 | jwt | 有 | 有 | GSR | key_claim_name、claims_to_verify、權杖來源等，憑證演算法另受限 |
| 23 | key-auth | 有 | 有 | GSR | key_names、標頭／查詢／本文來源等，金鑰另管 |
| 24 | ldap-auth | 缺 | 缺 | — | LDAP 目錄與 TLS |
| 25 | loggly | 缺 | 缺 | — | Loggly 接收端與權杖 |
| 26 | oauth2 | 有 | 有 | GSR | [專用表單](../../src/extensions/plugins/OAuth2Form.vue)限 client credentials，新增須明給 provision_key，編輯可改效期 |
| 27 | opentelemetry | 缺 | 缺 | — | OTLP 接收端與追蹤設定 |
| 28 | post-function | 缺 | 缺 | — | 非受信任程式碼政策與執行階段 |
| 29 | pre-function | 缺 | 缺 | — | 非受信任程式碼政策與執行階段 |
| 30 | prometheus | 缺 | 缺 | — | 指標端點與抓取權限 |
| 31 | proxy-cache | 缺 | 缺 | — | 共享記憶體與快取鍵 |
| 32 | rate-limiting | 有 | 有 | GSRC | [正規化](../../src/extensions/plugins/rate-limiting.ts)限 local／cluster，僅移除 Redis 預設值。C 須通過 schema 檢查 |
| 33 | redirect | 缺 | 缺 | — | 目標網址與路徑規則 |
| 34 | request-size-limiting | 有 | 有 | GSRC | ★ allowed_payload_size 為 1–2147483647 整數，單位限 bytes、kilobytes、megabytes |
| 35 | request-termination | 缺 | 缺 | — | 狀態碼與回應內容 |
| 36 | request-transformer | 缺 | 缺 | — | 請求格式與轉換順序 |
| 37 | response-ratelimiting | 缺 | 缺 | — | 上游配額標頭與計數後端 |
| 38 | response-transformer | 缺 | 缺 | — | 回應格式與轉換順序 |
| 39 | session | 缺 | 缺 | — | 驗證外掛與工作階段儲存策略 |
| 40 | standard-webhooks | 缺 | 缺 | — | Webhook 發送端與時鐘同步 |
| 41 | statsd | 缺 | 缺 | — | StatsD 接收端 |
| 42 | syslog | 缺 | 缺 | — | 本機 syslog |
| 43 | tcp-log | 缺 | 缺 | — | TCP 接收端 |
| 44 | udp-log | 缺 | 缺 | — | UDP 接收端 |
| 45 | zipkin | 缺 | 缺 | — | Zipkin 接收端與取樣設定 |
