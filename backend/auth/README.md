# King BFF 身分驗證

使用 Go 1.25 以上。先依[管理庫說明](../README.md)遷移並匯入 Administrator，issuer 與 sub 須和測試 IdP 相符。IdP 登錄機密用戶端、授權碼流程、PKCE S256 及完整回呼網址 `https://127.0.0.1:19443/auth/callback`。

## 本機啟動

從 `backend/` 執行。另由執行環境注入 BFF 帳號的 `KING_DATABASE_URL`、`KING_OIDC_CLIENT_SECRET` 及 `KING_KEY`（32 個隨機位元組編成 64 個十六進位字元）。各執行個體共用同一把金鑰。輪替會使舊 Cookie 與進行中的登入交易失效。

```sh
env -u GOROOT go test ./auth ./cmd/king
KING_ORIGIN=https://127.0.0.1:19443 \
KING_OIDC_ISSUER=http://127.0.0.1:19190 \
KING_OIDC_CLIENT_ID=king-local \
KING_LISTEN=127.0.0.1:19191 KING_LOCAL=true \
env -u GOROOT go run ./cmd/king
```

預期 auth 測試通過，king 可編譯。啟動時執行 OIDC discovery，成功後監聽 HTTP。由前置 TLS 代理將同源 `/auth/` 與 `/api/` 轉到 BFF，保留 Origin、Cookie、Set-Cookie 與請求路徑，避免記錄回呼查詢字串與憑證。禁止從外網直連 BFF。僅 `KING_LOCAL=true` 允許 loopback HTTP issuer 與探索取得的 HTTP 端點。正式環境使用 HTTPS。

## 工作階段與回跳

- 可用 Go duration 設定 `KING_LOGIN_TTL`（預設 5m）、`KING_SESSION_TTL`（8h）與 `KING_IDLE_TTL`（30m）。每五分鐘清除過期登入交易與預覽。
- 登入使用一次性 state、瀏覽器綁定 Cookie、nonce 和 AES-GCM 加密的 PKCE verifier。同一瀏覽器新登入會取代上一筆登入綁定。
- `returnTo` 預設為環境選擇頁 `/`，另開放 `/{env}/` 及 uiPath 允許的 Services、Routes、Consumers（只讀）、Plugins 深層連結、status 與 king-demo/info。回呼重新查核目標授權，無法確認時回到選擇頁。
- Cookie 內含隨機識別碼與簽章保護的閒置期限。通過驗證後更新期限，資料庫以穩定的識別碼摘要檢查絕對期限、撤銷與有效授權。以 `GET /api/session` 取得 CSRF Token，變更需帶相同 Origin 與 `X-CSRF-Token`。登出撤銷本站工作階段及未使用預覽。

## Gateway 接點

在 [main.go](../cmd/king/main.go) 的 `auth.New(ctx, db, auth.Config{...})` 注入兩個欄位。

- `Gateway func(http.ResponseWriter, *http.Request, []byte, store.TargetAccess)` 接收原始請求、工作階段摘要與已授權目標。從 `w.Header().Get("X-Request-Id")` 取得請求 ID。涵蓋 `/api/environments/{env}/admin`、其子路徑及 `POST /api/environments/{env}/previews`。未注入回 404。
- `Capabilities func(store.Environment) []string` 提供各環境的能力。任一欄位未注入時目錄回傳空能力陣列。

Gateway 仍須依[代理契約](../../docs/api/proxy.md)檢查方法、路徑、參數與寫入條件，僅轉送核准標頭，保留 BFF 回應標頭。身分端點見 [OpenAPI](../../docs/api/openapi.yaml)。
