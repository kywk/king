# King 開發交接

**2026-12-20**　[本機交付與驗收界線](delivery-replacement.md) · [OSS 逐項差異](parity-delta.md) · [外掛實測](t18-01-evidence.md) · [IAM 讀寫限制](../api/iam.md)

先看 [Wave 1 五種資源詳情與後續分工](wave1.md)。OSS 接續逐類驗外掛及回退，依[驗收矩陣](replacement-acceptance.md)留證。Enterprise 待授權非正式環境重驗 B19、B20 與工作區稽核。正式接管仍需 B21 的公司回退演練及核准。下文保留開工前快照。

> **2026-12-19 補充**　下文為 12 月 13 日交接快照。接手官方後臺還原工作請先看[操作缺口與優先順序](official-coverage.md)及[畫面與驗收證據](official-evidence.md)。本機互動站已補驗模擬 PROD 的 Service 確認建立與刪除，H1 仍有未驗情境。尚未放行公司上線。

**2026-12-13 · 可交付內部測試，尚未核准公司上線。** 接手基準為本機 `main` 的 `2a5b70e`，本次交接只修訂文件。應用程式受測版本為 `8dba01c`，CI 定義為 `9954ce0`。本機只有唯讀來源 `upstream`，尚無公司 `origin`。B1–B10 的工作樹、子代理和測試容器已清理，接手時沒有常駐測試站。

## 12 月 13 日交接快照與舊任務對照

目前以 [B11–B22 計畫](replacement-plan.md)的依賴順序為準。下列 H 編號保留原始驗收條件，交付時一起回填結果。

| 舊任務 | 接續批次 |
| --- | --- |
| H1 瀏覽器操作 | B11 重現及修復，B12–B13 回歸登入與核心操作 |
| H2 失敗處理 | B21 查核、結案與回退演練 |
| H3 公司登入與網路 | B12 驗證環境接入，B19 補工作區隔離 |
| H4 公司外掛與新 API | B18 外掛相容性，B22 客製擴充 |
| H5 私有發行 | B21 公司環境接管前驗證 |

### 原始交接順序

由 QA 和前端先接 **H1**。從乾淨的 main 建立工作分支，依[快速驗證](../../README.md#king-快速驗證)重建隔離環境。先看 [King 瀏覽器案例](../../tests/playwright/king-check.mjs) 的 checkForms、checkBrowser 及 checkChanges，再看 [B4-02、B4-05](acceptance.md)。目前 API 已能完成刪除，瀏覽器只測過取消正式變更，第一個缺口是使用者實際完成確認與刪除的流程。

1. 在模擬 PROD 用官方表單新增專屬測試 Service。核對預覽中的環境與差異，先取消並確認資源不存在，再重新預覽並確認建立。
2. 從清單或詳細頁開啟刪除。輸入錯誤 ID 時不得提交，輸入正確 ID 後確認一次，重讀應為 404。確認 DEV 同名目標未變。
3. 在 Chromium 與 WebKit 驗證。每次成功的異動都要有同一請求 ID 的 intent 與 result，取消不應有寫入。保留去敏證據，僅清理本案例建立的資源。若納入 all 套件，同步修改[稽核斷言](../../deploy/local/check.sh)與 README 的預期數量。
4. 再補 Route、Plugin 的清單與詳細頁入口、停用、離開未儲存表單、延遲回應及雙尺寸視覺回歸。沿用官方元件，僅修正能重現的差異。

## 後續任務與驗收

以下為建議交接順序，H2、H3、H4、H5 可與 H1 平行準備。每項完成時把版本、命令、去敏證據及未測範圍寫進新的交付紀錄。

| 任務 | 主責與必要輸入 | 完成條件 |
| --- | --- | --- |
| H2 失敗處理 | 後端與維運，可先在本機做。查閱 [store/write.go](../../backend/store/write.go)、[gateway/write.go](../../backend/gateway/write.go) | 依 B4-03、B4-04 以兩個 BFF 實例重現同一預覽並行確認、逾時和稽核落庫失敗。最多一次上游異動，結果不明時能按請求 ID 人工查核、補登且保留原事件。現有 Unresolved、Reconcile 是 Go 方法，尚無維運命令或管理頁 |
| H3 公司登入與網路 | IAM、平台提供測試 issuer、回呼登錄、初始管理員對應、非正式 Gateway 清單、憑證信任鏈與機密參照 | 依 [B2、B3](acceptance.md) 先唯讀驗證登入、未授權拒絕、撤權、雙分頁隔離及無法直連管理埠。公司機密僅由部署管道注入 |
| H4 公司外掛與新 API | API 負責人提供目標版本、方法、路徑、去敏請求回應、外掛版本、schema、作用域及敏感欄位清單 | 依[擴充指南](../architecture/extensions.md)與 B5-01、B5-02 驗證支援與拒絕路徑、局部更新保留未修改欄位及機密、重讀及刪除。確認相容後才調整版本與寫入規則 |
| H5 私有發行 | DevOps、資安確認私有儲存庫類型、映像庫、CI 權限、前版摘要、保留政策與復原目標 | 檢查 [CI 條件](../../.github/workflows/king-integration.yml)，目前限私有非 fork 的預設分支。執行整合、授權及弱點檢查，演練備份還原、金鑰輪替、停寫和前版映像回退。確認[上游差異報告](../../scripts/upstream/README.md)能產出再啟用排程 |

## 已驗證的邊界

- [B1–B6](delivery.md) 是歷史基線，[B7–B10](next.md) 是本次交接依據。完整測試在兩套本機 Gateway OSS 3.9.5、PostgreSQL 16.11 與測試 IdP 執行，18 筆異動有成對成功稽核。兩個資料庫連線池的測試不涵蓋跨主機容錯。
- 僅 Administrator。Service、Route、Plugin 支援有限欄位的新增、修改與刪除。Consumer 只讀，不管理憑證。可寫外掛限已載入的 basic-auth、rate-limiting、cors、king-demo。後者是範例。官方其他頁面的原始碼仍在，不能據此宣告已開放。
- [部署設定](../../deploy/release/README.md)預設唯讀。緊急停寫須先限制變更流量、清空 KING_WRITE_ENVIRONMENTS 並重建所有 BFF，確認直接寫入回 403。只清空 KING_WRITE_RESOURCES 會解除細項限制。結果不明時禁止自動重送。
- 公司放行依[維運手冊](../operations.md)循序進入非正式環境、UAT、PROD 唯讀及受限寫入。未完成驗收的能力保持關閉。公司環境驗證、推送及發行均未執行。
