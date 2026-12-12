#!/usr/bin/env bash
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
case ${2:-monthly} in
  monthly) title='每月上游差異' ;;
  security) title='優先審查安全修補' ;;
  *) echo '使用方式：bash scripts/upstream/report.sh [候選 ref] [monthly|security]' >&2; exit 2 ;;
esac

# v3.9.0.0，採用新基準後經審查更新。
base=$(git rev-parse --verify '3430b0b56d335b570efbf30878bb7973c5ab22bd^{commit}')
candidate=$(git rev-parse --verify --end-of-options "${1:-upstream/main}^{commit}")
company=$(git rev-parse --verify 'HEAD^{commit}')
range="$base..$candidate"

# 將上游標題與路徑限制在 Markdown 縮排程式碼區塊內。
block() {
  awk '{print "    " $0} END {if (!NR) print "    無"}'
}

changes() {
  printf '\n## %s\n\n' "$1"
  shift
  git diff --no-renames --name-status "$base" "$candidate" -- "$@" | block
}

printf '# King %s（%s UTC）\n\n' "$title" "$(date -u +%F)"
printf -- '- 採用基準 `%s`\n- 官方候選 `%s`\n- 公司版 `%s`\n' "$base" "$candidate" "$company"
printf -- '- 候選新增 %s 筆提交\n\n' "$(git rev-list --count "$range")"
git diff --shortstat "$base" "$candidate" | block

echo
echo '## 安全公告與修補線索'
echo
echo '依提交訊息篩選，無命中仍須核對官方公告、受影響版本與實際修補 SHA。'
echo
git log --format='%H %s' -i -E --grep='CVE-|GHSA-|security|vulnerab|audit[- ]fix|XSS|CSRF' "$range" | block

changes '官方前端整合點' src/{main.ts,config.ts,App.vue,router.ts,registerGlobalComponents.ts} \
  src/services/apiService.ts src/composables/useBaseGeneralConfig.ts src/pages/plugins/{Select,Form}.vue
changes '相依套件、鎖檔與授權' .nvmrc .npmrc pnpm-workspace.yaml ':(glob)**/package.json' \
  ':(glob)**/pnpm-lock.yaml' ':(glob)**/LICENSE*' ':(glob)**/NOTICE*'
changes 'API 契約與型別' docs/api backend src/services src/stores/types.ts src/types \
  ':(glob)**/*schema*' ':(glob)**/*openapi*' ':(glob)**/*.d.ts'
changes '回歸測試與 CI' tests .ci .github

echo
echo '## 公司版與候選皆有異動的路徑（待檢查衝突）'
echo
for revision in "$candidate" "$company"; do
  git diff --no-renames --name-only "$base" "$revision"
done | LC_ALL=C sort | uniq -d | block

changes '全部上游異動' .
cat <<'REVIEW'

## 人工審查紀錄

- Gateway 與外掛版本、公告編號、修補適用性及相依授權影響待確認。
- 對照公司 docs/api/openapi.yaml 與代理規格，記錄整合衝突、回歸案例、結果及失敗原因。
- 每項填寫採用／暫緩／略過、理由、負責人及追蹤項。通過相容性測試與人工審查後才可合併。
REVIEW
