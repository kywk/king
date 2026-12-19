# Repository Guidelines

## Project Structure

King 以 Kong Manager OSS v3.9.0.0 為基準。先讀[目前交接與待辦](docs/development/handoff.md)，再從[文件索引](docs/README.md)及[分工任務](docs/development/tasks.md)選取當批必要文件。保留上游前端目錄，新增功能依實作批次放在 `src/extensions/`、`backend/`、`deploy/`。測試資料靠近對應測試，勿放入真實憑證、客戶資料或未去敏的 HTTP 紀錄。

## Local Development and Verification

依 [King B1 官方前端基線](README.md#king-b1-官方前端基線) 使用 Node.js 18.20.4 與 pnpm 9.9.0。在根目錄依序執行 `HUSKY=0 pnpm install --frozen-lockfile`、`pnpm --dir tests/playwright install --frozen-lockfile`、`pnpm lint`、`pnpm build`。四步實測退出碼均為 0。重現基線時不得升級套件或改寫任一鎖檔。

公司版由根目錄執行 [README](README.md) 的隔離測試流程。單一模組先驗證受影響範圍，跨層整合才跑 `env -u GOROOT KING_FULL_TEST=1 bash deploy/local/check.sh all`。勿將原版批次清除測試指到共用環境。

含真實 LDAP federation 的互動式本機環境由根目錄執行 `python3 deploy/local/interactive/run.py up`，依[本機測試站手冊](deploy/local/interactive/README.md)驗證。此站使用專屬連接埠及持久資料卷，可與原有快速驗證流程並存。

For documentation changes, run `ls -la` from the workspace root to check referenced paths and preview the Markdown to verify headings and links.

When introducing a toolchain, document its prerequisites, installation steps, and exact commands in `README.md`. Run each command from a clean checkout and record the expected result. Update this guide with the verified commands.

## Coding Style and Testing

Use the language’s standard formatter and commit any project-specific settings so contributors can reproduce indentation and naming choices. Keep formatting changes separate from behavioral changes.

上游瀏覽器測試位於 `tests/playwright/`。公司版依[分批驗收案例](docs/development/acceptance.md)驗證，新增一般單選優先使用原生 HTML select，Chromium 與 WebKit 都要檢查同列高度及鍵盤操作。 Add a test for the first runnable feature. Name tests after observable behavior, such as `rejects_empty_input`. For bug fixes, verify that the regression test fails before the fix and passes afterward.

## Commits and Pull Requests

保留官方歷史與版本標籤，`upstream` 僅用於抓取。主代理及子代理每次提交前必須載入並遵循 `smart-commit`，包含機密掃描與提交訊息格式。建立 worktree 時放在 `~/workspace/worktrees/king/` 下。

Describe the change and its purpose in the pull request. Include verification commands and results, link related issues, and attach screenshots for visible UI changes.
