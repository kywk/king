# King 開發與測試

接手先看[交接清單](docs/development/handoff.md)。工具版本、安裝與完整執行方式在 [README](README.md#king-快速驗證)。公司版整合使用 Node.js 22.23.2 和 pnpm 9.9.0，原版基線與 UI 映像建置仍使用 Node.js 18.20.4。根目錄的 .nvmrc 沿用上游版本。

## 依修改範圍選擇驗證

| 修改範圍 | 從根目錄執行 | 注意事項 |
| --- | --- | --- |
| 後端單一套件 | `(cd backend && env -u GOROOT go test ./gateway)` | 換成受影響的套件。store 的真實資料庫測試須使用隔離庫 |
| 前端 | `pnpm lint`、`pnpm build` | 包含 Vue 型別、Playwright 型別與樣式檢查 |
| 擴充與導覽 | 一個終端執行 `pnpm exec vite preview --host 127.0.0.1 --strictPort --port 19381`，另一個執行 `KING_UI_URL=http://127.0.0.1:19381 pnpm exec playwright test src/extensions --workers=1 --reporter=list` | 先建置並安裝瀏覽器。結束時關閉預覽程序 |
| 唯讀與整合 | 依[隔離實驗室](deploy/local/README.md)啟動後執行 `env -u GOROOT bash deploy/local/check.sh read` 或完整驗證 | 測試本身會建立暫存管理庫，兩套 Gateway 由 lab.py 管理 |
| 復原 | `bash deploy/local/recovery.sh` | 自建無外部網路的 PostgreSQL，驗證還原、稽核及舊登入失效 |

上游 tests/playwright/specs 內含批次清除資料的案例。公司版回歸使用以上 King 專屬指令，勿對共用 Gateway 執行上游全套測試。重現原版操作時使用[原版基線腳本](tests/playwright/king-baseline.mjs)與獨立建置的官方 dist。
