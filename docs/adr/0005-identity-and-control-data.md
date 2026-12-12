# 公司身分與管理資料獨立於 Kong

King 採 OIDC Authorization Code 加 PKCE，Go BFF 管理工作階段，依發行者與使用者識別碼對應環境角色。獨立 PostgreSQL 保存管理資料、偏好與稽核，避免把公司資料模型綁在 Kong 的內部資料表。連線憑證交由外部機密管理服務或部署環境提供。
