# 官方管理後臺對照證據

[回到覆蓋矩陣](official-coverage.md) · [原始驗收條件](acceptance.md) · [本機互動站](../../deploy/local/interactive/README.md)

2026-12-19 以本機 `develop` 工作區對照官方 OSS。這次直接查詢現有測資，變更請求在瀏覽器端攔截，未寫入 Gateway。前次已完成的異動驗收另列。未以公司站台或 Enterprise 實機進行測試。

## 畫面及導覽

- **基準**　由 `git archive v3.9.0.0` 匯出官方前端，在暫存目錄使用 Node 18.20.4、pnpm 9.9.0、原鎖檔與 `DISABLE_BASE_PATH=true` 建置。Playwright 在瀏覽器內提供靜態檔與 kconfig，僅讀取本機 DEV 測資。根回應的主機、管理埠及資料庫連線資訊用測試值代替，阻擋外部請求。King 走自身登入與 BFF。
- **對照條件**　Chrome 與 WebKit，1280×800、1920×1080，等待網路穩定及字型載入。19 個路徑 × 2 個瀏覽器 × 2 種尺寸，共 76 組畫面。另取兩組 SSO 前後情境。這是當次本機截圖與 DOM 量測，沒有宣告逐像素相同。
- **本機產物**　`test-results/king-coverage-20261219/index.html` 可切換瀏覽器、尺寸及頁面。截圖與量測資料受 Git 忽略，乾淨簽出不含這些檔案。

| 入口 | 已觀察差異 | 一比一核對重點 |
| --- | --- | --- |
| 導覽 | 官方 12 個主選單，King 保留前 5 個。Gateway Status、King Demo 是擴充。頁首改放環境、帳號、每頁筆數與登出 | 恢復功能時依原順序插回。正式環境識別、登入及確認保護持續保留 |
| Overview | 官方有 Gateway、節點、監聽埠與資料庫資訊，King 增加標題並改用 Gateway 和環境摘要 | 對照官方資訊層級，敏感欄位依權限遮罩。外部推廣入口不計為維運功能 |
| Services 清單 | 同一份測資，官方新工作階段 30 筆，King 測試帳號偏好 25 筆。清單第一列位置與高度一致 | 分頁、返回位置、篩選、空資料、複製與操作選單。數量差異不可推論為漏資料 |
| Service 新增、詳情，Routes 清單、編輯，指定 Route 的 Basic Auth 新增 | 同一瀏覽器與尺寸下，標題列與量測到的首個欄位或第一列幾何位置相符 | 另驗欄位、錯誤回填、離開草稿、儲存、重讀與返回原分頁 |
| Consumer 清單及詳情 | King 無 New Consumer、Edit、Credentials，篩選欄因此較寬。仍有唯讀 Configuration、Plugins | 補齊資料、按鈕及三個分頁。無權限者維持唯讀 |
| Plugins 選擇器 | 官方 46 張、King 4 張。兩邊都包含 king-demo | 外掛是否已載入、允許範圍與實際可送欄位須一致 |
| 其餘 9 頁 | Consumer 新增、Credentials 及 7 個缺少的主選單清單，官方能呈現，King 均顯示 404 頁 | 需同時處理導覽、路由、SSO 返回、BFF、錯誤與授權。前端 404 畫面與 HTTP 狀態碼分開核對 |

兩邊同時有 `.page-header` 的 8 頁，共 32 組位置與寬高核對均相符（四捨五入到 CSS px）。兩種寬度下起點皆為 (280, 92)，寬度分別 960、1600。頁尾留白與內容高度仍有差異。前端依據見[版面](../../src/App.vue)、[概覽](../../src/pages/overview/Overview.vue)與[分頁設定](../../src/extensions/SessionTable.ts)。

### 路由與代理交叉核對

