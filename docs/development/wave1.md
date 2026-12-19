# Wave 1　讓五種資源詳情可直接開啟

以 King `22af8ab`、Kong Manager OSS v3.9.0.0（`3430b0b`）及 Gateway OSS 3.9.5 為基準。[75/75](parity-delta.md) 是可串接的操作數。本輪改善已計分的五個入口，沒有增加操作種類或擴大寫入權限。

## 官方與 King 的操作差異

可用 `git show v3.9.0.0:src/router.ts` 和對應的 `src/pages/<資源>/Detail.vue` 查核。官方從清單進入獨立頁，頁首有返回、編輯，下方是各資源的設定卡。原版 King 在 TLS 或 Keys & Vaults 清單開啟對話框，網址無法識別單筆資源，重新整理後會失去選取狀態。

下表列出官方路徑。King 在前面加上已授權的環境與適用的工作區，例如 `/dev/key-sets/<id>`。每筆都顯示 ID、標籤，其他欄位限 BFF 允許的資料。

| 官方詳情路徑 | King 返回位置 | 核對欄位及差異 |
| --- | --- | --- |
| `/certificates/:id` | TLS → Certificates | SHA-256、效期與 DNS 名稱。隱藏 PEM 和私鑰 |
| `/ca-certificates/:id` | TLS → CA certificates | 同上。Admin API 使用 `ca_certificates`，Enterprise 的 CA 屬全域 |
| `/keys/:id` | Keys & Vaults → Keys | 名稱、kid、格式、私鑰是否存在、集合 ID。官方可前往所屬集合 |
| `/key-sets/:id` | Keys & Vaults → Key Sets | 名稱。官方另有 Keys 子分頁，King 在集合清單列出成員 |
| `/vaults/:id` | Keys & Vaults → Vaults | 名稱、前綴與合成環境標記。隱藏來源設定及值 |

## Wave 1 驗收

- [共用詳情頁](../../src/extensions/resources/ResourceDetail.vue) 使用 PageHeader、KCard 與 ResourceFields。從清單點 View details，網址保留環境及工作區。返回時以 `?tab=` 選回原類型，例如 `/dev/tls?tab=ca_certificates`。只有單筆讀取權限時返回概覽。Enterprise 全域 CA 則返回工作區入口。
- [瀏覽器測試](../../src/extensions/resources/ResourceDetail.spec.ts) 搭配模擬 API，連同 registry、session、workspaces 在 Chrome 與 WebKit 共 14 項通過。五類各驗連結、上一頁、下一頁、重新整理、返回、403 與敏感欄位遮罩。另驗錯誤 ID、無讀取權限、全域 CA 與工作區分流。Vue 型別、ESLint、Stylelint 與 Vite 建置通過。
- **隔離實機讀取 5/5**。在獨立 PostgreSQL、Gateway OSS 3.9.5、測試 IdP 與唯讀 Go BFF 上，透過 Admin API 各建一筆合成資料（201），Key 採 RSA 2048 PEM，Vault 採 env。逐筆比對 Admin API 和 BFF 的 GET（200）、不存在的 ID（404），另驗 BFF 未登入（401）、精確欄位、機密遮罩與 `Cache-Control: no-store`。逐筆清除後均為 404，專屬 Docker 資源歸零。這次沒有驗證五類的 BFF 寫入、JWK、TLS 握手或 Vault 引用解析。
- [F1 全測](../../tests/playwright/king-check.mjs) 增加一筆各瀏覽器專用的 Key Set。由隔離 DEV Admin API 建立，瀏覽器透過 BFF 核對名稱與 ID，最後刪除該筆。依[快速驗證](../../README.md#king-快速驗證)執行，已有系統 Chrome 與相符 WebKit 快取時可設定 `KING_SMOKE_CHROME=1` 和 `PLAYWRIGHT_BROWSERS_PATH`。

在暫存副本使用 Node.js 22.23.1（README 指定 22.23.2）、pnpm 9.9.0、Go 1.25.0、系統 Chrome 159 及快取 WebKit 18.2。兩份鎖檔凍結安裝、lint、build、`env -u GOROOT KING_FULL_TEST=1 bash deploy/local/check.sh all` 均回 0。Go、兩個瀏覽器的實際 Key Set 詳情及既有案例通過，DEV 與模擬 PROD 頁首控制項高度均為 32 px，18 筆異動有成對成功稽核。兩套 F1 的容器、網路及資料卷已清空。

### 本機互動站

2026-12-20 僅建置 UI，沿用原 BFF 映像及設定。兩者共用網路命名空間，更新時一併重建容器。其他容器與五個資料卷保留。UI 映像由 `fd71cbcbc39b` 更新到 `e1f35fd8eac9`，舊映像仍在，尚未演練 UI 回退。

依[本機測試站手冊](../../deploy/local/interactive/README.md)執行 `PLAYWRIGHT_BROWSERS_PATH=/tmp/king-local-browsers KING_SMOKE_CHROME=1 node tests/playwright/king-ldap.mjs`，退出碼 0。Chrome、WebKit 通過 LDAP 登入、越權拒絕、環境隔離、Service／Route／Plugin 操作、Proxy、模擬 PROD 確認及登出。健康端點與 OIDC Discovery 回 200，未登入的 Session API 回 401。本組只驗既有流程，五類詳情的實機證據另見上節。

## 後續分工與放行條件

- **前端與 QA** 接續比對官方編輯入口、Key Set 成員分頁和跨頁導覽。需同時核對父子資源權限、失效連結、窄螢幕與鍵盤操作。
- **Wave 2 · Gateway 與 QA** 優先驗 [request-termination](t18-01-evidence.md)。以隔離上游建立正常回應，依 Global、Service、Route、Consumer 分別驗證命中與未命中。比對完整 schema、官方表單預設值及允許欄位，測預覽、建立、重讀、修改、停啟、刪除、拒絕與流量恢復。完成前維持唯讀，外掛新增仍為 11/45。
- **Wave 3 · 維運與整合** 依 [B21](replacement-acceptance.md) 在隔離環境重演雙 BFF 停寫。透過 HTTP 補登一筆結果不明的異動，核對未重送、原事件保留，再驗前版 UI 與 BFF、舊登入與預覽失效、Proxy 及單一寫入管道。記錄版本與耗時。
- **Enterprise · 平台與 IAM** 等待授權的非正式叢集、兩個工作區、獨立管理憑證與測試身分。分驗同名資源隔離、全域 CA、[原生 IAM 唯讀](../api/iam.md)及 Consumer Groups 成員與非成員流量。模擬寫入不列入實機成績。公司接管仍須另行核准。
