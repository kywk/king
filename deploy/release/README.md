# King 獨立部署

**發行狀態**　[B10](../../docs/development/next.md)已完成本機映像驗證和隔離還原。私有 CI 尚未在公司執行，本機映像 ID 不可充當公司 registry digest。放行前逐項核對[交接 H3–H5](../../docs/development/handoff.md)。

以下指令從儲存庫根目錄執行。需 Docker Engine、Compose v2.30 以上（支援 raw env_file）及受控的私有映像庫。部署端另備外部 TLS 入口、OIDC、獨立 PostgreSQL 管理庫和機密管理服務。此範本不啟動 Kong 或資料庫。

## 環境開關

BFF 預設唯讀。KING_WRITE_ENVIRONMENTS 僅填審核通過的環境 slug，半形逗號分隔且不留空白，例如 dev,uat。正式環境標記由管理庫決定，任何寫入仍要通過 Gateway 版本與資料庫模式檢查。緊急停寫先阻斷變更流量，清空此值並重建全部 BFF，驗證拒絕寫入後再開放唯讀。停寫不撤銷已完成的 Gateway 變更。

`KING_WRITE_RESOURCES` 未設定或留空時，已核准環境只沿用 `services`、`routes`、`plugins`。升級後新增的資源一律須逐環境明列。填值時清單會取代預設值，需保留的三類資源也要列入。無效格式會使 BFF 拒絕啟動。以下設定只准 DEV 改 Service、Route，UAT 改 Plugin。

```dotenv
KING_WRITE_ENVIRONMENTS=dev,uat
KING_WRITE_RESOURCES=dev:services,dev:routes,uat:plugins
```

例如從 Service 頁建立外掛仍需要 plugins.write。沒有核准的環境即使列在資源清單也不能寫入。停寫請清空 KING_WRITE_ENVIRONMENTS，單獨清空 KING_WRITE_RESOURCES 會恢復上述三類預設權限。

核准一般 Consumer 前，請確認 `consumers` 同時涵蓋其憑證與 ACL 寫入。只核准 `plugins` 無法寫入憑證。流量管理分別核准 `upstreams` 與 `targets`。預設不開放 TLS、金鑰、Vault、Enterprise 或治理操作。

KING_DEMO_ENVIRONMENTS 僅控制範例資訊頁與 GET /king-demo/info，未安裝測試外掛請留空。這個設定不安裝外掛，也不控制 /plugins 的寫入授權。

## 檢查與建置

只檢查範本可先執行下列指令。預期無輸出並回傳 0，不會拉取或建置映像檔。

```sh
docker compose -f deploy/release/compose.yaml --env-file deploy/release/release.env.example --profile migration config -q
```

依[同源啟動流程](../../docs/architecture/system.md)配置入口。在乾淨的 CI checkout 執行。由 CI 設定 `REGISTRY` 為公司私有專案路徑（不含協定和尾斜線）。任一步失敗即停止。

```sh
set -eu
test -z "$(git status --porcelain)"
rev=$(git rev-parse HEAD)
ui="${REGISTRY:?}/ui:$rev"
bff="$REGISTRY/bff:$rev"
docker build --pull -f deploy/release/Dockerfile.ui -t "$ui" .
docker build --pull -f deploy/release/Dockerfile.bff -t "$bff" .
docker run --rm --entrypoint nginx "$ui" -t
docker image inspect --format '{{.Config.User}}' "$ui" "$bff"
```

預期 nginx 設定有效，使用者依序為 `nginx`、`10001:10001`。UI 使用 Node 18.20.4、pnpm 9.9.0 與根鎖檔，根開發相依只留在建置階段，不另裝 tests/playwright、瀏覽器或複製 .npmrc。確認 dist 沒有 /__km_base__/ 或直連管理埠的設定。BFF 以 Go 1.25 建置 king 與含遷移 SQL 的 king-db。

由公司 CI 核對基底映像與工具版本、掃描來源和映像各層的機密、弱點與授權。通過後才推送兩個標籤到私有庫，記錄 registry 回傳的 manifest digest。各階段沿用同一組摘要，禁止以可移動標籤放行。

## 入口與設定

