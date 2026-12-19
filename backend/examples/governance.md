# King 治理開關

沿用原有 OIDC、資料庫與連線機密設定。在 `backend/` 執行 `go run ./cmd/king-db migrate` 套用 006，保留 004、005 編號。先用既有匯入流程建立初始管理者與至少一個啟用環境。[治理政策範例](governance.json) 對應 [初始資料](bootstrap.json)。

- BFF 與匯入帳號需能讀取 `session_grant`。治理開啟時 BFF 另需對 `environment`、`grant_binding` 有 SELECT、INSERT、UPDATE，對 `king_group_rule` 有 SELECT、INSERT、DELETE。沿用既有工作階段、預覽與稽核權限。
- 將 `KING_GOVERNANCE_POLICY` 指向部署端唯讀的政策檔。只有 `KING_GOVERNANCE_ENABLED=true` 才啟用治理與群組登入。所有副本使用相同設定。關閉並重新啟動會撤銷含核准群組的舊工作階段，既有個人授權仍保留。
- `issuer` 須符合 `KING_OIDC_ISSUER`。`managers` 填 OIDC subject，且必須在入口環境持有直接 Administrator 授權。一般環境管理員與群組成員不會自動取得治理權。
- `targets` 每個 slug 的連線、版次與 `production` 必須與既有資料一致。`subjects` 限已匯入的使用者。`groups` 精確比對已驗證 ID token 的字串陣列 `groups`，需由 IdP 在登入時提供。IdP 成員異動在下一次登入或工作階段到期時生效。King 內撤銷映射立即生效。縮減可管理的個人名單前，應先撤銷不再需要的個人授權。
- 開啟入口環境的 **King governance**。新環境先建立為停用，再授予直接管理員、啟用。每次變更先預覽，120 秒內確認一次。稽核在操作入口環境依請求編號查詢。此功能只更新 King 資料庫，不呼叫 Kong 管理 API。

以 `E=/api/environments/{env}` 為入口。GET `E/governance` 讀取核准清單，POST `E/governance/previews` 取得預覽，POST `E/governance` 送相同 JSON 與 `X-King-Preview`。兩次 POST 皆需原有同源與 CSRF 驗證。環境使用 `kind=environment`、`slug`、`displayName`、`enabled`。群組或個人使用 `kind=group` 或 `kind=person`、`slug`、清單中的 `id` 和 `enabled`。
