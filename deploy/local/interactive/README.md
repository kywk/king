# King 本機互動測試站

使用 Docker Compose 專案 `king-local`，提供可持續操作的測試環境。Gateway 版本及 F1 測試資料沿用 [B1 實驗室](../README.md)，各套 PostgreSQL 資料卷及 Docker 網路獨立。King UI 與 Go BFF 依[既有發行 Dockerfile](../../release/README.md)建置。

OSS 互動站在 [Compose 設定](compose.yaml) 的 `KING_WRITE_RESOURCES` 為 DEV 與模擬 PROD 各自明列 `services`、`routes`、`plugins`、`consumers`、`upstreams`、`targets`。一般 Consumer 的憑證與 ACL 寫入沿用 `consumers`，仍須通過外掛與 schema 檢查。模擬 PROD 寫入須先預覽再確認。預設不開放 TLS、金鑰、Vault、Enterprise 或治理操作。

## 啟動及使用

需 Docker Engine（OrbStack 或 Docker Desktop）、Compose（支援 `up --wait` 及 `healthcheck.start_interval`）、Python 3.9 以上、OpenSSL 及約 4 GB Docker 記憶體。首次需下載指定映像與鎖定的前端及 Go 相依套件。從儲存庫根目錄執行。

```sh
python3 deploy/local/interactive/run.py up
python3 deploy/local/interactive/run.py status
```

`up` 依序建置 UI/BFF、等待基礎服務、同步 LDAP 測試使用者與群組、遷移管理庫、匯入授權及測資，再啟動 BFF。完成時兩套 Gateway、King BFF/UI、LLDAP 與各 PostgreSQL 顯示 healthy，Keycloak 及 echo 顯示 running。Gateway 遷移工作退出碼 0 屬正常狀態。首次初始化的設定與帳密位於 `~/.local/state/king-local/`，目錄權限為 0700。

