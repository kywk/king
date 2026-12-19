# King BFF 與 Kong Admin API 契約

下一階段契約見 [B11–B22 設計](replacement.md)，尚未實作。

[OpenAPI](openapi.yaml) 定義 King 自有端點。此處定義 Gateway 代理行為，兩份文件共同描述 King 管理介面。首版由部署流程匯入環境與角色，不提供其線上 CRUD。

## 請求與回應

- 登入完成後讀取 `GET /api/session` 和 `GET /api/environments`。每次請求都重新核對工作階段與目標環境授權，首版僅 Administrator。環境清單的能力供介面判斷，BFF 仍逐筆授權。僅儲存本人的每頁筆數，禁止將目前環境寫入共用偏好或登入狀態。
- 所有變更，包括登出、偏好設定、預覽及 Gateway 寫入，要求同源 Origin 與本次工作階段的 `X-CSRF-Token`。OIDC 回呼另驗證登入交易與 state。BFF 產生 `X-Request-Id`，回應均用 `Cache-Control: no-store`。不把瀏覽器 Cookie、授權標頭、確認資訊或自訂轉送位址傳給 Gateway。
- 初始化前將 `ADMIN_API_URL` 設為完整同源 URL，如 `https://king.example/api/environments/dev/admin`，不含尾斜線。兩種根路徑 `/admin` 與 `/admin/` 都對應上游 `GET /`，不重導。前端不可退回 8001、8444。僅 BFF 能連到登錄的管理端點，並以伺服器端設定選擇連線與憑證。禁止跟隨上游重新導向。
- 每個操作都登錄方法、路徑樣板、查詢欄位、輸入結構、讀寫類型、能力、回應欄位和遮蔽規則。以同一份正規化結果做授權、預覽和轉送。拒絕非本站路徑、模糊編碼、路徑跳脫、方法覆寫或未登錄操作。首版寫入只接受已登錄的 JSON 物件，DELETE 無 body，寫入路徑不帶查詢字串。額外格式須先增加契約測試。
- 保留原始成功狀態及 Kong 清單的 `data`、`offset`、`next`。分頁僅接受同上游、同集合、合法參數的 next，重建為同源同環境代理路徑，保持游標語意及 null 終頁。UI 取得已加前綴的 next 時不得再附加 base URL。無效連結停止分頁並回報契約錯誤。

### 代表性操作

| 原生路徑 | 方法與能力示例 | 行為 |
| --- | --- | --- |
| `/` | GET，已授權的環境初始讀取 | 包含版本、edition、configuration.database、role、enabled_in_cluster 與 king_write_supported。plugins.available_on_server 僅列出已載入且實作寫入契約的外掛 |
| `/consumers`、`/consumers/{id}` | GET consumers.read | 唯讀，回傳 id、username、tags、created_at，不含憑證或 custom_id |
| `/plugins/enabled` | GET plugins.read | 由 Gateway 根資訊及 King 寫入契約推算，enabled_plugins 依名稱排序。使用者需另外具備 plugins.write 才可變更 |
| `/status` | GET status.read | 投影資料庫連線狀態與請求總數 |
| `/king-demo/info` | GET king-demo.read | 限指定測試環境，投影外掛名稱及版本 |
| `/services` | GET services.read、POST services.write | 查詢接受經驗證的 size、offset 及已登錄篩選條件，新增驗證目標不存在 |
| `/services/{id}` | GET services.read、PATCH 或 DELETE services.write | 名稱與 ID 解析為固定資源 ID 再確認 |
| `/schemas/plugins/{plugin}` | GET plugins.read | 僅限已載入且允許顯示的外掛類型，保留表單需要的 schema，禁止回傳敏感預設值 |
| `/services/{id}/plugins` | GET plugins.read、POST plugins.write | 檢查父資源與外掛作用域，禁止 body 改指其他父資源 |

完整清單以 B1 網路紀錄對應操作，B3 開放驗證過的讀取，B4 開放驗證過的寫入。能力取環境政策、角色、版本、實測支援與發行開關的交集，不明能力預設關閉。B5 的新端點沿用同一程序，不能由前端選單自動取得代理權限。

