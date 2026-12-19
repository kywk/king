# B11–B22 本機交付與驗收界線

2026-12-20 · [批次依賴](replacement-plan.md) · [任務](replacement-tasks.md) · [驗收矩陣](replacement-acceptance.md) · [OSS 逐項差異](parity-delta.md)

本次交付範圍是本機開發與驗證。Kong 保有設定與流量控制權。企業模擬、隔離容器測試、實際瀏覽器操作及正式環境放行分開記錄。沒有核准公司切換。

## 每批結果

| 批次 | 依據與實測 | 尚未放行的部分 |
| --- | --- | --- |
| B11 | [登入、外掛開關、限流](delivery-b11.md)。本機 LDAP 實測，local、cluster 第 61 次均為 429 | 以最新映像重驗公司登入與權限 |
| B12 | 7a47149。共用連線器支援 Bearer、API Key、RBAC 使用者權杖，環境能力限制導覽與寫入。模擬三種認證，PostgreSQL 16.11 實跑 001 → 002 | 公司 CA、憑證輪替及原生 RBAC 實機 |
| B13 | a61c88d。概覽、具名與無名服務、進階路由及父項移轉。F1 獨立副本 lint、build、Go 與雙瀏覽器 browser 流程通過 | 各 router flavor 實機命中／未命中，複合範圍移轉 |
| B14 | 552f3f8、f41bc1b。Consumer 限流只影響指定身分。隔離 Kong 測輪替、撤銷、ACL 與 OAuth2 舊權杖失效，瀏覽器採模擬資料 | JWT 限 HS256／384／512，OAuth2 限 Client Credentials |
| B15 | 780be5b。隔離 Kong 兩上游驗證 A/B → B → A/B → B。雙瀏覽器操作用模擬登入 | 健康狀態單次至多 1,000 筆，更多目標需驗證分頁 |
| B16 | 86cf2a4、780be5b。合成憑證驗握手、輪替、錯誤配對。隔離 Kong 驗 Service 及 Upstream 引用、編輯保留與刪除阻擋 | 公司信任鏈與輪替演練 |
| B17 | 97cad54。Key、Key Set 及 Vault。兩個隔離 Kong 對合成環境變數來源分別回 200、404 | Vault 探測只支援 KING_T17_SAMPLE，完整 PostgreSQL Gateway 寫入仍需驗證 |
| B18 | 3e80945。[45 種類型](plugin-matrix.md)與[逐類驗證](t18-01-evidence.md)。108 筆實例跨頁查重回 409 | 可串接新增 11/45。未驗證類型維持唯讀 |
| B19 | 993913f。獨立授權、區域路徑、稽核與預覽隔離。上游模擬，PostgreSQL 16 驗升級、重跑，工作區及 OSS 雙瀏覽器回歸 | 需授權 Enterprise 在兩工作區與全域 CA 交叉驗收 |
| B20 | be0c9ca、4ce5191。[原生 IAM 清單](../api/iam.md)僅讀取。管理員邀請、角色異動只接模擬器。Consumer Groups 驗成員、外掛與移除，使用模擬契約 | 缺原生身分寫入的安全授權證據、Enterprise 實機與實際群組流量 |
| B21 | 408f19d。個人查核、補登與下方隔離演練。後續版本將授權範圍納入查詢、游標與結案 | 前版 UI、正式 IAM、受管映像與復原目標 |
| B22 | 65b1f3f、98ef40f。範例停用、群組權限上限、撤權與最後管理員。見[治理設定](../../backend/examples/governance.md) | 公司外掛契約、IdP 群組聲明與真實組織流程 |

## OSS 停寫與接回演練

在 408f19d 建立無主機發布埠的隔離網路、兩個 BFF、Kong OSS 3.9.5 與 PostgreSQL 16.11。前版為 3e80945。結果僅代表這組測資與映像，不能作為公司復原承諾。

1. 執行 `bash deploy/local/recovery.sh` 共 19.94 秒，管理員、環境、稽核可還原，舊登入及預覽清除。
2. 凍結入口並確認在途為零。5.63 秒後兩個 BFF 直接寫入都遭 403，讀取與 Proxy 維持 200。刻意遺失一次已生效的回應，核對上游只異動一次，保留未知結果。
3. 該版本停寫後 HTTP 補登回 403。隔離演練以 store.ResolveOwn 補登，未重送上游。自停寫起 9.72 秒後官方頁面可載入，透過 Admin API 完成一次異動，未驗官方全套瀏覽器流程。
4. 還原管理庫 0.133 秒，七筆稽核完整，重播一筆撤權。前版 BFF 回退 5.60 秒，復開 4.79 秒。舊工作階段 401、舊預覽 409，未決歸零，全程只有一個寫入管道。演練容器、映像與網路已移除。

後續 842b636 補上[停寫補登](../operations.md)。隔離測試驗證雙重核准後 HTTP 204，未授權、跨區及重複結案被拒，預覽和直接寫入仍回 403。未以此修正重演整套災難復原。

## 接管前條件

- 依[維運手冊](../operations.md)套用 001–006。升級前保存資料庫與現有部署設定，先驗證非正式環境。BFF 啟動時既有未用預覽失效，多副本輪替期間應提示使用者重新預覽。
- 保留 Kong 端憑證核發與緊急管理通道。專用管理連線限部署端機密參照，授權不得超出核准的環境、操作及工作區。
- 只有現場必用案例全部有證據、撤權與回退已演練、例外已指定責任人後，才可分環境切換。無法驗證的功能維持停用或由原管道處理。

## 最終本機整合

產品版本 b13c63e，測試版本 97ee319。測試修正只變更 Playwright 案例。整合時保留拒絕案例，將共用權限、移轉及遮罩檢查併入既有流程。

| 驗證 | 實測結果 |
| --- | --- |
| 前端 | Node 22.23.1、pnpm 9.9.0，鎖檔未改。lint、build、Vue 型別檢查與 9 個 spec 共 26 案通過，Chrome／WebKit 各 13 案。Browserslist、data URL 與 chunk 大小仍有建置警告 |
| F1 | 依[快速驗證](../../README.md#king-快速驗證)執行 KING_FULL_TEST=1 全量整合。首次斷言仍預期 4 種外掛，改為精確核對 11 種內建加 king-demo，另驗 HTTP Log 拒絕。Go、Chrome、WebKit 通過，18 筆稽核配對。暫存副本使用系統 Chrome 啟動參數，F1 已清理 |
| 本機互動站 | 先備份管理庫並驗讀，從 001 升到 006，六份校驗碼相符，保留五個資料卷。UI 與 BFF 健康，站台繼續執行 |
| LDAP | 首次兩個瀏覽器仍預期 Consumer 沒有外掛入口。改驗 consumerId、Rate Limiting 可見和 CORS 直接進入回 404。Chrome、WebKit 全套登入、越權拒絕、環境隔離、CRUD、Proxy 與登出通過，退出碼 0，測資已回收 |

保留既有部署的寫入上限。未填 KING_WRITE_RESOURCES 時，可寫環境只允許 Services、Routes、Plugins。互動站明列額外的 Consumers、Upstreams、Targets。其他新資源及治理須依部署設定開啟。

本機已安裝 Chrome 並快取相符 WebKit，從專案根目錄重跑雙瀏覽器互動站案例可使用以下指令。

```sh
PLAYWRIGHT_BROWSERS_PATH=/tmp/king-local-browsers KING_SMOKE_CHROME=1 node tests/playwright/king-ldap.mjs
```
