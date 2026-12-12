# King 上游差異報告

在完整的 King 工作樹根目錄以 Bash 和 Git 執行。腳本只讀取本機 Git 物件，使用已抓取的候選版本，未提交變更不列入公司版。

```sh
bash scripts/upstream/report.sh upstream/main
bash scripts/upstream/report.sh upstream/main security
```

## 公司 CI

將 [King upstream report](../../.github/workflows/king-upstream.yml) 放在公司私有倉庫的預設分支並啟用 Actions。每月 1 日台北時間 09:17 排程比對官方 main。公司尚未採用新版本前，基準固定為 v3.9.0.0。採用後一併審查更新腳本中的基準 SHA。

收到安全公告時立即在 Actions 選 **King upstream report → Run workflow**，使用預設分支，候選填官方完整分支或標籤名稱，例如 `refs/heads/main` 或 `refs/tags/v3.9.0.0`。抓取或解析失敗時工作失敗，修正後重跑。

## 審查

在執行摘要查看兩端及公司版 SHA、修補線索、整合點、鎖檔、契約與重疊路徑。用 `git diff <基準SHA> <候選SHA> -- <路徑>` 查內容。關鍵字僅供初篩，重疊路徑也須人工判斷是否衝突。依[維運程序](../../docs/operations.md#每月上游差異報告)在內部追蹤項補齊審查紀錄。

公司流程只有讀取內容權限，不執行候選程式、不合併、不推送、不發行、不傳訊。保留的官方流程包含回補、測試映像推送與發行，所有 job 僅限 `Kong/kong-manager`。
