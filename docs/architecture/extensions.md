# 管理端點與公司外掛擴充指南

首版只在建置時載入管理介面擴充。沿用官方 Vue 3、Vue Router、Kongponents 與設計變數。既有頁面只新增必要接點，不複製整套元件庫。目前可參照 src/extensions/registry.ts、resources/status.ts、resources/king-demo.ts 與 plugins/king-demo.ts。

## 共用介面元件

以 Kong Manager OSS v3.9.0.0 為基準。沿用官方側欄順序、英文名稱與表單流程，企業功能排在既有資源之後。只顯示當前環境允許的操作。新增頁面先從下表選元件，色彩、字級、間距沿用 Kong 設計變數。

| 情境 | 共用元件 | 操作規則 |
| --- | --- | --- |
| 清單、詳情與表單 | `@kong-ui-public/entities-*`、`PageHeader`、`KTabs` | 沿用官方工具列、返回按鈕與分頁網址。唯讀時標示 Read only，關閉新增、修改、刪除與開關 |
| 概覽與企業唯讀頁 | [ResourcePage](../../src/extensions/resources/ResourcePage.vue)、[ResourceFields](../../src/extensions/resources/ResourceFields.vue) | read 回傳已驗證欄位。可選的 badges 依欄名指定 KBadge 樣式，保留文字狀態。共用載入、空白、錯誤與重試流程 |
| 環境及帳號 | [SessionControls](../../src/extensions/SessionControls.vue) | 原生 select 支援鍵盤。窄螢幕保留環境，Account 提供每頁筆數及登出 |
| 正式環境寫入 | [WriteConfirmation](../../src/extensions/WriteConfirmation.vue) | 顯示環境、操作路徑、前後差異，預覽逾期須重新確認 |

新增巢狀分頁時，同步檢查側欄、路由權限、登入回跳白名單與後端授權。用 [本機 LDAP 測試](../../tests/playwright/king-ldap.mjs) 在 Chromium 與 WebKit 驗證桌面、窄螢幕及跨環境操作。

## King Demo 操作

在測試環境從 Service 或 Route 開啟 Plugins，選取 king-demo，在 View Advanced Parameters 展開 message 與 labels。只使用測試值。正式標記的測試環境會先顯示預覽。取消後重新開啟原資源，確認沒有新增實例。此範例不支援 Consumer。

## 增加下一個端點

1. 在 backend/gateway/read.go 限定方法、路徑與參數，read_projection.go 限定可回傳欄位。於 backend/cmd/king/main.go 加入環境開關及能力，同步 backend/auth/oidc.go 的登入返回路徑。
2. 在 src/extensions/resources 新增資料轉換器並註冊。以 registry.spec.ts 驗證路由衝突、缺少權限與回應格式不符。
3. 新外掛先核對實際 schema 和作用域。在後端同步讀取投影、write_fields.go 允許欄位及敏感欄位保存規則。用測試 Gateway 走新增、局部修改、重讀、刪除，再決定是否需要專用表單。

## 官方介面的整合點

| 接點 | 修改範圍 | 必須證明 |
| --- | --- | --- |
| `src/main.ts`、`src/config.ts` | 在載入應用前取得環境與完整代理 URL | 缺少合法目標時不建立 API client |
| `src/services/apiService.ts`、`src/registerGlobalComponents.ts` | 應用與表單共用管理請求處理 | 讀寫、錯誤、分頁、CSRF 與確認行為一致 |
| `src/composables/useBaseGeneralConfig.ts` | 官方實體套件另取 apiBaseUrl，逐元件盤點傳輸方式 | 官方元件內部請求也受控。只替換全域 Axios 不算通過 |
| `src/App.vue`、`src/router.ts` | 側欄與路由合併同一份可見擴充，直接導頁也檢查 | 不重排既有導覽，重複路由在建置測試失敗 |
| `src/pages/plugins/Select.vue`、`Form.vue` | 保留原生選擇器，依 pluginType 分派必要的特例 | 既有表單、新增、編輯、取消、返回與作用範圍均一致 |