讀取、驗證錯誤、差異、日誌與稽核均不得揭露憑證、私鑰或完整連線設定。敏感欄位差異只標示變更，值顯示 `[REDACTED]`。編輯時未修改的秘密省略，禁止將遮罩當值寫回。若上游操作會整體替換巢狀結構且無法安全保留秘密，停用該操作。

## 正式環境寫入

以修改服務重試次數為例。以下省略工作階段 Cookie，各次變更均需 CSRF 標頭。

```http
POST /api/environments/prod/previews HTTP/1.1
Content-Type: application/json
X-CSRF-Token: <session-token>

{"method":"PATCH","path":"/services/payments","body":{"retries":2}}
```

```json
{"previewId":"p_example","expiresAt":"2026-12-13T04:02:00Z","diff":[{"path":"/retries","op":"replace","before":5,"after":2}]}
```

```http
PATCH /api/environments/prod/admin/services/payments HTTP/1.1
X-King-Preview: p_example
X-CSRF-Token: <session-token>
Content-Type: application/json

{"retries":2}
```

1. BFF 依環境登錄的 isProduction 判斷保護等級。預覽重新讀取現況，依操作語意產生差異。新增需能檢查不存在條件或先停用該操作。只儲存不可逆的帶金鑰摘要及必要索引，將預覽綁定本人、工作階段、環境及設定版本、方法、路徑、目標、規範化 JSON 與資源原狀。摘要涵蓋未遮蔽值。預覽 120 秒後失效。
2. 使用者核對環境、資源與差異。取消不得送出原請求。正式環境刪除另要求手動輸入預覽回傳的 deleteTarget，以 `X-King-Delete-Target` 傳遞，BFF 核對固定資源 ID。
3. 提交時再次授權、驗證摘要和資源現況。原子消耗預覽並持久記錄稽核意圖後方可轉送。兩個副本同時提交同一預覽，最多一筆通過。一般環境略過預覽，仍需授權、驗證及稽核。
4. 寫入結果另留稽核事件，關聯同一請求 ID。Gateway 與管理資料庫之間沒有共同交易，重讀與實際寫入間也可能有外部變更。支援條件寫入時傳遞版本條件。結果不明時先查核目標與稽核，禁止自動重送或宣稱已回復。

## 錯誤處理

保留可安全顯示的 Kong message、fields、code，不覆蓋原有 code。BFF 另附 kingCode 與等同回應標頭的 requestId。上游明確回覆的業務錯誤保留原狀態碼，勿將上游憑證問題誤判為使用者須重新登入。

| HTTP | kingCode 示例 | 前端動作 |
| --- | --- | --- |
| 400 / 415 | INVALID_REQUEST | 顯示欄位錯誤或不支援的內容格式 |
| 401 / 403 | SESSION_EXPIRED / FORBIDDEN | 要求重新登入或停止未授權操作，禁止自動重送 |
| 403 | UNSUPPORTED_GATEWAY / UNSUPPORTED_PLUGIN | 停止寫入，核對 Gateway 版本、資料庫模式與外掛載入狀態 |
| 404 | NOT_FOUND | 區分已消失的資源與未開放端點 |
| 409 | PREVIEW_CONFLICT | 預覽過期、已消耗、內容或現況不符時重新查詢與預覽 |
| 428 | CONFIRMATION_REQUIRED | 正式環境缺少確認或刪除識別碼，禁止直接送出 |
| 503 | AUDIT_UNAVAILABLE | 無法先記錄稽核意圖，尚未轉送 |
| 502 / 504 | WRITE_OUTCOME_UNKNOWN | 已轉送但無法取得可靠結果或逾時，顯示請求 ID 並人工核對 |
| 502 / 504 | UPSTREAM_ERROR / UPSTREAM_TIMEOUT | 查詢失敗或逾時，可重試讀取 |

防護設計參照 [Kong 管理端點隔離](https://developer.konghq.com/gateway/secure-the-admin-api/)、[OWASP CSRF 防護](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)及 [OWASP 伺服器端請求限制](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html)。
