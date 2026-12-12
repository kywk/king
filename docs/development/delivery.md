# King B1–B6 本機交付紀錄

後續功能與驗收結果見 [B7–B10](next.md)。以下保留本批當時的測試範圍與映像。

2026-12-13 · **本機整合通過，待公司驗收** · [快速重跑](../../README.md) · [原訂驗收案例](acceptance.md)

上游為 Kong Manager OSS v3.9.0.0（3430b0b），B0 文件 f16b0e4。受測程式 9bef259，整合測試 7f3824b。沿用兩份 pnpm 鎖檔，管理庫版本 001_management。13 個任務分支依相依關係分次整合，平行開發的介面與後端合流後，才以真實 Gateway 驗證跨層操作。

| 批次與主要整合點 | 已執行的驗證及結果 | 適用範圍與限制 |
| --- | --- | --- |
| B1 · ffb7f26 | 官方 Node 18.20.4、pnpm 9.9.0 安裝、lint、建置成功。兩套 Kong OSS 3.9.5、PostgreSQL 16.11，同 ID 不同資料。Chromium、WebKit 走原版分頁、篩選、表單與取消 | [基線腳本](../../tests/playwright/king-baseline.mjs)只接受原版 dist 及本機 F1，產物在 test-results/baseline，需另存後再跑其他 Playwright 工作 |
| B2 · 720dcc2、a5f7513 | 空庫遷移、身分及授權匯入。測試 OIDC 登入、回呼重用拒絕、CSRF、偏好及登出通過 | [測試 IdP](../../tests/identity/README.md) 只在本機使用。公司 issuer、帳號對應及撤權待 IAM 驗證 |
| B3 · 1ecb189、2a6638e | 雙分頁分別讀到 dev.example.test、prod.example.test。重新登入回到指定 Service，50 筆切換到 25 筆後可翻頁。兩個瀏覽器同列控制項均為 32px。唯讀模式直接 PATCH 回 403 | 分頁改由整合測試涵蓋，模擬測試只保留受限能力與直接開啟新增頁。內網 TLS、延遲回應及完整導覽回歸仍需驗收 |
| B4 · beafb5d、593b4ed、a5f7513 | 模擬 PROD 未預覽回 428，重用確認回 409。UI 取消後查無 Service。BFF 完成 Service、Route、Service 下 king-demo、Route 下 basic-auth 的變更與反向刪除，共 11 個 request_id 均有意圖和成功結果 | API 關聯流程與瀏覽器取消分開驗證。尚未逐一實測所有官方清單、詳細頁寫入入口、跨副本故障與重送情境 |
| B5 · 2a6638e、a5f7513 | 實際載入 Lua king-demo 1.0.0，兩個瀏覽器讀取 /status、/king-demo/info 並展開原生進階表單。局部修改 message 後重讀，labels 及未送出的 token 保留，回應不含 token。三個註冊及投影測試通過 | /status 是官方 API 接點示範。公司新端點、真實外掛 schema、特殊表單、敏感欄位對照與相容版本待提供 |
| B6 · a21e54d、9bef259 | 兩映像建置、管理庫遷移、健康檢查、代理未登入 401、登入 302 通過。重建 BFF 並清空寫入名單後重驗通過。已執行本機上游月報與安全差異檢查 | 此次僅演練設定回退。尚無前版發行映像，未執行公司備份還原、正式金鑰輪替、未知結果人工結案、發行或定時排程 |

## 交付與放行

- 本機映像 king-ui:local-b6 的 ID 前綴為 834dc1f16a9d，king-bff:local-b6 為 c10ab3ca290d。更新隨附的外掛操作說明並重建後，最終映像已通過啟動與停寫重啟檢查。這些是本機識別碼，發行須另存私有倉庫摘要。
- [後端寫入規則](../../backend/gateway/write_fields.go)限定具名 Service、Route 與外掛的允許欄位。basic-auth、rate-limiting 及 king-demo 僅支援已登錄的設定。Consumer 不開放寫入。後端每次寫入前確認 Gateway 3.9.5 與 postgres，清單能力僅供導覽判斷。相同 Gateway 位址的變更依序執行。
- QA 依[驗收矩陣](acceptance.md)補齊未覆蓋的 UI 和異常案例。IAM、平台與外掛負責人依[交付計畫](plan.md)驗證實際輸入。維運依[發行程序](../../deploy/release/README.md)完成版本、授權、弱點、備份與回復審查後才能開放公司寫入。
- 保留官方 Git 歷史。尚未設定公司 origin，未推送。私有 Git 就緒後按[上游維護流程](../../scripts/upstream/README.md)啟用報告，所有更新需人工審查。
