# 管理資料與一致性

後續管理庫與範圍演進見[替代架構](replacement.md)。

King 的獨立 PostgreSQL 只存管理所需資訊。Kong 實體與完整外掛設定不複製進 King。以下為邏輯模型，實體欄位與索引以[遷移 001_management](../../backend/store/migrations/001_management.sql)為準。

```mermaid
erDiagram
  PRINCIPAL ||--o{ GRANT_BINDING : receives
  ENVIRONMENT ||--o{ GRANT_BINDING : scopes
  PRINCIPAL ||--o| PREFERENCE : owns
  PRINCIPAL ||--o{ SESSION : opens
  SESSION ||--o{ PREVIEW : binds
  ENVIRONMENT ||--o{ PREVIEW : targets
  ENVIRONMENT ||--o{ AUDIT_EVENT : identifies
  PRINCIPAL ||--o{ AUDIT_EVENT : performs
```

| 邏輯表 | 主鍵與核心欄位 | 約束與生命週期 |
| --- | --- | --- |
| principal | id、issuer、subject、display_name、disabled_at | issuer + subject 唯一，停用不刪歷史身分 |
| environment | id、slug、display_name、base_url、is_production、secret_ref、enabled、revision | slug 唯一且不可重用，僅接受已核准目標。正式旗標不得省略，目標或政策變更遞增 revision |
| grant_binding | principal_id、environment_id、role、revoked_at | 每組身分與環境最多一個生效角色，首版只接受 Administrator 授權 |
| preference | principal_id、page_size | 一人一筆，允許 10、25、50、100，缺省 25。不得影響其他使用者或授權 |
| login_transaction | state_hash、browser_binding、nonce_hash、protected_verifier、return_path、expires_at | 短效單次使用，verifier 加密保存，回呼成功或失效後清理 |
| session | id、token_hash、principal_id、csrf_secret_ref、last_seen、expires_at、revoked_at | Cookie 原值不落庫。以伺服器金鑰與工作階段隨機值導出 CSRF 值，登出撤銷相關預覽 |
| preview | id_hash、session_id、environment_id、revision、request_mac、before_mac、expires_at、used_at | 只保存帶密鑰摘要與金鑰版本，不保存完整請求或預覽值。產生後 120 秒失效 |
| audit_event | event_id、request_id、principal_id、environment_id、revision、action、resource_id、phase、outcome、occurred_at | 追加事件，保留目標快照識別，不依賴預覽存在。按請求編號及環境時間查詢，意圖每請求唯一 |

時間統一採 UTC 的 timestamptz。狀態事件以伺服器產生的請求 ID 關聯，角色與環境停用採軟刪除。使用者操作軌跡不記錄原始 Body、完整 URL、Cookie、token 或 API 金鑰。無法識別身分的登入拒絕以獨立安全日誌記錄，不強行關聯管理實體。

## 管理資料匯入

平台維運提交含環境、角色與機密參照的版本化清單。B2 提供驗證、預覽差異、套用三種模式，先驗證整份清單、目標允許範圍及首位管理員，再於單一交易內套用差異與匯入紀錄。以清單版本和內容摘要防止重播或覆蓋並行變更。重複匯入相同內容不產生重複授權。移除須明示停用或撤權，禁止因漏列而刪除。防止移除最後一位有效管理員，正式旗標變更需維運審查，既有預覽立即失效。

## 變更協定

1. **預覽**　伺服器以固定正規化規則對方法、相對路徑、允許的查詢參數、完整待送內容與政策版本計算 HMAC。物件鍵排序，陣列順序、null、缺省欄位和型別各自保留。拒絕重複鍵。對現況及作用範圍獨立計算摘要。回給 UI 的差異已遮蔽敏感值。
2. **提交**　重新查核工作階段、角色、環境 revision、目標與資料現況。正式操作以資料庫時間檢查到期，原子更新符合條件且未用的預覽。若更新筆數不為一則拒絕。在同一交易追加 intent，提交成功後才允許送出。禁止於開放的資料庫交易中等待 Gateway。
3. **結果**　收到確定結果後追加 succeeded 或 failed。超時、斷線或無法寫入結果時，回報 unknown。若連 unknown 都無法落庫，保留未結案 intent。對帳工作找出超過最大請求時間仍無結論的紀錄，人工按讀回結果補登 reconciled，保留原事件。禁止自動重送。查詢不到結果不能等同失敗。
4. **競爭與回復**　[寫入流程](../../backend/gateway/write.go)使用 Gateway 基底 URL 作為鎖鍵，[管理庫](../../backend/store/write.go)以專用連線持有 PostgreSQL 工作階段顧問鎖。共用管理庫的執行個體必須為同一 Gateway 配置相同位址，避免多個別名繞過互斥。管理庫還原後輪替工作階段與預覽金鑰，核對還原點以後的稽核缺口才開放寫入。

## 遷移與保留

先擴充相容欄位、回填並驗證，再於後續版本移除舊欄位。私有 CI 定義包含空庫遷移和隔離還原，前版升級、並行啟動及回退相容性仍待驗證。清除到期交易與預覽不得連帶刪除稽核事件。稽核資料由受限角色讀取，應用角色無刪改權限，保留期限與備份政策由公司核定。
