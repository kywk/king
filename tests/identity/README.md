# King 本機測試 IdP

僅供 T2-03 本機模擬。使用 Go 1.22 以上標準函式庫，從專案根目錄執行。啟動器須將同一份隨機測試機密注入 issuer 和 BFF，issuer 讀取 `KING_OIDC_CLIENT_SECRET`，缺值即停止。請勿使用公司憑證或記錄回呼網址、Cookie、Token。

```sh
go run tests/identity/issuer.go
```

預設自動登入 `king-admin`。在 BFF 以 `http://127.0.0.1:19190` 和 `king-admin` 配對管理員。測試未授權情境時，先停止 issuer，再執行下列指令。保留 `king-denied` 未授權，使用新的 Playwright browser context 發起登入，由 BFF 判斷是否拒絕。每次啟動都會重新產生 RSA 金鑰並清空授權碼，若 BFF 快取 JWKS，請一併重啟。

```sh
KING_TEST_SUB=king-denied go run tests/identity/issuer.go
```

## 串接介面

固定監聽 `127.0.0.1:19190`，issuer 為 `http://127.0.0.1:19190`。僅限本機測試設定允許此 HTTP issuer。

| 端點 | 行為 |
| --- | --- |
| GET `/.well-known/openid-configuration` | Discovery 與就緒檢查，預期 HTTP 200 |
| GET `/jwks` | RS256 公鑰 |
| GET `/authorize` | 傳入 `client_id=king-local`、`redirect_uri=https://127.0.0.1:19443/auth/callback`、`response_type=code`、含 `openid` 的 scope、state、nonce、code_challenge 與 `code_challenge_method=S256`。302 回傳原 state 及 60 秒內單次有效的 code |
| POST `/token` | 用 HTTP Basic 或表單傳 client_id 和 client_secret。以 URL 編碼表單傳 `grant_type=authorization_code`、code、相同 redirect_uri 和 code_verifier。回傳含原 nonce 的 ID Token（5 分鐘）與模擬 Bearer access token |

## 驗證

```sh
go test tests/identity/issuer.go tests/identity/issuer_test.go
```

預期顯示 `ok`。只驗證模擬 issuer，BFF、Playwright 與公司 IdP 整合尚未驗證。
