# King B7–B10 實作與放行

以 7eb5907 作為回退基準。每批在獨立工作樹分工，合流後只驗證該批新增的風險。完整雙環境測試留在最後。沿用原版導覽與原生表單，管理庫角色維持 Administrator。

| 批次 | 分工與驗收 |
| --- | --- |
| B7 操作相容性 | 前端開放 Consumer 唯讀列表與詳細頁，整理不支援的操作入口。整合端實測原版表單寫入與回讀，記錄功能差異 |
| B8 擴充 | 前後端同步外掛支援範圍與實際載入狀態，加入額外官方外掛與唯讀管理端點，以本機 Gateway 驗證 |
| B9 最小權限 | 依環境縮小可寫資源，前端能力和後端預覽、正式提交使用一致規則。補跨執行個體競爭及失敗驗證 |
| B10 發行準備 | 維運提供隔離還原演練及私有 CI 驗證，整合端跑完整測試並更新部署與回退紀錄 |

公司 OIDC、公司外掛及特定新版契約、實際 HA、私有倉庫與正式發行仍依[既有放行條件](plan.md)辦理。未提供的公司設定不得以本機結果替代。

## 2026-12-13 本機交付結果

七個 Herdr 任務使用獨立工作樹。受測應用程式 8dba01c，部署及測試工作流程 9954ce0。原版 Manager v3.9.0.0，Gateway OSS 3.9.5，PostgreSQL 16.11，管理庫結構維持 001_management。

| 批次 | 本機證據 | 仍有限制的操作 |
| --- | --- | --- |
| B7 · beb53a6、208920a、f883bd5 | Chromium、WebKit 可開啟 Consumer 清單和詳細頁，新增頁回 404。Chromium 實際建立和編輯 Service，保留 9443 及原路徑，再建立關聯 Route 並核對方法。清單切換啟用狀態只送 enabled | Consumer 不顯示 custom_id 或憑證，不可寫。清理走 BFF，仍須逐頁補驗清單操作、進階表單與 UI 刪除流程 |
| B8 · 5179c1b、252eb2c | 原版選單顯示 CORS，阻擋 key-auth 新增深層連結。實際 CORS 新增、重讀及刪除成功。新增 [GET /plugins/enabled](../api/proxy.md) 供查詢 | 寫入限 basic-auth、rate-limiting、cors、king-demo 的允許欄位，版本不符時唯讀。公司專用外掛與新版端點仍需實際契約 |
| B9 · e21bef9、8dba01c | DEV 限 Service、Route，透過 Service 建立外掛回 403。兩個獨立連線池同時確認只成功一次，撤權後再授權無法使用舊預覽。取代原本循序重送的重複驗證 | 依環境與資源限縮 Administrator，不新增使用者角色。多連線測試未涵蓋跨主機故障切換 |
| B10 · 11f7049、9954ce0 | 隔離 pg_dump、pg_restore 還原管理員、環境及稽核紀錄，清除舊登入、工作階段及預覽。兩映像在暫存網路驗證健康檢查、401、302、關閉寫入重啟 | 私有 CI 已解析 YAML，未在公司環境執行。金鑰輪替、前版映像切換、公司備份與還原目標須另驗 |

### 重現與維運

- 依[根目錄說明](../../README.md)建置。pnpm lint、前端建置、Go 測試、唯讀及完整整合皆通過。完整案例共 18 筆變更配對成功，含模擬 PROD 的 13 筆操作及 DEV 表單與清理的 5 筆。只使用本機測試 IdP 與隔離資料。
- [私有 CI](../../.github/workflows/king-integration.yml)包含四個擴充與受限導覽案例，本機均通過。只在公司自有、非 fork 的私有 GitHub 儲存庫預設分支手動執行，沒有推送映像或部署步驟。
- 單獨演練還原可從根目錄執行 `bash deploy/local/recovery.sh`，需 Docker、Go 1.25、OpenSSL。預期顯示 PASS pg_restore，結束自動移除臨時容器。腳本只操作自行建立的測試資料。
- 本機候選映像 king-ui:local-b10（190ca2487edd）、king-bff:local-b10（3c51553b2205）。上線前依[部署手冊](../../deploy/release/README.md)審查寫入清單、映像來源及回復程序。緊急停寫須清空 KING_WRITE_ENVIRONMENTS 並重建全部 BFF。
