# B11–B22 任務與交接

[批次依賴](replacement-plan.md) · [目標契約](../api/replacement.md) · [案例與證據格式](replacement-acceptance.md)

**原始派工順序始於 T11-01。** 目前狀態見[整合紀錄](delivery-replacement.md)。 每列是一個可交付單位，依序交接契約、實作、驗收。每列對應相同數字的 B 案例。共用檔案由整合負責人統一合併，避免兩個人同時改動同一請求處理器。

## 首批可直接派工

| 任務 | 主責與輸入 | 工作範圍 | 驗收交接 |
| --- | --- | --- | --- |
| T11-01 | 身分整合負責人，讀[偏差 R1](official-evidence.md) | QA 在 tests/playwright/king-ldap.mjs 增加新工作階段與逾時案例。前端處理 KingEntrance.vue、plugins/Form.vue、Select.vue 與 routes/Form.vue。後端修改 auth/oidc.go、回跳白名單與測試 | B11-01 留存修正前 Global 被選中、修正後父項一致及非法目標未送出的證據 |
| T11-02 | 前端負責人，讀偏差 R2 | 對照官方 PluginList 與 GatewayServiceList。在 src/services/apiService.ts 及列表接點限制開關內容，保留正常編輯。後端在 gateway 測試整列拒絕及合法 PATCH | B11-02 提交前後資料、取消與拒絕、DEV 與模擬 PROD 的稽核證據 |
| T11-03 | Gateway 整合負責人，讀偏差 R3 | 由 plugins/Form.vue 與擴充模組處理外掛欄位。後端核對 write_fields.go、read_projection.go、preview.go。依實際 schema 處理巢狀預設值與讀回，保持未知值保護 | B11-03 local、cluster、既有 Redis 設定、Consumer 範圍及 429 證據 |

QA 可先平行重現三案。T11-01 與 T11-03 共用 PluginForm 時，先合併登入範圍處理，再合併欄位處理。T11-02 只改開關，禁止用放寬後端驗證解決。每案先使回歸測試重現偏差，再修正、重測及驗收，不夾帶升級。

## 後續任務

| 任務 | 主責 | 依賴 | 要交付的實作及交接 |
| --- | --- | --- | --- |
| T12-01 | 平台與後端整合 | B11 | 抽出 gateway 讀寫共用連線器，同步 store/import.go、部署清單與機密參照驗證。提供三種連線的成功與拒絕測試 |
| T12-02 | BFF 負責人 | T12-01 | 更新 api/openapi.yaml、cmd/king、extensions/session.ts 與導覽策略。交付版本、操作、角色與環境開關的交集測試 |
| T13-01 | Service 前端 | B12 | 還原概覽與服務流程。後端補無名稱建立的唯一性驗證。對照官方分頁偏好及進階欄位 |
| T13-02 | Route 整合 | B12 | 補 router_flavor、進階路由、父項轉移及 Plugin 範圍前後差異。列出不可轉移的類型 |
| T14-01 | Consumer 整合 | B13 | 補 custom_id、增改刪、路由與 OIDC 回跳，恢復可寫範圍及拒絕提示 |
| T14-02 | 憑證整合 | T14-01 | 逐類交付官方憑證表單、ACL 與必要外掛，驗證有效／撤銷及去敏 |
| T15-01 | 流量管理整合 | B13 | Upstream、Targets 與健康狀態。QA 準備兩個不同回應的上游 |
| T16-01 | TLS 整合 | B13 | 憑證、CA、SNI 及關聯。先獨立測試，合流 B15 後驗證 Service 與 Upstream 引用 |
| T17-01 | 機密管理整合 | B16 | 金鑰、集合、Vault 與引用，補刪除影響及機密不回顯測試 |
| T18-01 | 外掛整合 | B14、B15、B17 | 依盤點 45 種逐類登錄版本、scope、欄位、允許操作、回退及證據。分組發行，禁止一次放行全部 schema |
| T19-01 | 企業平台整合 | B18 | 工作區路由、快取及預覽綁定，新增授權範圍遷移。跨工作區同 ID 測試與全域資源檢查 |
| T20-01 | IAM 整合 | B19 | Teams、Admins、RBAC、群組映射及上游身分保護，交付直接與間接授權測試 |
| T20-02 | Consumer Group 整合 | B19 | 成員維護與群組外掛，以 Gateway 實際執行結果交付 |
| T21-01 | 稽核整合 | B18，企業另需 B20 | 以 store/write.go 為基礎提供查詢與補登，兩個 BFF 實例競爭、逾時與稽核故障測試 |
| T21-02 | 維運負責人 | T21-01 | 整合 H3、H5 的公司驗證與發行演練，交付停寫、官方接回、還原與復開紀錄 |
| T22-01 | 擴充負責人 | B21 | 沿用 extensions/registry.ts，交付可移除資源及特殊表單範例，驗證官方入口不漂移 |
| T22-02 | King 管理整合 | B21 | 環境清單、群組規則、個人權限、最後管理員保護及治理操作回歸。保持部署政策上限 |

## 每項任務的完成定義

- 主責先對照上游標籤、[畫面及測試證據](official-evidence.md)與[規格](../replacement-spec.md)，列出要改的契約、程式、測試檔及不可變的行為。後端先做允許與拒絕案例，前端可用同一契約的合成資料平行開發。
- 整合負責人管理 src/App.vue、src/router.ts、src/extensions/session.ts、backend/cmd/king、管理庫遷移順序與 OpenAPI。每個分支只領取當前批次，新增入口預設關閉。
- QA 獨立確認 UI、BFF、Kong 重讀、Proxy 與稽核結果。依[開發指南](../../DEVELOPMENT.md)選測試，不用官方整批清理腳本。資安審查機密與身分操作，維運驗證啟停與回退。
- 完成後填入[交付紀錄](replacement-plan.md)並回報通過、失敗、未執行、受阻及下一個可接任務。任何需上游授權而尚未取得的功能留在受阻清單。
