# King 取代 Kong 內建管理後臺的功能盤點

> 這是開工前的比較基準。最新 OSS 結果見[操作差異](parity-delta.md)，其餘範圍見[交付限制](delivery-replacement.md)。

**2026-12-19 · develop 工作區，含未提交變更。** King 能管理部分 Service、Route、Plugin，尚無法讓維運人員全面停用官方後臺。最大風險是指定 Route 的外掛新增連結經 SSO 後失去範圍，畫面預選 Global。

**近期目標為一比一還原操作。** 保留官方選單順序、頁名、欄位、預設值、作用範圍、返回路徑和錯誤處理。King 透過 Admin API 管理設定，Kong 保存設定、授權上游操作並執行流量政策。企業客製沿用[擴充機制](../architecture/extensions.md)，不納入官方分數。見 [ADR 0008](../adr/0008-manager-replacement-scope.md) 與 [ADR 0009](../adr/0009-management-identity-boundary.md)。

| 衡量對象 | 前端與 API 已串接 | 解讀 |
| --- | ---: | --- |
| OSS 官方操作 | **24 / 75（32%）** | 17 項基本操作及 7 項專屬操作。另有 51 項受阻或未開放 |
| 自管 Enterprise 額外管理操作 | **0 / 29** | 下表跨版本共通能力拆出的 29 項目標。不代表每一版的整套功能數 |
| King 在 OSS 上的管理治理 | **10 / 20** | 包含登入、環境分權與正式變更保護。不能替代 Kong 原生工作區或 RBAC |
| 本機 OSS 內建外掛類型 | **2 / 45 有相符的新增請求** | 3 種在寫入清單，1 種預設表單受阻。Basic Auth 已用瀏覽器建立並實查未帶憑證的 Proxy 回應 |

**計分方式**　同一項操作至少一種合法情境有可到達的 UI、相符的請求與 BFF 規則才計 1。缺少正式環境驗收不扣串接分，已知請求會被拒絕的操作不計分。每項等權，不按外掛數、欄位數、瀏覽器或環境重複加分。註冊頁數、公司擴充與測試覆蓋率都不併入總分。這是本次盤點的操作清單，並非 Kong 發布的指標。

## 先處理的缺口

| 建議順序 | 操作者目前遇到的問題 | 最小驗收情境 |
| --- | --- | --- |
| P0-1　保住操作範圍 | 指定 Route 新增 Basic Auth，登入後變成 Global。可能把單一路由的認證套到所有流量 | 已登入、未登入與逾時登入都回到原環境及原 Service／Route。若無法還原，停止新增並請使用者重新選擇。不得自行改為 Global |
| P0-2　確認接管權限 | 本機 OSS 管理埠未驗證 King 憑證。既有連線程式固定送 Bearer，寫入只認 3.9.5 與 PostgreSQL | 用受保護測試入口驗證核准的管理連線方式。允許查詢、禁止寫入、撤銷及輪替都要符合 Kong 回應。King 不得修改自身權限 |
| P0-3　修正既有表單與開關 | 外掛清單開關送出整列。Rate Limiting 選 local 仍夾帶 Redis 設定。兩者都違反 BFF 契約 | 每次切換只變更 enabled，正式操作先看差異。限流設定能建立、重讀、修改、再重讀，其他設定不變。不得直接放行未知欄位 |
| P1-1　補齊已開放頁面 | Service 不接受無名稱建立、進階 Route 有缺欄、Plugin 無法改作用範圍。Consumer 與憑證流程中斷 | 依官方清單與詳細頁入口分別操作。建立 Consumer、核發測試憑證，驗證未授權、有效與撤銷後的 Proxy 結果 |
| P1-2　恢復缺少的官方導覽 | 七個主選單連清單都無法查詢。只改選單會被前端守衛與後端攔截 | 分批恢復 Upstreams／Targets、Certificates／CA／SNIs、Vaults／Keys／Key Sets。先核對關聯查詢，再做最小寫入與失敗保護 |
| P1-3　接管自管 Enterprise | 無法指定 Workspace 或維護原生管理員、角色與 Consumer Groups | 在已授權的測試 Gateway，以同名資源分屬兩個工作區，檢查切換、書籤、寫入、撤權與稽核。全域資源另列 |
| P2　企業客製 | 現有擴充點可用，官方操作仍不齊 | 官方流程先驗收，企業頁面與外掛表單依能力顯示，不重排或改名官方入口 |

