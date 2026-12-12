# King 後端與管理庫

Go module `king/backend` 使用 pgx/v5。只連獨立 PostgreSQL 管理庫。對照[資料模型](../docs/architecture/data.md)與[維運程序](../docs/operations.md)。本頁說明 store 與 cmd/king-db。HTTP 服務由 [cmd/king](cmd/king/main.go) 啟動，負責[登入](auth/README.md)與[Gateway 代理](../docs/api/proxy.md)。

## 安裝與測試

安裝 Go 1.25 以上與 PostgreSQL 16，從 `backend/` 執行。Go 會依 go.mod 與 go.sum 取得相依套件。實測使用 Go 1.27.5、PostgreSQL 16 Alpine。若 shell 的 GOROOT 指向其他版本，請在該次命令前加 `env -u GOROOT`。

```sh
go test ./... -count=1
```

透過環境注入 `KING_TEST_DATABASE_URL` 指向隔離測試庫，帳號要能建立 schema。測試自行建立、移除專屬 schema，預期 store 顯示 ok。未設定時只跑離線測試並略過資料庫案例。

## 遷移與首位管理員

1. 設定 `KING_DATABASE_URL` 為管理庫 DSN，固定可信任的 search_path。以擁有該 schema 的遷移帳號跑 migrate。SQL 內嵌在執行檔，檔名依字典序套用，交易失敗會整批回滾。保留已發布檔案與 checksum，升級時新增編號檔。
2. 複製[核准政策](examples/policy.json)與[初始清單](examples/bootstrap.json)。政策由部署端獨立管理，issuer 必須和 OIDC 設定完全相同。用 IdP 提供的 sub 填入 principal 與 grant 的 subject。至少保留一位未停用且對啟用環境有 Administrator 授權的身分。維運人員另核對 IdP 帳號可登入。
3. 改用匯入帳號的 DSN，由部署工作注入 `KING_IMPORT_ACTOR` 和各個 `KING_SECRET_*` 參照對應的非空值。清單只放變數名稱。每個啟用環境都要有同 slug、完整 origin 與機密參照的核准項目。origin 限 HTTP(S)，不含使用者資訊、路徑、查詢或片段。正式部署使用 HTTPS。
4. 以下路徑供隔離空庫試跑。正式環境請換成已審查的檔案，維持預覽與套用使用同一份不可變部署產物。

```sh
go run ./cmd/king-db migrate
go run ./cmd/king-db validate examples/policy.json examples/bootstrap.json
go run ./cmd/king-db preview examples/policy.json examples/bootstrap.json
go run ./cmd/king-db apply examples/policy.json examples/bootstrap.json
```

migrate 成功時無輸出。範例驗證與預覽各顯示 3 項變更，首次套用 3 項，重跑 0 項。驗證和預覽會執行交易後回滾，需要寫入權限，PostgreSQL 序號可能跳號。差異中的索引從 0 開始。錯誤回傳非零退出碼，不輸出 DSN、明文機密或原始資料庫錯誤。

- 版號從 1 逐次加 1。最新同版且內容摘要相同可重跑，舊版、跳號或同版不同內容拒絕。摘要含 issuer 和解析後的完整清單，陣列順序有意義。
- 更新採部分清單，省略項目保留。列出的項目需給齊欄位。使用 disabled、enabled、revoked 明示變更。slug 是永久識別碼，換 slug 需停用舊項目並新增環境。既有 isProduction 改變須經部署審核，通過後以 `king-db -approve-production apply policy.json manifest.json` 執行。旗標只記述部署決定，審核權限由部署平台管控。
- 匯入會遞增已修改環境的 revision，清除失效預覽並撤銷已無授權的工作階段。單一環境撤權後，其他仍有權限的環境可繼續使用。不得快取正向授權。

## 執行身分

由維運建立不同的非超級使用者並授予 schema USAGE。遷移以外的帳號不得擁有資料表或繼承擁有者權限。以下為各身分所需資料表權限，依部署角色名稱配置。不要授予 PUBLIC 額外權限。