- 同機 TLS 入口只接受已核准的 HTTPS 主機名稱，原樣傳遞 Host（含非標準埠）、路徑與查詢至 `127.0.0.1:8080`。關閉入口快取、寫入重試及含查詢字串、Cookie、授權碼的日誌。nginx 只把 /auth、/api 及子路徑交給 bff:19191，其餘前端路由回到 index.html。禁止對外發布 BFF 和 Admin API。
- 依 [release.env.example](release.env.example) 建立庫外的 `/etc/king/candidate.env`，兩個映像值用 `私有庫/名稱@sha256:摘要`，KING_BFF_ENV 指向絕對路徑。保留前一組 `/etc/king/previous.env`，分別指向各自相容的設定。
- 由機密管理服務依 [bff.env.example](bff.env.example) 產生限部署帳號讀取的檔案。每行 KEY=value，值不加引號、不展開變數。KING_ORIGIN 填外部 HTTPS origin，無尾斜線，回呼為 `/auth/callback`。填入核准的 issuer、用戶端 ID 與密鑰、受限執行帳號的管理庫 DSN、32 隨機位元組編成的 64 位十六進位 KING_KEY，以及清單參照的每個 KING_SECRET_*。Compose 固定 KING_LISTEN=:19191。避免輸出完整 config、環境或容器 inspect。

## 遷移與發行

先完成管理庫備份與還原驗證，確認舊版支援新結構。依[維運手冊](../../docs/operations.md)限制入口、停寫並核對未決事件。下列函式固定同一 Compose 專案，部署 shell 不得有覆蓋設定檔的同名變數。

```sh
set -eu
king_compose() {
  docker compose -p king -f deploy/release/compose.yaml --env-file "$release" "$@"
}
release=/etc/king/candidate.env
king_compose --profile migration config -q
king_compose pull ui bff
```

在獨立遷移工作中沿用上述函式與候選設定，由平台僅對該工作注入遷移帳號的 KING_DATABASE_URL。確認指向管理庫後執行一次。

```sh
: "${KING_DATABASE_URL:?missing migration DSN}"
king_compose run --rm --no-deps -e KING_DATABASE_URL migrate
```

預期 king-db 無輸出且退出碼 0。失敗即停止，保留故障庫。首次部署另依[管理庫程序](../../backend/README.md)以匯入身分完成 validate、preview、人工核准及 apply。回到一般部署工作後執行以下指令。

```sh
king_compose up -d --wait --wait-timeout 120 bff ui
king_compose ps
curl -fsS http://127.0.0.1:8080/healthz -o /dev/null
```

兩個服務應為 healthy。UI 檢查 index.html 可讀，BFF 獨立 GET /healthz。另從外部 HTTPS 驗證登入回呼、/api/session、雙分頁跨環境查詢、撤權、停寫及稽核。依 DEV、UAT、PROD 唯讀、受控開放逐階段人工放行。

## 回退

先停寫並限制入口，保存未決事件，核准前版可讀現有結構且保留最新撤權與金鑰狀態。沿用上述函式，切換成前一組摘要及相容設定。

```sh
release=/etc/king/previous.env
king_compose config -q
king_compose pull ui bff
king_compose up -d --force-recreate --wait --wait-timeout 120 bff ui
```

清快取並重新載入，重跑發行檢查，確認舊工作階段與預覽失效後才開放。不可自動降版資料庫、復原 Gateway 或重送結果不明的寫入。結構不相容時維持停寫，優先向前修正，必要時還原至隔離管理庫並核對撤權與稽核增量。

## 發行紀錄範本

每階段各留一份去敏紀錄，附[驗收證據](../../docs/development/acceptance.md)。

| 欄位 | 候選版本 | 可回退版本 |
| --- | --- | --- |
| Git SHA、建置工具與基底摘要 | 待填 | 待填 |
| UI、BFF 各自的 registry digest | 待填 | 待填 |
| 管理庫結構、設定版號、Gateway 與外掛相容組合 | 待填 | 待填 |
| 版本、機密、弱點、授權掃描報告 | 待填 | 待填 |
| 備份、遷移、健康檢查及回退演練證據 | 待填 | 待填 |
| 階段、時間、負責人、風險與核准結論 | 待填 | 待填 |