以上為修復建議。這一輪只盤點與記錄，未改產品行為、開放權限或修改 Gateway 設定。

## OSS 基本操作

基準為 [Kong Manager OSS v3.9.0.0](https://github.com/Kong/kong-manager/tree/v3.9.0.0)（`3430b0b`）與 Kong Gateway OSS 3.9.5。以 King `babe377` 加上目前工作區、Administrator、允許三類資源寫入及本機已載入外掛計算。部署預設唯讀，個別環境的可用範圍可能更小。

「有」包含受限實作，「缺」為未接通，「—」表示官方沒有獨立詳情操作，不列分母。清單與單筆詳情分開計。Consumer 憑證依同一組操作計一次，不將每一種憑證重複加總。

| 資源 | 清單 | 詳情 | 新增 | 編輯 | 刪除 | 已串接 | 主要限制與對應操作 |
| --- | --- | --- | --- | --- | --- | ---: | --- |
| Gateway Services | 有 | 有 | 有 | 有 | 有 | 5/5 | 新增必須有 name、host。URL 簡寫只支援 HTTP(S)。能帶憑證參照，無法在 King 管理憑證本體 |
| Routes | 有 | 有 | 有 | 有 | 有 | 5/5 | 一般路由可操作。新增要有 name，sources、destinations 只接受 null。未傳回 router_flavor，無法啟用 Expressions 編輯，expression、priority 無寫入規則 |
| Consumers | 有 | 有 | 缺 | 缺 | 缺 | 2/5 | 只回傳 id、username、tags、created_at。缺 custom_id 與僅用 custom_id 的識別流程 |
| Consumer Credentials | 缺 | — | 缺 | 缺 | 缺 | 0/4 | 官方依外掛啟用狀態列出 ACL、Basic Auth、HMAC Auth、JWT、Key Auth、OAuth2。ACL 是群組關聯 |
| Plugins | 有 | 有 | 有 | 有 | 有 | 5/5 | 限特定外掛、欄位及範圍。全域、單一 Service 或 Route 有實作，Consumer 寫入及同時指定 Service 與 Route 會被拒絕 |
| Upstreams | 缺 | 缺 | 缺 | 缺 | 缺 | 0/5 | 缺負載平衡策略、雜湊、健康檢查及用戶端憑證參照管理 |
| Targets | 缺 | — | 缺 | 缺 | 缺 | 0/4 | 官方在 Upstream 的 Targets 分頁管理位址、連接埠與權重 |
| Certificates | 缺 | 缺 | 缺 | 缺 | 缺 | 0/5 | 缺憑證、私鑰、替代憑證、SNI 關聯與到期資訊 |
| CA Certificates | 缺 | 缺 | 缺 | 缺 | 缺 | 0/5 | 缺 CA 信任資料、簽發者與效期 |
| SNIs | 缺 | — | 缺 | 缺 | 缺 | 0/4 | 缺主機名稱和憑證對應。官方無獨立詳情頁 |
| Vaults | 缺 | 缺 | 缺 | 缺 | 缺 | 0/5 | 缺 OSS 環境變數後端與前綴管理 |
| Keys | 缺 | 缺 | 缺 | 缺 | 缺 | 0/5 | 缺 JWK、PEM、kid 和 Key Set 關聯。這些與 King 連線權杖用途不同 |
| Key Sets | 缺 | 缺 | 缺 | 缺 | 缺 | 0/5 | 缺金鑰集合及成員入口 |
| **合計** | **4** | **4** | **3** | **3** | **3** | **17/62** | 每項支援至少一種情境，5/5 仍有欄位與行為限制 |

依據為[官方測試案例](../../tests/playwright/specs/)、[King 路由](../../src/router.ts)、[前端能力](../../src/extensions/session.ts)、[讀取路徑](../../backend/gateway/read.go)、[回應欄位](../../backend/gateway/read_projection.go)、[寫入路徑](../../backend/gateway/write.go)與[寫入欄位](../../backend/gateway/write_fields.go)。

## OSS 專屬操作

| 編號 | 官方操作 | 串接 | 核對結果 |
| --- | --- | --- | --- |
| S01 | Overview 查看 Gateway 資訊 | 有 | 顯示版本、資料庫及環境。省略節點、監聽埠及資料庫連線細節，需按敏感程度決定顯示或遮罩 |
| S02 | Service 清單啟停 | 有 | 送出 enabled 單一欄位，尚缺實際切換再重讀 |
| S03 | Service → Routes 查看關聯清單 | 有 | 取得關聯清單，既有測試由此刪除 Route |
| S04 | Service → Plugins 查看關聯清單 | 有 | 關聯查詢可用，需補從分頁完成編輯與返回 |
| S05 | Route → Plugins 查看關聯清單 | 有 | 既有測試能查詢並刪除 Basic Auth，登入回跳另有 P0-1 |
| S06 | Consumer → Plugins 查看關聯清單 | 有 | 工作區已恢復唯讀清單。未允許從這個範圍新增或修改 |
| S07 | 選取已載入的外掛 | 有 | 本機顯示 4 張卡片，包含 1 個公司範例 |
| S08 | Plugin 清單啟停 | 受阻 | 送出的 id、created_at、updated_at 不在寫入清單內。表單編輯與清單開關分開計 |
| S09 | 已有全域外掛改為指定範圍 | 受阻 | 變更後的父項與原實例不同，現行檢查拒絕 |
| S10 | 已有指定範圍的外掛改為全域 | 受阻 | 清除父項參照同樣受限 |
| S11 | Target 標為健康 | 缺 | 官方依部署模式與健康檢查條件顯示 |
| S12 | Target 標為不健康 | 缺 | 同上。操作由 Kong 執行 |
| S13 | Key Set → Keys 查看關聯清單 | 缺 | 缺集合內金鑰清單與導覽 |
| **合計** | **13 項** | **7/13** | **基本 17 加專屬 7，共 24/75** |

依據為[作用範圍切換案例](../../tests/playwright/specs/routes/02-RoutesPlugins.spec.ts)、[父項解析與預覽](../../backend/gateway/preview.go)、[清單請求處理](../../src/services/apiService.ts)、[Target 條件](../../src/pages/upstreams/TargetList.vue)及[憑證類型](../../src/pages/consumers/ConsumerCredentials.vue)。欄位往返、篩選、分頁、鍵盤、複製、取消、返回及錯誤處理列入對應操作的驗收，不另外加分。

## 自管 Enterprise 的額外操作

不指定單一版本。此表拆分[官方 Manager 功能](https://developer.konghq.com/gateway/kong-manager/)可確認的共通管理需求，按每列列出的操作計數。這是跨版本比較清單，正式驗收仍須鎖定現場版本、授權及拓樸。共用的 Service、Route 等不重複計，OSS 串接分數也不代表 Enterprise 可寫。

| 項目 | 逐項操作 | 已串接 | 阻斷點與驗收重點 |
| --- | --- | ---: | --- |
| E01 [Workspaces](https://developer.konghq.com/gateway/entities/workspace/) | 清單、建立、切換、刪除非預設工作區 | 0/4 | King 沒有工作區路徑和選擇器。要分開處理 default、全域管理與特定工作區。CA Certificates 為跨工作區資源 |
| E02 [Teams → Admins](https://developer.konghq.com/gateway/entities/admin/) | 清單、查看角色與所屬工作區、邀請、產生註冊連結、重設密碼、授予角色、撤回角色 | 0/7 | 未接原生管理員。區分本地密碼與外部 IdP，驗收有無 SMTP 兩種邀請流程 |
| E03 [Teams → Groups](https://developer.konghq.com/gateway/entities/group/) | 清單、建立、調整群組與角色對應 | 0/3 | 缺目錄群組到 Kong 角色的對應。與 King 自身登入及 Consumer Groups 分開 |
| E04 [RBAC Users](https://developer.konghq.com/gateway/entities/rbac/) | 清單、建立、設定角色 | 0/3 | 未接 Kong 服務身分。驗收只能管理獲授權的其他身分，禁止替 King 自行擴權 |
| E05 [Roles](https://developer.konghq.com/gateway/entities/admin/) | 檢視、新增、編輯、刪除角色 | 0/4 | 缺全域與工作區角色維護。需檢查共用角色的間接影響 |
| E06 [Permissions](https://developer.konghq.com/gateway/entities/rbac/) | 授予、撤回端點操作權限 | 0/2 | 缺依工作區、端點、動作限制的管理表單。核對撤權後舊頁面不能再提交 |
| E07 [Consumer Groups](https://developer.konghq.com/gateway/entities/consumer-group/) | 清單、詳情、建立、加入成員、移除成員、設定群組外掛 | 0/6 | 無群組路由或代理契約，[外掛表單](../../src/pages/plugins/Form.vue)關閉 Consumer Group 作用範圍。驗收由 Kong 對正確成員套用政策 |
| **合計** | **7 組共通需求** | **0/29** | 未接已授權的 Enterprise Gateway，均未做原生實機驗收 |

這 29 項界定本輪可辨識的操作，未將所有資源一律推定有五種 CRUD 畫面。其他細項如工作區屬性編輯、群組更名與刪除、服務權杖輪替、實體 UUID 層級權限，待取得目標版本與實際可見選單後再細分。[上游變更紀錄](https://developer.konghq.com/gateway/changelog/)可用來核對各版差異。

### 管理連線與授權

1. **Kong 端先授權。** 專用連線身分只取得獲准的 Admin API 權限。使用[受保護的管理入口](https://developer.konghq.com/gateway/secure-the-admin-api/)時，API Key 的位置依入口設定。原生 [RBAC User Token](https://developer.konghq.com/how-to/enable-rbac-with-admin-api/) 指 `user_token`，預設送在 [`Kong-Admin-Token`](https://developer.konghq.com/gateway/configuration/#rbac_auth_header)。兩種方式須各自驗證。
2. **King 端再限制個人操作。** 公司登入識別人員，King 判斷環境與允許操作，只有 BFF 使用管理連線憑證。Kong 拒絕的操作不可改用更大權限重送。管理 King 自身連線、憑證及會增加其權限的直接或間接授權，留在 Kong 端。
3. **現行程式仍有落差。** [讀取](../../backend/gateway/read.go)與[寫入](../../backend/gateway/write.go)固定送 `Authorization: Bearer …`，連線位址只接受來源，不含 `/admin-api` 之類路徑前綴。現有環境 slug 不能表達 Workspace。前端啟動與寫入前還會查根端點，若只給 Service 權限、無法查根資訊，也須明確提示。
4. **相容性與錯誤要分開驗。** [寫入判斷](../../backend/gateway/read_projection.go)比對精確版本 `3.9.5` 與 `postgres`。前端認得 enterprise 字串不保證允許異動。上游讀取或預讀遇 401／403 時回 502 `UPSTREAM_ERROR`，實際[提交階段](../../backend/gateway/write.go)遇 401／403 則記為結果不明並回 502 `WRITE_OUTCOME_UNKNOWN`。驗收須區分個人登入失效、管理連線憑證失效、上游權限不足、斷線及結果不明。

本機 LLDAP → Keycloak → King 已驗證個人身分。[互動站](../../deploy/local/interactive/README.md)的 OSS Admin API 可在本機直接查詢，尚無受保護入口、原生權杖與企業授權的驗收證據。企業端未開放某能力時，King 應依能力隱藏或停用操作，不另行實作 Gateway 核心功能。

## King 在 OSS 上的管理治理

這份清單用來辨識既有保護措施與需離開 King 才能做的管理工作。它不代表 Kong Manager OSS 原生提供這些畫面，也不代表所有客製功能都應先做。

| 項目 | 已串接操作 | 尚缺操作 | 已串接 |
| --- | --- | --- | ---: |
| K01 公司登入 | 登入、登出 | — | 2/2 |
| K02 環境使用 | 查看授權環境、切換環境 | — | 2/2 |
| K03 環境管理 | — | 登錄、修改、停用管理環境 | 0/3 |
| K04 個人及群組 | 查看本人角色 | 線上授予、撤回環境角色、目錄群組對應、按個人限制資源操作 | 1/5 |
| K05 正式變更 | 預覽差異、取消、確認提交、輸入 ID 刪除 | — | 4/4 |
| K06 稽核與查核 | 結果不明時顯示警示及可得的請求編號 | 瀏覽事件、按請求編號核對意圖及結果、人工補登結案 | 1/4 |
| **合計** | | | **10/20** |

- [管理庫](../../backend/store/migrations/001_management.sql)目前只授權 Administrator。環境及個人對應由[部署匯入](../../backend/cmd/king-db/main.go)維護。LLDAP 群組同步到 Keycloak，King 依 issuer 與 subject 授權，沒有直接按群組賦權。資源寫入開關按環境設定。
- [正式確認](../../src/extensions/WriteConfirmation.vue)與[稽核儲存](../../backend/store/write.go)已有實作。Unresolved、Reconcile 仍為內部方法。斷線時可能拿不到請求編號，需能從環境、時間與操作者反查，避免重送。Kong 原生稽核與 King 個人操作紀錄應可相互核對。

## 附表　確認版本與介面後再計分

| 能力 | 邊界與缺口 |
| --- | --- |
| [外掛與版本差異](https://developer.konghq.com/gateway/changelog/) | 加密 Key Auth 憑證、外掛動態排序、Vault 引用、[外部 Vault 後端](https://developer.konghq.com/gateway/entities/vault/)、[Partials](https://developer.konghq.com/gateway/entities/partial/) 等依版本、授權及已載入功能核對。King 目前未提供對應流程 |
| [登入及客製設定](https://developer.konghq.com/gateway/kong-manager/) | Basic Auth、[LDAP](https://developer.konghq.com/gateway/kong-manager/ldap/)、[OIDC](https://developer.konghq.com/gateway/kong-manager/openid-connect/)、SMTP、多網域及頁首頁尾有部署設定依賴。King 目前的 OIDC 只解決自身登入 |
| [原生稽核](https://developer.konghq.com/gateway/audit-logs/)、[Event Hooks](https://developer.konghq.com/gateway/entities/event-hook/)、[Hybrid](https://developer.konghq.com/gateway/hybrid-mode/) | 可查 Admin API 能力，未確認每版均有對應管理頁。現有 Gateway Status 只顯示資料庫可達性及請求總數，無法取代 Data Plane 同步狀態 |
| [授權](https://developer.konghq.com/gateway/entities/license/)及[重大版本異動](https://developer.konghq.com/gateway/breaking-changes/) | 區分到期提示與更新授權。舊版 Dev Portal、Vitals 依既有授權另查。Konnect 雲端管理不在此輪替代範圍 |

[畫面對照、外掛明細與重現步驟](official-evidence.md) · [首版驗收矩陣](acceptance.md) · [名詞對照](../../GLOSSARY.md)
