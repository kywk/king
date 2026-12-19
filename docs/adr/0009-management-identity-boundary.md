# 由 Kong 管理 King 的連線權限，由 King 管理個人授權

Kong 端配置並限制給 King 使用的管理連線憑證，例如受保護管理入口的 API Key 或 RBAC 使用者權杖。King 透過公司登入識別個人，依管理環境授權及記錄操作者，沿用[獨立的管理資料](0005-identity-and-control-data.md)。上游若只看見 King 的服務身分，追查個人操作就必須保留 King 的稽核關聯。

## 權限邊界

維運人員在 King 設定 Gateway，經[受控代理](0003-independent-manager-and-bff.md)呼叫 Kong Admin API。Kong 對上游操作保有最終決定權，保存 Gateway 設定並執行路由、流量管控、認證及負載平衡。King 不接手業務流量，也不在自己的管理庫重建 Gateway 設定來源。

管理其他 Kong 管理員、群組與角色屬於替代目標，須與日常 Gateway 維運分權。King 自身的憑證、角色與權限仍由 Kong 端維護，包含能間接賦予 King 權限的群組和共用角色。若無法隔離這些操作，就不開放該項寫入。