| 身分 | 權限 |
| --- | --- |
| 匯入 | principal、environment、grant_binding 可 SELECT、INSERT、UPDATE，active_grant 可 SELECT，import_history 可 SELECT、INSERT，session 可 SELECT、UPDATE，preview 可 SELECT、DELETE |
| BFF | principal、environment、active_grant 可 SELECT，login_transaction、preview 可 SELECT、INSERT、DELETE，preview 另可 UPDATE used_at，session、preference 可 SELECT、INSERT、UPDATE |
| 寫入與結果紀錄 | audit_event 可 INSERT 及 SELECT 結果關聯所需欄位 request_id、principal_id、environment_id、revision、action、resource_id、phase、outcome。禁止 UPDATE、DELETE、TRUNCATE |
| 稽核與對帳 | 受限查閱帳號可 SELECT audit_event，人工結案另需 INSERT |

## 下波 Go 介面

匯入 `king/backend/store`，服務啟動時以 `store.Open(ctx, dsn)` 建立共用連線池，結束時 Close。Open 採延遲連線。以下方法第一個參數皆為 context.Context。錯誤使用 errors.Is 判斷，未分類的資料庫錯誤一律拒絕操作，不得將原始錯誤回傳瀏覽器。

### B2 登入與偏好

- `SaveLogin(ctx, Login)` 接收 32 bytes 的 StateHash、BrowserBinding、NonceHash、已加密的 ProtectedVerifier、已核准的 ReturnPath 和 ExpiresAt。`TakeLogin(ctx, stateHash, binding)` 一次取出 nonce 摘要、密文、路徑及到期時間。失效或重播回 ErrLogin。OIDC 層負責瀏覽器綁定、加解密、PKCE 與驗證 token。
- `CreateSession(ctx, issuer, subject, tokenHash, csrfRef, expires)` 僅接受已有有效授權的身分。tokenHash 是 Cookie 的 32 bytes 摘要，csrfRef 是用於金鑰導出的參照，禁止傳入 Cookie 或 CSRF 明文。`Session(ctx, tokenHash)` 更新 last_seen 並回傳內部 Session。自行組裝 DTO，PrincipalID 轉字串，角色固定 Administrator，CSRF 值由服務產生。
- `SetPageSize(ctx, tokenHash, size)` 限 10、25、50、100，預設 25。API 層拒絕多餘欄位。`Logout(ctx, tokenHash)` 同步撤銷未使用預覽。`CleanupExpired(ctx)` 只清理過期登入交易與預覽。
- ErrUnauthorized 對應失效工作階段，ErrForbidden 表示未授權，ErrPageSize 表示頁長不合法。

### B3 目錄與代理

通過 Session 後呼叫 `Environments(ctx, tokenHash)` 取得授權目錄，能力清單由代理補上。每次代理以 `Target(ctx, tokenHash, slug)` 重新查授權，取回 TargetAccess 的 ID、Revision、BaseURL、SecretRef。內部欄位不序列化。查無目標或未授權均回 ErrForbidden，禁止回退到其他環境。

### B4 寫入與對帳

1. 以 TokenHash、Slug、Revision 建立 Write。正式環境呼叫 `SavePreview(ctx, write, proof)` 取得資料庫時間加 120 秒的到期時間。Proof 的 IDHash、RequestMAC、BeforeMAC 各 32 bytes，另帶 KeyVersion。呼叫端負責金鑰版本、正規化、HMAC、現況查核與確認流程。
2. `WithResourceLock(ctx, key, fn)` 要求有期限的 context。key 包含環境與正規實體識別，別名必須解析到同一鍵。使用獨立 PostgreSQL 連線，需直連或 session pooling。限制併發數，回呼內所有 I/O 都要遵守期限。
3. 鎖內重讀現況，重算摘要後呼叫 `BeginWrite(ctx, write, proofPtr, intent)`。一般環境傳 nil。Intent 只傳伺服器產生的 RequestID、固定 Action 與去敏 ResourceID。ErrConflict 代表版本或預覽不符。只有 nil 才能發送一次上游請求，此時交易已提交。
4. `RecordResult(ctx, requestID, outcome)` 追加 succeeded、failed 或 unknown。結果落庫失敗按 unknown 處理，禁止自動重送。使用 `Audit(ctx, requestID)`、`EnvironmentAudit(ctx, environmentID, start, end)`（左閉右開）或 `Unresolved(ctx, maxRequestDuration)` 查核。人工讀回後以 `Reconcile(ctx, requestID, outcome)` 補登 succeeded 或 failed。非法狀態轉換回 ErrOutcome。
