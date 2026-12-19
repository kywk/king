# King

**B11–B22 本機整合版，尚未核准公司上線。** 先看[交付與限制](docs/development/delivery-replacement.md)、[OSS 操作差異](docs/development/parity-delta.md)及[開發交接](docs/development/handoff.md)。測試入口見[開發指南](DEVELOPMENT.md)。

以 Kong Manager OSS v3.9.0.0 維護的獨立管理介面。從[B7–B10 交付紀錄](docs/development/next.md)、[系統架構](docs/architecture/system.md)、[公司外掛擴充](docs/architecture/extensions.md)或[部署手冊](deploy/release/README.md)開始。公司版只連同源 Go BFF，預設唯讀。

## King 本機互動測試（含 LDAP）

需 Docker Engine（OrbStack 或 Docker Desktop）、Compose、Python 3.9 以上及 OpenSSL。首次啟動會依既有鎖檔建置 UI 與 BFF 映像，建立兩套 Kong OSS 3.9.5、獨立 PostgreSQL 管理庫、LLDAP 及 Keycloak。預留約 4 GB Docker 記憶體，首次需可下載映像和套件。

```sh
python3 deploy/local/interactive/run.py up
python3 deploy/local/interactive/run.py status
```

完成後開啟 [King](https://127.0.0.1:19444)，以 `~/.local/state/king-local/accounts.json` 中的 `king-admin` 初始密碼登入。這個環境保留資料卷，適合日常前端開發與人工測試。[本機測試站手冊](deploy/local/interactive/README.md)列出 LDAP 管理介面、Kong Proxy 與 Admin API 位址、帳號權限、停止與瀏覽器驗收指令。

## King 快速驗證

根目錄需 Node.js 22.23.2、pnpm 9.9.0（含子命令）、Go 1.25、Python 3.9 以上、Bash、OpenSSL、curl、Docker 與 Compose。確認 18001、28001、19190、19191、19443 可供本機使用。僅在專用測試環境執行，下列流程會在兩套隔離 Gateway 建立測資，結束時刪除這兩套測試資料卷。

```bash
set -e
HUSKY=0 pnpm install --frozen-lockfile
pnpm --dir tests/playwright install --frozen-lockfile
PLAYWRIGHT_SKIP_BROWSER_GC=1 pnpm --dir tests/playwright exec playwright install chromium webkit
pnpm lint
pnpm build
python3 deploy/local/lab.py up
trap 'python3 deploy/local/lab.py down' EXIT
env -u GOROOT KING_FULL_TEST=1 bash deploy/local/check.sh all
```

請將上述命令放在獨立 Bash 腳本或子 Shell 執行，讓 EXIT 清理生效。預期兩套 Kong 3.9.5、Go 測試及 Chromium、WebKit 通過，最後顯示 `Audited changes: 18`。如需單驗停寫，在實驗環境運行期間使用 `env -u GOROOT bash deploy/local/check.sh read`。測試程序會自行關閉，長駐服務請參考[部署手冊](deploy/release/README.md)。

> 以下保留上游說明，描述官方原版。公司版請勿依原版指示對外開放 Admin API，亦勿在共享 Gateway 執行官方清除資料的測試。

# Kong Manager OSS

[Installation](#getting-started) | [Provide feedback](https://github.com/Kong/kong-manager/issues/new/choose) | [Ask a question](https://join.slack.com/t/kongcommunity/shared_invite/zt-1s4nb74vo-jLdMEk8MoTm~uMWYMMLPWg) | [Contributing](#contributing) | [Blog](https://konghq.com/blog)

![Kong Manager OSS - Plugin list](./media/Plugin%20list.png)

Kong Manager OSS, a **free** and **open-source** UI for [Kong](https://github.com/kong/kong), the world's most used open source API Gateway.

Built and maintained with ❤️ by the team at Kong.

## Features

Kong Manager OSS allows you to view and edit all Kong Gateway objects using the admin API. It interacts directly with the Kong admin API and does not require a separate database.

![Kong Manager OSS - Service edit](./media/Service%20edit.png)

> **Important:** Kong Manager OSS is only compatible in Kong Gateway 3.4+

Kong Manager OSS is bundled with Kong Gateway, see [Getting Started](#getting-started) for information on how to use it. To run Kong Manager OSS locally, please see the [contributing](#contributing) section.

## King B1 官方前端基線

在乾淨的 macOS arm64 工作樹驗證，前端原始碼、套件清單與兩份鎖檔均與 Kong Manager OSS `v3.9.0.0` 一致。請先依 `.nvmrc` 與根目錄 `package.json` 的 `packageManager` 選用 Node.js 18.20.4 和 pnpm 9.9.0。在專案根目錄執行以下指令，安裝與建置不需啟動 Gateway。

```sh
node -v  # v18.20.4
pnpm -v  # 9.9.0
HUSKY=0 pnpm install --frozen-lockfile
pnpm --dir tests/playwright install --frozen-lockfile
pnpm lint
pnpm build
```

`HUSKY=0` 可避免安裝時變更共用的 Git hooks 設定。根目錄與 `tests/playwright/` 各有一份格式為 `9.0` 的 `pnpm-lock.yaml`。兩次安裝均退出 0，鎖檔未變。第二次安裝提供 `@playwright/test` 1.49.0，供 lint 檢查測試程式的型別。雙瀏覽器驗收另見 [T1-03](docs/development/tasks.md#b1-原版重現)。

- `pnpm lint` 退出碼為 0，ESLint、Vue 與 Playwright 型別檢查、Stylelint 均通過。
- `pnpm build` 退出碼為 0，Vite 5.4.6 產生 `dist/`。上游已有四項警告：`/kconfig.js` 缺少 `type="module"` 而未打包、Browserslist 的 `caniuse-lite` 過舊、內嵌 PNG 的資料網址留待執行時解析，以及部分 JavaScript 分塊壓縮後超過 500 kB。重現基線時請保留鎖定版本。

## Getting Started

To use Kong Manager OSS you'll need a running Kong Gateway instance. This can be a local instance or running on a remote server.

### Local testing

The quickest way to get started is using the quickstart script:

```bash
curl -Ls https://get.konghq.com/quickstart | bash -s -- -i kong -t latest
```

Finally, visit https://localhost:8002 to view Kong Manager.

### Server usage

Kong Manager OSS is intended to be a local testing tool. However, you can also use it on a public server.

> If running Kong Manger OSS on a public server, ensure that ports `8001` and `8002` are only accessible to your IP address

To access Kong Manager OSS from a remote machine, ensure that `admin_listen` and `admin_gui_listen` are binding to `0.0.0.0` rather than `127.0.0.1` in `kong.conf` and restart your Kong Gateway instance.

## Why do I need this?

You've been using the admin API just fine for years. Why would you want to use a UI?

Kong Manager OSS is a great way to see your Kong Gateway configuration at glance. You can see the routes and plugins configured on a service and drill in to the configuration of each in a single click.

In addition, the plugin configuration UI provides instructions for each configuration option. You can configure a plugin using the UI with helpful tooltips before running `deck dump` to see the final configuration values.

![Kong Manager OSS - Plugin configuration tooltip](./media/Plugin%20configuration%20tooltip.png)

## Contributing

Kong Manager OSS is written in JavaScript. It uses Vue for it's UI components, and `pnpm` for managing dependencies. To build Kong Manager OSS locally please ensure that you have `node.js 18+` and `pnpm` installed.

You'll also need a running Kong Gateway instance. See [local testing](#local-testing) for a one-line solution. Alternatively, you can [build Kong Gateway from source](https://github.com/Kong/kong/tree/master/build).

Once Kong Gateway is running, run the following command to start the development server:

```bash
pnpm && pnpm serve
```

Kong Manager OSS is now available at http://localhost:8080
