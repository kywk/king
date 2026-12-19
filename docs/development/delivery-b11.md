# B11 登入範圍、外掛開關與限流實測

2026-12-19 · [工作項目](replacement-tasks.md) · [驗收矩陣](replacement-acceptance.md)

測試站為本機 king-local，兩套 Kong OSS 3.9.5。UI 與 BFF 建置來源為 8b5aac7，LDAP 案例採 8b1d4d9。PROD 是本機模擬。這份紀錄只涵蓋該版，不代表後續批次或正式環境已放行。

| 案例 | 修正與重現 | 結果 |
| --- | --- | --- |
| B11-01 | 1f11790 修正 OIDC 回跳遺失父項。初測以完整標籤查找 Global，因附帶說明文字誤判，改查可見性和單選狀態 | Chrome 與 WebKit 的 LDAP DEV、模擬 PROD 測試通過。另驗證合法全域、Route、Service 畫面及無效參數拒絕 |
| B11-02 | 22d0464、8b5aac7 修正回寫整列與自訂 Redis 阻擋開關。開頁後外部修改標籤再停用、啟用 | Chrome 全域及 Route 只 PATCH enabled，保留新標籤。模擬 PROD 取消無寫入，預覽後異動回 409 並重讀，重新預覽後成功 |
| B11-03 | e8ed215 修正 Redis 預設欄位。用新計數器，在同分鐘送 61 次，另修改 minute 與測試自訂 Redis | local、cluster 均為 60 次 200、一次 429。60 改 61 未送 Redis。自訂設定遭 400 且原值保留，不相容的 Consumer 範圍無寫入 |

重跑登入案例前確認互動站的 UI 和 BFF 版本。使用專案 Playwright 指定的瀏覽器快取。此次本機分別使用以下指令。

```sh
KING_SMOKE_CHROME=1 node tests/playwright/king-ldap.mjs chromium
PLAYWRIGHT_BROWSERS_PATH=/tmp/king-local-browsers node tests/playwright/king-ldap.mjs webkit
```

開關與限流採一次性實機測資，依上表及驗收矩陣重做。10 筆成功請求的 intent、result 配對，兩筆拒絕未記成功。測後比對兩個環境資源無新增、刪除或修改。其他容器、資料卷及站台設定維持原狀。未收錄原始請求與機密。

回退時先依[維運程序](../operations.md)停止相關寫入，保留查核管道。不得讓缺少父項的連結默認套用全域外掛。

六案斷言與測資清理通過後，一次性補測的 Node 程序仍未自行退出。確認 Chrome 已結束後終止該程序，外層退出碼為 143。LDAP 初次執行中 Chrome 通過後因缺少預設 WebKit 路徑退出 1，另指定快取補跑 WebKit 退出 0。
