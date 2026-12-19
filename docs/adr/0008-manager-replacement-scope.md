# 分開衡量官方管理功能與 King 企業治理

King 只取代 Kong 內建管理後臺。近期優先一比一還原官方導覽、頁面、欄位和操作流程，涵蓋 [Kong Manager OSS 既有基準](0001-maintain-manager-oss.md)及自管 Kong Manager Enterprise 的跨版本共通管理操作，包含工作區、Teams、RBAC 與 Consumer Groups。企業客製沿用[既有擴充機制](0004-compiled-extensions.md)，避免讓維運人員重新學習一套操作方式。

## 影響

這項決策擴大[首版規格](../spec.md)之後的產品目標，保留原有程式基準與首版放行限制。只確認有 Admin API、限定版本或特殊授權的能力另列，Konnect 不在本次範圍。

King 在 OSS 上提供的公司登入、分權、變更保護與稽核另行驗收，避免將管理環境隔離當成 Gateway 原生工作區隔離。以[功能盤點](../development/official-coverage.md)區分前後端串接與驗收結果，三類指標不互抵。
