# T20-01 管理身分與授權限制

兩種模式預設都關閉。套用 [005_iam.sql](../../backend/store/migrations/005_iam.sql) 後，環境須開啟 enterprise_workspaces，部署端在 KING_WRITE_ENVIRONMENTS 列出環境並在 KING_WRITE_RESOURCES 明列 `<slug>:iam`。沿用既有政策開關，保留其他資源設定。使用者須有該環境有效的 Administrator 綁定及獨立的 workspace_grant `iam`。不會自動授權。

## Kong Enterprise 原生唯讀

另須具備選定工作區 UUID 的授權。從工作區導覽列開啟 **IAM · Read only**。依 [Kong Enterprise 3.9 OpenAPI](https://github.com/Kong/developer.konghq.com/blob/main/api-specs/gateway/admin-ee/3.9/openapi.yaml) 與 [Admin API 工作區規則](https://developer.konghq.com/admin-api/) 實作。以下路徑皆為 GET，King 前綴為 `/api/environments/{env}/workspaces/{workspaceId}/admin/iam-native/`。

| King 清單 | 上游路徑 | 顯示欄位 |
| --- | --- | --- |
| admins | /{workspaceId}/admins | UUID、username、邀請狀態 0–5 |
| groups | /{workspaceId}/groups | UUID、name |
| users | /{workspaceId}/rbac/users | UUID、name、enabled |
| roles | /{workspaceId}/rbac/roles | UUID、name |

Teams 是管理介面分類。管理員與獨立 RBAC 使用者分列。僅顯示符合名稱白名單的值，略過電子郵件、權杖及識別片段、註解和巢狀資料。上游仍須授權根資訊、工作區查核及各清單。未指定工作區不回退 default，禁止 all_workspaces。清單無法證明完整授權關係，原生模式不提供邀請、變更、預覽或有效權限推算。

每頁請求 size=25。下一頁只接受 King 回傳的 cursor，綁定目標、版次、工作區與清單。只從同來源、相同完整路徑的 next 或 offset 取出游標，不跟隨網址。跨區、異常或改寫前綴的分頁會失敗。已用合約測試驗證，尚未連線實測授權版 Kong。

## 本機授權合約模擬

在 backend 目錄設定測試專用 KING_SECRET_IAM 後執行 `env -u GOROOT go run ./cmd/iam-sim`。使用獨立測試環境，連線指向 `http://127.0.0.1:19801`，驗證方式為 Bearer 且機密參照為 KING_SECRET_IAM。只使用合成帳號。以相同驗證讀取模擬器的 GET /mailbox 可查驗邀請，不會外寄。重啟後清空。

全域頁 **Teams and access · Simulation** 使用 King 的 `/admin/iam` 與 `/previews`。必須有模擬器根標記、完整圖、固定 King 身分與原始角色授權、強 ETag。建立及刪除都先預覽，再重新驗證關係、以 If-Match 提交並重讀。保護範圍包含與 King 連通的所有成員、群組、角色及權限。端點權限僅模擬 /services 和 /routes 的 read、create。模擬資料不會寫入 Kong，也不代表已驗證原生授權行為。
