# Kong Manager OSS 支援現況與擴充評估

查核日期為 2026-12-13。已匯入官方原始碼並在兩套隔離的 Gateway OSS 3.9.5 完成[整合測試](development/delivery.md)。名詞見[詞彙表](../GLOSSARY.md)。

## 已確認的範圍

- [公司版本基準](adr/0001-maintain-manager-oss.md)採用 Manager v3.9.0.0。本機 `main` 為公司開發線，`upstream` 只供抓取。公司私有 Git 將使用 `origin`，目前尚未設定。首次推送前先審查上游的 `.github/workflows/` 與套件登錄設定。
- [管理寫入邊界](adr/0002-admin-write-boundary.md)限平台管理員經公司登入及受控代理管理 PostgreSQL 模式的 Gateway。介面只呼叫 Admin API，不持有資料庫帳密。
- 管理端點涵蓋官方新增功能和公司自行擴充的 API。公司外掛先管理已載入的實例，沿用官方表單，特殊欄位才客製。外掛安裝、升級與 Enterprise 功能移植均不在首版範圍。
- [管理介面獨立部署與 Go BFF](adr/0003-independent-manager-and-bff.md)支援多環境切換，持續顯示目標環境，正式環境寫入前須確認。
- [建置時註冊擴充](adr/0004-compiled-extensions.md)。官方 OSS 的導覽、版面、表單和操作流程是發行驗收基準。品牌、環境標示與必要的寫入確認可調整。
- 每月自動產生上游差異報告，安全修補優先處理。合併前須通過相容性測試及人工審查。這是維護規格，尚未啟用排程。

以下版本與程式結構屬上游調查。King 的管理 URL 由登入後的環境決定，Consumer 只讀，外掛選單另受後端支援清單限制。最新結果見[B7–B10](development/next.md)。

## 版本與支援邊界

- [官方 README](https://github.com/Kong/kong-manager#features) 標示 Gateway 3.4 以上隨附 Manager OSS。它直接使用 Admin API，無須另建管理介面資料庫。官方將它定位為本機測試工具，遠端部署須限制管理埠的存取。版本下限無法保證所有後續版本的表單相容性。
- 查核時 [Gateway OSS 最新正式版](https://github.com/Kong/kong/releases/tag/3.9.5) 的[建置設定](https://github.com/Kong/kong/blob/3.9.5/.requirements) 指定 [Manager v3.9.0.0](https://github.com/Kong/kong-manager/tree/v3.9.0.0)，提交為 `3430b0b56d335b570efbf30878bb7973c5ab22bd`，日期為 2024-12-05。
- [main 查核快照](https://github.com/Kong/kong-manager/commit/7fc03069f7dc036e52f7c20d8e2a501dabef0c33) 於 2026-12-11 仍有相依套件更新。與上述標籤相差 104 個檔案，包含 Pinia 2 → 4、entities-plugins 9.7.0 → 10.4.2。不能從更新頻率推論正式發版、修補時程或 Enterprise 合約保障。
- 上游採 [Apache-2.0](https://github.com/Kong/kong-manager/blob/v3.9.0.0/LICENSE)。保留授權與著作權聲明，散布前標示修改並檢查相依套件授權及 NOTICE。公司版本只取用 OSS 原始碼，品牌使用另查核。
- [DB-less](https://developer.konghq.com/gateway/db-less-mode/#kong-manager-compatibility) 的一般實體寫入會回傳 405，部分概覽統計也可能失準。即使有資料庫，若由 GitOps 控制設定，仍需指定唯一寫入來源。

## 以 v3.9.0.0 追蹤操作流程

以下檔案均相對於[上游原始碼](https://github.com/Kong/kong-manager/tree/v3.9.0.0/src)。這是 Vue 3、TypeScript、Vite 單頁應用。

| 位置 | 現有行為 | 擴充影響 |
| --- | --- | --- |
| `App.vue`、`router.ts` | AppLayout 側欄與 Vue Router 分開定義 | 新資源的選單和路由應共用同一能力判斷 |
| `stores/info.ts` | Pinia 讀取根端點，快取版本、模式與外掛資訊 | 若切換環境須清快取，資訊不足時禁止寫入 |
| `config.ts`、`services/apiService.ts` | 從 K_CONFIG 決定 Admin API 位址，Axios 提供通用請求 | 獨立部署需明確配置完整 URL，避免退回主機的 8001 或 8444 |
| `composables/useBaseGeneralConfig.ts` | 另將 apiBaseUrl 傳入官方實體元件，workspace 為空字串 | 只攔截 apiService 會漏掉元件請求，權限要在伺服器端執行 |
| `pages/plugins/Select.vue`、`Form.vue` | 官方 PluginSelect、PluginForm 接手清單及表單，依 pluginType 和實例 ID 操作 | 保留全域、Service、Route、Consumer 入口與儲存返回位置，依 schema 限制可選範圍 |

現成頁面涵蓋概覽、Services、Routes、Consumers、Plugins、Upstreams、憑證、SNI、Keys、Key Sets、Vaults。頁面存在不代表目標 Gateway 啟用所有能力。外掛表單明確關閉 Consumer Group，不能預設既有 Enterprise 工作區與角色會沿用。

### 公司外掛的原生支援

檢查 entities-plugins 的 [9.7.0 發行檔](https://unpkg.com/@kong-ui-public/entities-plugins@9.7.0/dist/entities-plugins.es.js) 與 [10.4.2 發行檔](https://unpkg.com/@kong-ui-public/entities-plugins@10.4.2/dist/entities-plugins.es.js)，兩者都從 `GET /` 的 `plugins.available_on_server` 取得名稱，未收錄的類型歸入 **Custom Plugins**。表單再讀取 `GET /schemas/plugins/{plugin}`。這表示外掛可被列出與設定，實際欄位是否完整支援仍需實測。若清單沒有出現公司外掛，先檢查 Gateway 是否載入、根端點回應與代理是否放行，再查前端。

## 後續設計

此頁保存上游調查。已定案的跨環境流程、開發順序及測試條件集中於[系統架構](architecture/system.md)、[實作計畫](development/plan.md)與[驗收案例](development/acceptance.md)。其他文件見[文件索引](README.md)。
