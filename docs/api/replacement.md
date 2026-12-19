# B11–B22 管理後臺替代契約

本頁是**待實作設計**。現行介面見 [OpenAPI](openapi.yaml) 與[代理契約](proxy.md)，起點見[缺口盤點](../development/official-coverage.md)。每批先更新機器可讀的 King 端點、上游操作清單與拒絕案例，再開放相應 UI。Kong 保有 Gateway 設定與最終執行權，見 [ADR 0009](../adr/0009-management-identity-boundary.md)。

## 路徑與操作識別

以下用 `E` 表示 `/api/environments/{env}`，`W` 表示 `E/workspaces/{workspaceId}`。路徑參數由伺服器查表解析，不接受連線 URL、機密參照或任意上游路徑。所有變更沿用同源、工作階段、CSRF 與稽核要求。

| 批次 | King 介面 | 行為 |
| --- | --- | --- |
| 既有 | `GET /api/session`、`GET /api/environments` | 保留登入身分、環境清單及既有 capabilities。只顯示本人有權使用的環境 |
| 既有 | `E/admin/…`、`POST E/previews` | OSS 沿用原契約。導入 Workspace 後，該企業環境的此入口只允許明訂全域操作 |
| B12 | `GET E/capabilities` | 回傳當前環境的操作、限制與政策版次，失效即重新取得 |
| B19 | `GET E/workspaces` | 只列本人可選的工作區，項目含穩定 id 與顯示名稱，建立與刪除走全域管理操作 |
| B19 | `GET W/capabilities`、`W/admin/…`、`POST W/previews` | 限所選工作區，預覽內 path 維持相對 Admin API 路徑，不得再夾工作區 |
| B21 | `GET E/audit-events`、`POST E/audit-events/{requestId}/reconciliation` | 查核與結案獨立授權，依工作區及本人可見範圍過濾 |

## B11 先消除三項操作偏差

1. **登入返回**。由已登錄 UI 路徑與該頁允許的參數組成 returnTo，整體編碼一次送至 `GET /auth/login`。例如 `/dev/plugins/basic-auth/create?routeId={id}`。外掛新增與選擇頁的 serviceId、routeId 互斥，新增 Route 可帶 serviceId。拒絕重複鍵、多個父項、外部網址、巢狀 redirect 或非法編碼。伺服器把正規化目標綁定一次性登入交易。回跳後重查環境、權限與父項。遺失、失效或不相容的範圍須停止新增並要求重選，不得落入 Global。只有原先明確從全域入口進入才可預選 Global。
2. **清單啟停**。Service 與 Plugin 的清單開關只送 `PATCH /{collection}/{id}` 或已登錄的父項路徑，內容為 `{"enabled":false}` 或 true。由 UI 明確建立開關請求，不能把含 enabled 的一般編輯誤判為開關。BFF 保持拒絕 id、時間戳等唯讀欄位。失敗或取消須復原顯示並重查，正式環境只預覽該旗標。
3. **限流表單**。依已驗證的外掛版本及 schema，local／cluster 政策僅在 Redis 值完全等同未修改的預設值時省略該物件。既有自訂值、機密或未知巢狀設定若無法保留就禁止修改。驗證、預覽與提交使用同一份正規化內容。補回 header_name、path、error_code、error_message 等允許欄位的重讀。隱藏未支援的 Consumer 範圍，直接請求仍拒絕。

先重現 [R1–R3](../development/official-evidence.md)，再驗 Chromium、WebKit 與受控 Gateway。取消及拒絕時上游零異動，成功後重新讀取並核對未修改的欄位。

## B12 管理連線與操作能力

- 只由部署端設定固定 HTTPS 來源、可選固定路徑前綴、信任鏈、認證型態、標頭名稱與機密參照。沿用現有本機測試例外。讀取、預覽、提交與分頁共用同一連線器，禁止跟隨轉址或改換身分重試。
- 每條連線指定一種驗證方式。保留既有 Bearer，新增受保護入口的 API Key 標頭及 RBAC 使用者權杖（預設 `Kong-Admin-Token`）。自訂名稱限部署核准清單，不可覆寫 Host、Cookie、代理或 King 保護標頭。金鑰不進 URL、瀏覽器、日誌或稽核。輪替時增加連線版次並使舊預覽失效。
- 既有能力字串僅供舊版導覽。新用戶端依精細操作清單顯示或停用操作，缺項即不允許。下例為示意回應。

```json
{
  "revision": "42",
  "scope": {"environment": "dev", "workspaceId": null},
  "operations": [
    {"id": "services.list"},
    {"id": "plugins.create", "plugin": "basic-auth", "scopes": ["route", "service"]}
  ]
}
```

