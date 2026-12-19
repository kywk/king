# King 與 Kong 管理介面

此處區分管理介面、管理對象與公司擴充的範圍。

## Language

**Kong Manager OSS**：
Kong 官方提供的開源圖形管理介面。
_Avoid_: Admin Panel、Enterprise Manager

**Kong Manager Enterprise**：
隨自管 Kong Gateway Enterprise 提供的管理介面，實際功能依版本、授權與部署模式而定。
_Avoid_: **Kong Manager OSS**、Konnect

**Admin API**：
管理 Kong Gateway 設定與查詢狀態的介面，與經由 Gateway 提供給業務系統的 API 分開。
_Avoid_: 新 API、業務 API

**管理連線憑證**：
Kong 用來識別 King 並限制其 **Admin API** 存取範圍的憑證。它代表管理連線，與登入 King 的個人身分分開。
_Avoid_: API Key、管理員密碼、Consumer 憑證

**Consumer**：
使用 Gateway 所代理之業務 API 的應用程式或使用者身分。
_Avoid_: King 管理員、LDAP 帳號

**Consumer 憑證**：
用來驗證 **Consumer** 身分的資料，例如 Key Auth 金鑰或 Basic Auth 帳密。
_Avoid_: **管理連線憑證**、TLS 憑證

**Consumer Group**：
一組可共用流量政策的 **Consumer**。成員身分與管理員的群組授權分開。
_Avoid_: 管理員群組、LDAP 群組

**公司外掛**：
公司自行開發、供 Kong Gateway 執行的外掛類型。
_Avoid_: 前端外掛、外掛設定

**外掛實例**：
某一外掛類型的一組設定，包含生效範圍與啟用狀態。同一個**公司外掛**可以有多個實例。
_Avoid_: 外掛安裝、外掛版本

**管理環境**：
平台管理員選定的一組 Gateway 管理對象及其存取規則。DEV、UAT、PROD 是常見的管理環境名稱。
_Avoid_: 節點、工作區

**工作區（Workspace）**：
同一 Kong Gateway 叢集內用來區分資源與管理權限的命名空間。切換**管理環境**與切換工作區是兩種不同操作。
_Avoid_: **管理環境**、叢集

**管理介面擴充**：
公司在管理介面加入的資源頁面、導覽項目或專用表單。一項**公司外掛**可以沿用官方表單，不一定需要管理介面擴充。
_Avoid_: 公司外掛、Gateway Plugin

**正式環境**：
需要額外寫入確認的**管理環境**。環境的保護等級由公司指定，與顯示名稱分開。
_Avoid_: 叫做 prod 的環境

**變更預覽**：
執行變更前，供平台管理員核對目標及預期差異的紀錄。預覽本身不會變更 Gateway。
_Avoid_: 簽核、已套用變更

**寫入意圖**：
已通過檢查並準備送往 Gateway 的變更紀錄。必須另查執行結果才能判斷是否成功。
_Avoid_: 寫入成功、提交完成