1. 比對 `git show v3.9.0.0:src/App.vue`、`git show v3.9.0.0:src/router.ts`、[目前路由](../../src/router.ts)及[能力規則](../../src/extensions/session.ts)。使用 Vue Router 記憶體歷史展開動態路由並模擬全開權限，扣除 not-found。官方 54 條，工作區最多能開啟 20 條同名官方路由，其中 Overview 1、Services 6、Routes 5、Consumers 3、Plugins 5。唯讀最多 13 條。兩者皆不計另行註冊的 Gateway Status 與 King Demo。未提交的 Consumer Plugins 子頁使工作區比 `babe377` 多 1 條。
2. 缺少 5 條 Consumer 路由，另有 29 條保留但被守衛攔下。後者依序為 Upstreams 5、Certificates 4、CA Certificates 4、SNIs 3、Vaults 4、Keys 4、Key Sets 5。Data Plane Nodes 在官方標籤已註解。路由數不含彈窗、開關與刪除等操作。
3. 本機 DEV 與模擬 PROD 用測試管理員查兩套 `/api/environments/{slug}/admin`。根資訊、Services、Routes、Consumers、Plugins、四條關聯清單、`/plugins/enabled`、`/status`、`/king-demo/info` 皆回 200。`/upstreams`、`/certificates`、`/ca_certificates`、`/snis`、`/vaults`、`/keys`、`/key-sets`、`/consumer_groups`、`/workspaces`、`/admins` 經 King 皆回 404。前七者在本機 DEV Kong 直接讀取可用。這是本機 QA 核對方式，產品前端保持只經 BFF。
4. 抽查 18 條可開啟的官方路由，另 2 條 Plugin 詳情及編輯因當時沒有外掛實例，改用合成 Basic Auth 列表與單筆資料核對 UI。這兩條未計為真實資料的端到端通過。

## 三項應優先重現的偏差

| 案例 | 重現方法 | 當次結果與證據 |
| --- | --- | --- |
| R1 重新登入遺失作用範圍 | 在新的無登入瀏覽器開啟 `/dev/plugins/basic-auth/create?routeId=22222222-2222-4222-8222-222222222222`，完成 SSO。再以已登入狀態開相同連結。僅查看表單 | Chrome、WebKit 登入回跳後均失去 routeId 並勾選 Global。已登入直接進入時保留 routeId 並鎖定範圍。[入口](../../src/extensions/KingEntrance.vue)只取 pathname，[回跳](../../backend/auth/oidc.go)只接受路徑，[表單](../../src/pages/plugins/Form.vue)從 query 取得目標。驗收應限定合法參數並重新檢查環境及父項 |
| R2 外掛清單啟停 | 用合成 Basic Auth 資料列，攔截所有非 GET 管理請求，點選開關並確認。對照 Service 開關 | 兩個瀏覽器的 Plugin PATCH 都含 id、created_at、updated_at。[前端](../../src/services/apiService.ts)只為 Service 把整列縮成 enabled。Go 驗證器拒絕完整 Plugin 列，接受只送 enabled。原先初算 25 項，據此改為 24 項 |
| R3 Rate Limiting | 開啟新增頁，填 minute=60、policy=local。攔截 schema 驗證並模擬成功，攔截後續建立請求。另檢查 Scoped 可選項 | 兩個瀏覽器都帶 config.redis 物件。[寫入驗證](../../backend/gateway/write_fields.go)拒絕，移除該物件的最小合成資料通過。畫面亦可選 Consumer，後端拒絕此範圍。這是契約不合，未向 Gateway 實送 |

R2、R3 以臨時 Go 測試覆疊呼叫 `writeDecode` 與 `writeOperation.validate`，10 組合成資料的接受／拒絕均符合上述靜態規則。這些檢查只驗資料形狀。既有回歸測試尚未涵蓋三項偏差。第一次瀏覽器抽查碰到載入逾時及選擇器命中多個表單，改以頁面穩定和具體欄位核對後完成。

## 外掛明細

直接向本機兩套 Kong 查詢 `GET /` 與 `GET /plugins/enabled`，都列出相同 46 種已載入外掛。透過 King 查詢 `/plugins/enabled` 則只回傳 4 種，由[代理](../../backend/gateway/read_projection.go)依實際載入及寫入清單取交集。扣除範例 king-demo，內建 45 種。這是本機組態，並非所有版本與企業授權的外掛總數。