能力取已登錄操作、發行開關、環境政策、個人授權、已驗證版本與模式、授權功能、載入外掛和可確認上游限制的交集。查不到必要根資訊、版本或 schema 就停用相依寫入，不升權探測。瀏覽器不能用 revision 或能力清單當授權憑證。BFF 每次重驗，Kong 仍可拒絕。

### 錯誤與確認

沿用 `kingCode`、安全訊息及 `requestId`。以下為新增或細分的目標行為。

| 狀況 | 回應 | 操作結果 |
| --- | --- | --- |
| King 工作階段失效／個人無權 | 401 SESSION_EXPIRED／403 FORBIDDEN | 清除舊資料。僅工作階段失效可重新登入 |
| 已確認管理入口拒絕連線身分／拒絕該操作 | 502 UPSTREAM_AUTH_FAILED／403 UPSTREAM_FORBIDDEN | 只在可確認未套用時記為拒絕，提示管理者查驗憑證或權限 |
| 預覽過期、範圍或原值變更 | 409 PREVIEW_CONFLICT | 重讀且重新預覽。缺正式確認回 428 |
| 寫入意圖無法持久化 | 503 AUDIT_UNAVAILABLE | 不送出 |
| 已送出且結果不可靠 | 502 或 504 WRITE_OUTCOME_UNKNOWN | 顯示請求編號並提供查核，不自動重送 |

正式寫入沿用 120 秒、單次消耗與刪除輸入固定 ID。預覽摘要再綁定工作區或全域範圍、連線版次、政策版次、操作與父項。所有連線別名共用正規目標鎖，不能靠別名繞過並行保護。成功後以相同範圍重讀，刪除另驗關聯及其他環境不變。

## B13–B18 實體與外掛契約

每個操作登錄方法、路徑、允許參數、父項、必要權限、欄位與回應投影、差異規則、版本和實測案例。只對已核准集合逐項開放 GET 清單、GET 單筆、POST、PATCH、DELETE。特殊動作另登錄。無法確認新增唯一性或保存未知欄位時維持唯讀。

| 批次 | 管理範圍 | 必須處理的例外 |
| --- | --- | --- |
| B13 | services、routes、plugins | 無名稱新增須先有可靠目標識別與不存在證明。依 router_flavor 處理 Expressions 及傳輸層條件，保留父項與分頁 |
| B14 | consumers 及其憑證、ACL、外掛 | 支援 custom_id。按類型登錄子集合與作用範圍。驗證有效、無效、撤銷後的 Proxy 結果 |
| B15 | upstreams、targets | 逐項登錄健康狀態動作，依拓樸及健康檢查能力控制。驗權重與健康狀態重讀 |
| B16 | certificates、ca_certificates、snis | 關聯及刪除影響先預覽。鍵值對與輪替由受控流程處理，核對指紋、效期及 SNI |
| B17 | keys、key-sets、vaults | 限已核准格式及後端，檢查集合與引用關聯。不回傳解析後的秘密 |
| B18 | 外掛類型及作用範圍 | 區分已載入、可讀及可寫。逐頁查重並拒絕循環游標，範圍遷移需核對新舊父項與受影響資源，禁止默默刪除重建 |

私鑰、Consumer 金鑰及密碼只接受明確替換。未提供即保留，遮罩字串不可寫回。一般回應、差異及匯出僅回存在狀態或安全識別資訊。若需發放新機密，先完成獨立授權的安全交付流程並驗證不落入追蹤資料，再啟用該操作。

## B19–B22 跨工作區、治理與回復

- **B19**。伺服器將 workspaceId 解析至同一環境的合法工作區。切換後重建客戶端，登入返回、書籤、快取、分頁、稽核及預覽均包含範圍。禁止默認回退 default。CA 等全域資源需明示跨區影響與全域授權。
- **B20**。分開管理 Teams、管理員、RBAC 使用者、角色、權限及 Consumer Groups。操作前計算直接與間接影響，排除 King 自身憑證、群組、共用角色與可改變其有效權限的操作。無法證明隔離就拒絕。
- **B21**。查核清單接受 requestId、時間範圍與受控游標。人工結案只允許未解決事件，輸入 outcome（succeeded 或 failed）、reason 與 evidenceRef。原子追加 reconciled 事件，重複結案回 409，不重送上游或覆寫史實。停寫、撤權及回退後舊預覽不得復活。
- **B22**。企業擴充依[共用註冊契約](../architecture/extensions.md)接入，沿用相同操作授權及驗收。關閉擴充時，選單、深層連結、預覽與實際提交同步失效。
