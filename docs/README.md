# King 文件索引

**B11–B22**　[本機交付](development/delivery-replacement.md) · [OSS 串接](development/parity-delta.md) · [外掛證據](development/t18-01-evidence.md) · [企業 IAM](api/iam.md)

**設計與驗收**　[替代規格](replacement-spec.md) · [架構與流程圖](architecture/replacement.md) · [API 設計](api/replacement.md) · [分批計畫](development/replacement-plan.md) · [任務單](development/replacement-tasks.md) · [驗收](development/replacement-acceptance.md)

**接手入口**　[目前狀態與下一步](development/handoff.md) · [依模組選擇測試](../DEVELOPMENT.md)

**官方後臺替代目標**　[功能覆蓋與驗收缺口](development/official-coverage.md) · [替代範圍](adr/0008-manager-replacement-scope.md) · [管理連線與個人授權](adr/0009-management-identity-boundary.md)

**B1–B10 已完成本機整合，尚未放行至公司環境。** [B7–B10 進度](development/next.md)及[B1–B6 紀錄](development/delivery.md)列出各批實測、限制與發行條件。使用 [King 快速驗證](../README.md)重建隔離環境。

## 依角色開始

| 角色 | 先讀 | 要交付的成果 |
| --- | --- | --- |
| PM、Tech Lead | [首版規格](spec.md)、[交付計畫](development/plan.md) | 確認 K01–K09 與每批放行條件 |
| 前端 | [上游查核](kong-manager.md)、[擴充指南](architecture/extensions.md) | 原版操作基準、可維護的整合點 |
| 後端 | [系統與流程圖](architecture/system.md)、[資料模型與關聯圖](architecture/data.md) | OIDC、環境授權、預覽與稽核 |
| API 整合 | [OpenAPI 3.0.3](api/openapi.yaml)、[Gateway 代理契約](api/proxy.md) | King 自有端點及經核准的 Gateway 操作 |
| QA、維運 | [驗收案例](development/acceptance.md)、[維運與回復](operations.md) | 可重現的測試證據、部署與回復演練 |
| 開發代理 | [任務分工與相依](development/tasks.md)、[專案規則](../AGENTS.md) | 一次領取一個可驗收任務，依受影響範圍載入文件 |

## 交付路徑

```mermaid
flowchart LR
  Z["B0 規格"] --> A["B1 官方基線"]
  Z --> B["B2 身分與管理庫"]
  A --> C["B3 多環境唯讀"]
  B --> C
  C --> D["B4 受控寫入"]
  D --> E["B5 API 與外掛"]
  E --> F["B6 發行驗證"]
  F --> G["B7 操作相容性"]
  G --> H["B8 外掛支援"]
  H --> I["B9 資源授權"]
  I --> J["B10 隔離還原及 CI 定義"]
  J --> K["回歸與公司驗收"]
```

交付路徑標示各批成果。公司放行仍依[驗收矩陣](development/acceptance.md)與[維運程序](operations.md)判定。

## 決策紀錄

| 訪談決策 | 對應文件 |
| --- | --- |
| Q1、Q2 版本與原始碼 | [0001 公司維護基準](adr/0001-maintain-manager-oss.md) |
| Q3、Q4 寫入與使用者 | [0002 管理寫入邊界](adr/0002-admin-write-boundary.md) |
| Q5、Q6、Q10 擴充範圍 | [0004 編譯時註冊](adr/0004-compiled-extensions.md) |
| Q7–Q9 獨立部署、多環境、BFF | [0003 部署架構](adr/0003-independent-manager-and-bff.md) |
| Q11、Q12 操作一致性與上游更新 | [驗收案例](development/acceptance.md)、[維運手冊](operations.md) |
| Q13、Q14、Q17 身分、角色與資料 | [0005 身分與管理資料](adr/0005-identity-and-control-data.md) |
| Q15、Q16 跨環境與正式變更 | [0006 環境與寫入確認](adr/0006-environment-and-write-confirmation.md) |
| Q18 儲存庫結構 | [0007 Monorepo](adr/0007-monorepo.md) |

共用語彙見[詞彙表](../GLOSSARY.md)。圖以 Mermaid 原始碼隨文件維護，可在支援 Mermaid 的 Markdown 預覽中查看。公司機密、登入資料及真實設定不得放入文件。