| 服務 | 本機位址 |
| --- | --- |
| King | [https://127.0.0.1:19444](https://127.0.0.1:19444) |
| Keycloak 管理介面 | [https://127.0.0.1:19444/idp/admin/](https://127.0.0.1:19444/idp/admin/) |
| LLDAP 管理介面 | [http://127.0.0.1:19170](http://127.0.0.1:19170) |
| LDAP | `ldap://127.0.0.1:13890` |
| DEV Kong Admin API | [http://127.0.0.1:19001](http://127.0.0.1:19001) |
| DEV Kong Proxy | [http://127.0.0.1:19000/orders](http://127.0.0.1:19000/orders) |
| 模擬 PROD Kong Admin API | [http://127.0.0.1:29001](http://127.0.0.1:29001) |
| 模擬 PROD Kong Proxy | [http://127.0.0.1:29000/orders](http://127.0.0.1:29000/orders) |

所有發布埠均綁定 127.0.0.1。King 使用專屬自簽 TLS 憑證，瀏覽器初次開啟時需接受該本機站台的憑證提示。BFF 信任專屬憑證。兩套 Kong Proxy 的 `/orders` 皆應回傳 `{"upstream":"king-local"}`。Admin API 供本機 QA 直接核對實際 Gateway 狀態。

## LDAP 與 OIDC

選用 [LLDAP v0.6.3](https://github.com/lldap/lldap/releases/tag/v0.6.3) 作為輕量開源 LDAP 目錄，包含使用者與群組管理介面。[Keycloak 26.0.8](https://github.com/keycloak/keycloak/releases/tag/26.0.8) 透過 [LDAP federation](https://github.com/lldap/lldap/blob/main/example_configs/keycloak.md) 驗證目錄密碼，再以 OIDC 授權碼流程及 PKCE 向 King 登入。

- LDAP Base DN 為 `dc=king,dc=test`，使用者位於 `ou=people`，群組位於 `ou=groups`。
- Keycloak realm 為 `king`，OIDC issuer 為 `https://127.0.0.1:19444/idp/realms/king`。用戶端 `king-local` 使用精確回呼 `/auth/callback`。
- Keycloak 使用唯讀 LDAP federation，連線帳號 `king-bind` 屬 `lldap_strict_readonly` 群組。King 根據 issuer 與 Keycloak 的 subject，以自身管理庫授權。
- UI 與 BFF 共用容器網路命名空間。同源 HTTPS 入口轉送 OIDC 與 BFF 請求。BFF 經僅在容器內可達的 loopback Admin API 代理連線各 Gateway。

所有初始測試密碼皆隨機產生，見 `~/.local/state/king-local/accounts.json`。使用 LLDAP 管理介面可新增使用者、群組與修改密碼，King 管理授權依 [管理庫程序](../../../backend/README.md#遷移與首位管理員) 以 IdP subject 匯入。LDAP 群組同步與 King 環境授權各有資料來源。

| 帳號 | 初始權限 |
| --- | --- |
| `king-admin` | DEV、模擬 PROD 的 Administrator |
| `king-dev` | DEV 的 Administrator |
| `king-guest` | 有效 LDAP 身分，無 King 環境授權 |
| `admin` | LLDAP 管理員 |
| `local-admin` | Keycloak 管理員 |

## 日常開發與停止

重新建置前端或 BFF 時執行 `up`。若使用已建置的映像，執行 `up --no-build`。初始導入完成後，重新啟動保留操作中的 Gateway 資源及管理庫權限。

```sh
python3 deploy/local/interactive/run.py stop
python3 deploy/local/interactive/run.py up --no-build
python3 deploy/local/interactive/run.py down
```

`stop` 停止容器並保留容器及資料卷。`down` 移除本專案容器與網路，保留具名資料卷、映像及初始帳密。從同一工作樹重新執行 `up` 即可啟動。本機 `king-local` 與 `king-b1-dev`、`king-b1-prod` 的一次性回歸測試站使用不同埠及資料卷。

## 瀏覽器驗收

驗收腳本 [king-ldap.mjs](../../../tests/playwright/king-ldap.mjs) 使用專屬測試站及獨立瀏覽器工作階段。從儲存庫根目錄使用 Node.js 22（含 Corepack）、pnpm 9.9.0 及鎖定的 Playwright 1.49.0。macOS 已安裝 Google Chrome 時，可依以下方式使用 Chrome 與下載的 WebKit。

```sh
COREPACK_HOME=/tmp/king-local-corepack COREPACK_ENABLE_AUTO_PIN=0 corepack pnpm@9.9.0 --dir tests/playwright install --frozen-lockfile --store-dir /tmp/king-local-pnpm-store
PLAYWRIGHT_BROWSERS_PATH=/tmp/king-local-browsers PLAYWRIGHT_DOWNLOAD_CONNECTION_TIMEOUT=120000 PLAYWRIGHT_SKIP_BROWSER_GC=1 node tests/playwright/node_modules/@playwright/test/cli.js install webkit
KING_SMOKE_CHROME=1 PLAYWRIGHT_BROWSERS_PATH=/tmp/king-local-browsers node tests/playwright/king-ldap.mjs
```

也可安裝 Playwright 自帶的 `chromium webkit`，執行時省略 `KING_SMOKE_CHROME`。腳本驗證真實 LDAP 登入及拒絕、DEV/PROD 授權隔離、透過前端操作 Service、Route、Plugin、直接 Admin API 重讀、Proxy 行為、模擬 PROD 確認及登出。每次建立獨立測資並於結束後清理，截圖保存於 Git 已忽略的 `test-results/king-ldap/`。

## 2026-12-19 本機實測

macOS arm64、OrbStack Docker Engine 29.8.2、Compose 5.5.0、Python 3.13.14，UI 映像以 Node.js 18.20.4、pnpm 9.9.0 及凍結鎖檔完成建置。驗收使用本機 Chrome 159.0.8154.113、Playwright 1.49.0 的 WebKit 18.2 與 Node.js 22.23.1。

| 驗收項目 | 結果 |
| --- | --- |
| `up`、`up --no-build`、`status` | 通過，重新建置後保留 Gateway 測資及管理庫 |
| LDAP bind、群組與 Keycloak federation | `king-admin`、`king-dev` 群組同步成功 |
| LDAP 登入及授權 | 正確帳密可登入，錯誤密碼及無授權身分遭拒絕，DEV 身分無法存取模擬 PROD |
| King 瀏覽器與 Gateway | Chrome、WebKit 均完成 Service/Route/Plugin 操作及 PROD 確認和刪除，兩邊同 ID 測資隔離 |
| Proxy | Basic Auth 啟用及刪除時實際回應 200、401、200 |
| 稽核與清理 | 每輪雙瀏覽器 18 筆異動有成對成功事件，重建前後共 36 筆。各 Gateway 保留 101 個 Service、1 個 Route、1 個 Consumer，無殘留測試 Plugin |
| 操作介面 | 兩個瀏覽器均顯示完整清單、可切換環境，三個工作階段控制項高度均為 32 px |
