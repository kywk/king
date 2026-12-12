# 獨立部署管理介面，以 Go BFF 統一存取多個管理環境

為了讓 UI 能獨立於 Gateway 升級，管理介面以 Docker 映像檔發行，透過 Go BFF（Backend for Frontend）整合公司 SSO、環境連線、授權、敏感資料保護與操作稽核。BFF 負責轉送管理請求，Gateway 保有設定的唯一權威來源。平台管理員可切換環境，正式環境的寫入須額外確認。
