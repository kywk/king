# 系統架構與請求流程

後續版本的登入、範圍、變更及查核設計見[官方管理後臺替代架構](replacement.md)。

[規格](../spec.md) · [資料模型](data.md) · [介面擴充](extensions.md) · [BFF 契約](../api/openapi.yaml) · [代理規則](../api/proxy.md)

## 部署與信任邊界

```mermaid
flowchart TB
  A["管理員瀏覽器"] -->|HTTPS| I["公司管理入口"]
  I -->|"頁面與靜態資產"| U["King UI 映像檔"]
  U -->|"/auth 與 /api 由 Nginx 轉送"| B["Go BFF"]
  A <-->|"登入導向"| O["公司 OIDC"]
  B <-->|"授權碼與金鑰"| O
  B -->|"工作階段、授權、稽核"| M[("King PostgreSQL")]
  S["部署機密或 Secret Manager"] -->|"依參照注入"| B
  B -->|"僅限登錄的 Admin API"| D["DEV / UAT Gateway"]
  B -->|"確認後才寫入"| P["PROD Gateway"]
  D --> K[("各環境 Kong DB")]
  P --> R[("PROD Kong DB")]
```

圖中的環境為示意，各環境各自管理資料。管理入口使用單一 HTTPS 來源，前後端映像可各自回復。管理網路只接受授權的 BFF 存取 Admin API，禁止經原版 GUI、開發代理或靜態站的 fallback 繞過。BFF 無 Kong DB 權限，管理庫連線帳號與遷移帳號分開。配置來源、TLS 信任鏈、OIDC 回呼及可連線的站點在部署時核准。

| 邊界 | 責任 | 失敗行為 |
| --- | --- | --- |
| 入口與 UI | 靜態資產、同源路由、環境標示、表單、確認 | 管理路徑永不回傳 SPA HTML。靜態頁無可用設定時顯示啟動錯誤 |
| BFF 身分與政策 | OIDC、工作階段、有效角色、環境目錄、功能清單 | 身分、授權或資料庫無法確認時拒絕，禁止沿用過期授權 |
| BFF 代理與變更 | 受控路徑、去敏、預覽、提交與稽核 | 無法證明目標、欄位或操作受支援時禁止寫入 |
| Gateway | 設定驗證、狀態與執行外掛 | 保留可安全顯示的欄位錯誤，結果不明時停止重送 |

## 目前部署方式

[發行範本](../../deploy/release/README.md)由外部入口終止 TLS，UI 容器的 Nginx 轉送登入及 API 請求。UI 的 /healthz 檢查靜態頁，BFF 的 /healthz 檢查管理庫 active_grant 可查詢。兩者都不代表 Gateway 可用。環境與資源開關共同限制寫入，BFF 在預覽及提交時另查核版本、資料庫模式、外掛型別與載入狀態。

## 登入與開啟環境

```mermaid
sequenceDiagram
  actor A as 管理員
  participant U as King UI
  participant B as Go BFF
  participant O as 公司 OIDC
  participant M as 管理庫
  participant G as 指定 Gateway
  A->>U: 開啟 /dev/services
  U->>B: GET /api/session
  alt 尚未登入
    B-->>U: 401
    U->>B: 導向 /auth/login
    B->>M: 保存一次性登入交易
    B-->>A: 導向授權頁，帶 PKCE challenge
    A->>O: 完成公司登入
    O-->>A: 導回已登錄 callback
    A->>B: GET /auth/callback
    B->>O: 使用 code 與 verifier 交換
    B->>M: 驗證身分、角色，建立工作階段
    B-->>U: 安全 Cookie 與已驗證的站內路徑
  end
  U->>B: 取得工作階段與環境清單
  B->>M: 依身分取得有效環境
  B-->>U: 可見環境與能力
  U->>B: GET /api/environments/dev/admin/
  B->>G: GET /
  G-->>B: 版本與外掛資訊
  B-->>U: 去敏後的根資訊
  U-->>A: 啟用已驗證的 DEV 頁面
```

1. BFF 產生單次 state、nonce 與 PKCE S256，登入交易綁定發起瀏覽器。回呼只接受固定 issuer 與已登錄回呼位址，檢查 state、簽章、audience、時效、nonce。以 issuer 與 sub 配對，禁止靠電子郵件自動授權。回跳僅允許正規化後的站內已登錄頁面。
2. 換發隨機工作階段識別碼，以 `__Host-king_session`、Secure、HttpOnly、SameSite=Lax、Path=/ 且無 Domain 保存。IdP 權杖不交給 UI。閒置、絕對效期與登入交易期限可配置，登出撤銷伺服器端工作階段。每次變更驗證來源、CSRF 與角色。撤銷環境權限立即作用於下一請求，IdP 停權若無通知則受本地工作階段期限限制。
3. UI 以非同步啟動程式先讀環境，再動態匯入既有應用。設定 `ADMIN_GUI_PATH=/dev/`、`ADMIN_API_URL=https://king.example.test/api/environments/dev/admin`。前者是路由基底，後者是完整 URL。靜態資產固定在根路徑，驗證 Vite 的 `DISABLE_BASE_PATH=true` 行為，避免遺留 `/__km_base__/`。所有只依賴官方 `kconfig.js` 的路徑需在 B3 改由同源啟動資料提供。
4. 取得根資訊成功才啟用功能。環境代號、使用者及資料版本納入快取識別，敏感回應採 no-store。環境切換整頁載入目標首頁，丟棄未送出的預覽，頁面由瀏覽器歷史快取恢復時重新檢查。使用者介面及 BFF 均不得因環境停用而回退到另一環境。

## 寫入與失敗處理

```mermaid
flowchart TD
  A["提交表單或切換開關"] --> B{"身分、環境、方法與資料合法？"}
  B -->|否| X["拒絕，零上游寫入"]
  B -->|是| C{"正式環境？"}
  C -->|是| D["讀現況並建立 120 秒去敏預覽"]
  D --> E{"確認且刪除 ID 正確？"}
  E -->|否| X
  E -->|是| F{"重新授權、摘要與現況相符？"}
  F -->|否| X
  F -->|是| H["寫入意圖，正式環境同時消耗預覽"]
  C -->|否| H
  H -->|落庫失敗| X
  H -->|成功| J["只送一次 Gateway 變更"]
  J --> K{"回應與稽核結果均確定？"}
  K -->|是| L["回傳成功或已知失敗"]
  K -->|否| N["標記待查，依請求編號核對"]
```

非正式環境無須建立或消耗預覽。所有環境都先記錄意圖。正式環境確認代表同一位已授權使用者再次確認，沒有第二位簽核者。BFF 驗證預覽綁定與時效，無法證明瀏覽器中使用者逐字閱讀的行為。

目前 King 以 Gateway 基底 URL 作為 PostgreSQL 顧問鎖的鍵，對同一位址的寫入依序處理並重讀現況。每個目標應使用單一核准位址，別名不會共用同一把鎖。正式環境建立時必須能驗證唯一鍵或等效的不存在條件，無法證明時停用該操作。預覽比對與上游寫入分屬兩個系統，若無條件式更新能力，其他管理工具仍可能在間隙改寫。上線前限制其他寫入來源，保留例外維運紀錄，禁止宣稱跨系統原子性。詳見[資料一致性](data.md)。

## 設計依據

身分驗證採 [OpenID Connect Core](https://openid.net/specs/openid-connect-core-1_0.html) 與 [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html) 的安全建議。請求保護參照 [OWASP CSRF 指引](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)，管理網路參照 [Kong Admin API 保護指南](https://developer.konghq.com/gateway/secure-the-admin-api/)。