**B1 的關鍵調查**　逐項收集成功、取消、驗證錯誤與直接切換開關的網路紀錄。優先採官方元件提供的請求注入或提交事件。若元件封裝內部請求，先做最小轉接元件，必要時改用本地表單包裝同一組 Kongponents。無法在送出前插入預覽與 CSRF 的操作維持唯讀，禁止為了相容而讓代理跳過檢查。

## 註冊契約

```mermaid
flowchart LR
  R["resources 新資源"] --> T["registry.ts 建置驗證"]
  P["plugins 專用表單"] --> T
  N["navigation 導覽"] --> T
  T --> F{"當前環境有能力？"}
  F -->|否| H["關閉入口與路由"]
  F -->|是| U["官方版面與表單"]
  U --> B["BFF 獨立核對操作政策"]
```

| 模組 | 必填資訊 | 測試與責任 |
| --- | --- | --- |
| `src/extensions/resources/<key>.ts` | 唯一 key、來源、路由名稱、路徑、標題、讀取能力與 read 函式 | 各有獨立查詢、欄位驗證、錯誤與分頁測試 |
| `src/extensions/registry.ts`、`src/App.vue`、`src/router.ts` | 由同一份資源註冊資料建立側欄及路由，依讀取能力開放 | 避免孤立選單、重名與無權限深層連結 |
| `src/extensions/plugins/<pluginType>.ts` | Gateway 外掛名稱、文件連結、可選的專用表單 | 名稱須匹配已載入類型，未支援的結構不得覆寫 |
| `src/extensions/session.ts`、`confirmation.ts` | 工作階段、能力查詢、變更確認及結果不明提示 | 禁止直接建立指向 Admin API 的網路連線 |
| BFF 操作政策 | 獨立登錄方法、路徑、能力、schema、敏感欄位、父層限制、現況讀取與差異策略 | 依[代理規格](../api/proxy.md)實施，拒絕前端自行擴權 |

以 `services.write` 為例，前端只有在環境回傳此能力時開啟編輯。伺服器另驗證該方法、路徑及資料內容。只有讀取能力時保留清單及詳細頁，隱藏寫入按鈕並阻擋編輯路由。相同能力不得讓其他未登錄路徑自動開放。

目前只讀資源範例為 status 與 king-demo/info。官方外掛選單使用 BFF 根資訊的 plugins.available_on_server，與 GET /plugins/enabled 共用 manageablePlugins，取實際載入與 writeConfigs 的交集。單加前端註冊不會取得寫入權限。新版本須核對 supportedGateway、readConfigKeys、writeConfigs 與實際 schema，另測機密保存和未支援情境。

## 兩條交付路徑

1. **新 Admin API**　取得官方或公司端點的版本、去敏樣本和錯誤格式。先補合約測試和 BFF 政策，驗證查詢，再接清單、詳細頁與導覽。新增寫入前要能預覽、識別目標並稽核。發布時先上相容 BFF，再啟用 UI。回退先停能力，避免仍開著的舊分頁送出。
2. **公司外掛**　先查根資訊和 schema，以未修改的 PluginForm 測試。只缺文件或說明就補 metadata。需要跨欄驗證、動態選項或專用編輯器時才註冊表單。沿用全域、Service、Route、Consumer 的合法範圍，已從父資源進入時固定該父層。關閉擴充後只有已驗證相容的 schema 能回到原生表單，其餘保持唯讀。

## 外掛資料往返

- 以實際 Gateway schema 為準，區分缺省、顯式 null、空陣列、false 與 0。編輯只送變更欄位，不以表單預設值回填未載入的資料。
- 隱藏機密採「保留／替換／清除」三態。清除僅限 schema 與端點允許，替換值僅存在本次操作，結束後清掉。無法安全保留原值時停止送出。
- 測試同名外掛的多個實例、不同父資源、版本升級後新增必填欄位及無法識別的 enum。比較儲存前後實際 Gateway 結果，不將完整設定寫進證據。
- 每個擴充附上版本範圍、測試資料、支援操作、停用方式與責任人。沒有實際公司案例時只交付測試替身，禁止宣稱已驗證相容。
