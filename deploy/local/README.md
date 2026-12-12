# King B1 本機雙環境

本機回歸使用 DEV 與模擬 PROD。依[快速驗證](../../README.md#king-快速驗證)執行，測試腳本自行啟動及關閉 IdP、BFF、暫存管理庫與 TLS 預覽站。完整案例預期 18 筆成功稽核配對。獨立備份還原演練請見[開發指南](../../DEVELOPMENT.md)。

安裝 Python 3.9 以上及含 Compose 的 Docker Desktop 或 OrbStack，啟動本機 Docker Engine。Compose 需支援 `up --wait` 和 `healthcheck.start_interval`。首次執行需能下載映像或已快取指定摘要。實測使用 Python 3.9.6、Compose v5.5.0。

## 啟動與驗證

從專案根目錄執行。兩套環境共用同一份 Compose 定義，各自建立網路及 PostgreSQL 16.11 資料卷。首次啟動會在本目錄產生 Git 已忽略的 `dev.local` 與 `prod.local` 隨機密碼檔。請在啟動時的工作樹管理這兩套環境，避免其他工作樹重用相同專案名稱。

```sh
python3 deploy/local/lab.py up
python3 deploy/local/lab.py check
```

`up` 等待資料庫就緒、執行遷移、啟動 Gateway、依固定 ID 寫入並檢查測資。`check` 只讀取版本、資料庫狀態及測資。成功時各列出一行 Kong 3.9.5 OK，失敗時結束碼非零。遷移容器成功退出屬正常狀態。

| Compose 專案 | Admin API | orders 的 host |
| --- | --- | --- |
| king-b1-dev | http://127.0.0.1:18001 | dev.example.test |
| king-b1-prod | http://127.0.0.1:28001 | prod.example.test |

僅供本機測試。Admin API 限主機回送位址，沒有登入保護。PostgreSQL 未發布連接埠，Gateway 的 Proxy 與內建 GUI 已關閉。T1-03 請將原版 Manager 的 `window.K_CONFIG.ADMIN_API_URL` 與測試工具的 `KM_TEST_API_URL` 指向同一列，勿沿用預設 8001。

## F1 測資與清理

依 [F1](../../docs/development/acceptance.md) 採用 DEV 與模擬 PROD 組合。兩邊都有 Service `orders`（`11111111-1111-4111-8111-111111111111`）、其 Route `orders-api`（`/orders`）、Consumer `alice` 和 100 個分頁用 Service（`sample-001` 至 `sample-100`）。外掛留給 QA 流程新增。

每個指令可指定 `dev` 或 `prod`，省略時處理兩套。`up` 保留額外資源。案例間以 `reset` 刪除所選專案的容器、網路和資料卷，再重建與載入測資。`down` 清除所選專案及其密碼檔，保留映像。

```sh
python3 deploy/local/lab.py reset dev
python3 deploy/local/lab.py down
```

## B5 隔離測試外掛

DEV 與模擬 PROD 以唯讀方式掛載 [king-demo](plugins/king-demo/)，並設定 `KONG_PLUGINS=bundled,king-demo`。環境載入外掛後，無須建立實例即可呼叫 Admin API 的 `GET /king-demo/info`，預期回傳 HTTP 200 與 `{"name":"king-demo","version":"1.0.0"}`。

可透過 `GET /schemas/plugins/king-demo` 檢查 [schema](plugins/king-demo/schema.lua)。實例可套用於全域、Service 或 Route，不支援 Consumer。`config.message` 是字串，預設為 `Hello from King`。`config.labels` 是有序字串陣列，預設為空陣列。

`config.token` 是選填的敏感字串，僅可使用假資料。外掛不記錄設定，資訊端點也不回傳設定。請勿假設 OSS 會加密儲存或遮罩 Admin API 的設定回應。此示範僅供 [B5 開發回歸](../../docs/development/acceptance.md)，公司外掛仍須另行驗收。