| 類型 | 已有證據 | 尚缺 |
| --- | --- | --- |
| basic-auth | 瀏覽器於 Route 建立與移除，Proxy 由 200 變為 401 再回 200。合成編輯請求通過欄位驗證 | 發出有效 Consumer 憑證、通過認證、再撤銷。清單開關見 R2 |
| cors | 既有 BFF 建立、查詢與刪除。已核對前端可選及表單欄位 | 瀏覽器保存、重開、修改與實際跨來源預檢 |
| rate-limiting | 有入口及 local／cluster 部分寫入規則，預設流程見 R3 | 另有 header_name、path、error_code、error_message 可寫，GET 未投影。須核對重開與保留舊值 |
| key-auth | 部分設定可讀，新增網址回 404 | 外掛設定、Consumer 金鑰與撤銷都缺。這與保護管理連線的 API Key 是不同流程 |
| 其他 41 種 | 可列外掛實例基本資料，無對應設定寫入契約 | 個別核對 schema、版本、作用範圍、機密保存、陣列與巢狀物件 |
| king-demo | 公司範例，已有局部更新及未修改機密保留的測試 | 不計入內建外掛或真實公司外掛驗收 |

**未開放寫入的 42 種內建類型**（含 key-auth）。分組只為查找。

| 類別 | 外掛 |
| --- | --- |
| 存取、安全與憑證 | acl、acme、bot-detection、hmac-auth、ip-restriction、jwt、key-auth、ldap-auth、oauth2、session |
| 請求及回應處理 | grpc-gateway、grpc-web、post-function、pre-function、proxy-cache、redirect、request-size-limiting、request-termination、request-transformer、response-ratelimiting、response-transformer |
| 記錄與追蹤 | correlation-id、datadog、file-log、http-log、loggly、opentelemetry、prometheus、statsd、syslog、tcp-log、udp-log、zipkin |
| 整合 | aws-lambda、azure-functions、standard-webhooks |
| AI | ai-prompt-decorator、ai-prompt-guard、ai-prompt-template、ai-proxy、ai-request-transformer、ai-response-transformer |

[外掛新增檢查](../../backend/gateway/preview.go)遇到清單還有下一頁時停止。編輯 config 遇到不能安全保留的未知值也會拒絕。大型環境需補跨頁查重、部分修改及機密欄位原值保留測試。

## 驗收證據分層

| 範圍 | 證據與狀態 | 尚未證明 |
| --- | --- | --- |
| 本輪 UI | 上述兩個瀏覽器、兩種桌面尺寸的對照，R1–R3 已重現偏差 | 其餘頁面、全欄位、鍵盤焦點、完整錯誤復原及 Enterprise 畫面 |
| DEV 實際寫入 | [本機 LDAP 腳本](../../tests/playwright/king-ldap.mjs)歷次雙瀏覽器通過 Service 新增、改名、刪除，Route 與 Basic Auth 建立、刪除、Proxy 重查 | Route／Plugin 編輯、啟停及所有入口完整往返 |
| 模擬 PROD | 同一腳本驗證 Service 建立後另一環境同名查詢為 404，並確認刪除及錯誤 ID 阻擋。另有[隔離案例](../../tests/playwright/king-check.mjs)驗證取消 | PROD 流程在 Service 刪除後即結束，未涵蓋 Route／Plugin 瀏覽器確認。缺同目標取消再確認、逐欄差異、每筆請求 ID 對照稽核及刪除後另一環境同 ID 既有資源未變 |
| API 與儲存 | [既有整合結果](next.md)、[寫入測試](../../backend/gateway/write_test.go)、[資料庫測試](../../backend/store/store_test.go)含授權、預覽、重送、稽核及部分故障 | 兩個獨立 BFF 實例、上游成功但回應遺失、依請求編號線上查核與人工結案 |
| 企業連線 | 本機已完成 LLDAP、Keycloak 和 King 個人登入驗收 | 受保護的 Admin API、使用者權杖、工作區及企業版授權未驗收 |

[12 月 13 日交接](handoff.md)早於本次工作區。互動站和 LDAP 腳本尚未納入目前 HEAD 或[原有 CI](../../.github/workflows/king-integration.yml)。上游瀏覽器測試包含[整批清理](../../tests/playwright/commands/clearKongResources.ts)，本次只參照案例，未對持續使用中的測試站執行。
