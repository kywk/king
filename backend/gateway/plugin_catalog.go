package gateway

const OSSPluginVersion = "3.9.5"

type PluginScope uint8

const (
	PluginGlobal PluginScope = 1 << iota
	PluginService
	PluginRoute
	PluginConsumer

	pluginGSR  = PluginGlobal | PluginService | PluginRoute
	pluginGSRC = pluginGSR | PluginConsumer
)

// PluginBaseline describes schema support only. A match grants no access.
type PluginBaseline struct {
	Name         string
	Version      string
	Scopes       PluginScope
	Risk         string
	Dependencies string
	DefaultRead  bool
	DefaultWrite bool
}

// OSSPluginCatalog returns an independent snapshot, including unloaded plugins.
func OSSPluginCatalog() []PluginBaseline {
	entry := func(name string, scopes PluginScope, risk, dependencies string) PluginBaseline {
		return PluginBaseline{Name: name, Version: OSSPluginVersion, Scopes: scopes, Risk: risk, Dependencies: dependencies}
	}
	return []PluginBaseline{
		entry("acl", pluginGSR, "授權繞過", "身分驗證、Consumer ACL 群組"),
		entry("acme", PluginGlobal, "私鑰與憑證更新", "ACME CA、網域驗證與儲存後端"),
		entry("ai-prompt-decorator", pluginGSRC, "提示詞注入", "相容的 LLM 請求格式"),
		entry("ai-prompt-guard", pluginGSRC, "誤擋或漏擋提示詞", "提示詞格式與正規表示式"),
		entry("ai-prompt-template", pluginGSRC, "模板變數洩漏", "模板與請求參數"),
		entry("ai-proxy", pluginGSRC, "金鑰與提示詞外送", "模型端點與供應商驗證"),
		entry("ai-request-transformer", pluginGSR, "請求內容外送與改寫", "模型端點與供應商驗證"),
		entry("ai-response-transformer", pluginGSRC, "回應內容外送與改寫", "模型端點與供應商驗證"),
		entry("aws-lambda", pluginGSRC, "雲端憑證與函式執行", "AWS IAM、區域與 Lambda 函式"),
		entry("azure-functions", pluginGSRC, "函式金鑰與遠端執行", "Azure Functions 端點與驗證"),
		entry("basic-auth", pluginGSR, "帳密外洩", "Consumer 帳密與 TLS"),
		entry("bot-detection", pluginGSR, "偽造 User-Agent 或誤擋", "User-Agent 規則"),
		entry("correlation-id", pluginGSRC, "識別碼偽造或跨系統追蹤", "上下游標頭約定"),
		entry("cors", pluginGSR, "跨來源資料外洩", "瀏覽器預檢與來源政策"),
		entry("datadog", pluginGSRC, "指標與標籤外送", "DogStatsD 接收端"),
		entry("file-log", pluginGSRC, "自訂 Lua、敏感紀錄與磁碟耗盡", "可寫路徑與輪替"),
		entry("grpc-gateway", pluginGSRC, "本機檔案讀取與轉碼錯誤", "proto 檔與 gRPC 上游"),
		entry("grpc-web", pluginGSRC, "跨來源存取與轉碼錯誤", "gRPC 上游，轉碼時需 proto"),
		entry("hmac-auth", pluginGSR, "簽章密鑰與重放", "Consumer 憑證與時鐘同步"),
		entry("http-log", pluginGSRC, "自訂 Lua、驗證資訊與紀錄外送", "HTTP 接收端與網路政策"),
		entry("ip-restriction", pluginGSRC, "來源偽造或誤擋", "可信代理與實際來源 IP"),
		entry("jwt", pluginGSR, "金鑰與權杖驗證錯誤", "Consumer JWT 憑證與簽章演算法"),
		entry("key-auth", pluginGSR, "API 金鑰外洩", "Consumer 金鑰與傳輸保護"),
		entry("ldap-auth", pluginGSR, "目錄帳密外洩", "LDAP 目錄與 TLS"),
		entry("loggly", pluginGSRC, "自訂 Lua、權杖與紀錄外送", "Loggly 接收端與權杖"),
		entry("oauth2", pluginGSR, "用戶端密鑰與權杖發放", "傳統資料庫模式、OAuth 應用與 HTTPS"),
		entry("opentelemetry", pluginGSRC, "追蹤內容與驗證標頭外送", "OTLP 接收端與追蹤設定"),
		entry("post-function", pluginGSR, "任意 Lua 程式碼執行", "非受信任程式碼政策與執行階段"),
		entry("pre-function", pluginGSR, "任意 Lua 程式碼執行", "非受信任程式碼政策與執行階段"),
		entry("prometheus", pluginGSRC, "指標曝露與高基數", "指標端點與抓取權限"),
		entry("proxy-cache", pluginGSRC, "跨使用者快取洩漏", "共享記憶體與快取鍵"),
		entry("rate-limiting", pluginGSRC, "誤限流與 Redis 憑證外洩", "依政策使用本機計數、資料庫或 Redis"),
		entry("redirect", pluginGSRC, "開放重新導向", "目標網址與路徑規則"),
		entry("request-size-limiting", pluginGSRC, "誤擋或資源耗盡", "請求大小與長度標頭政策"),
		entry("request-termination", pluginGSRC, "中斷流量或回傳敏感內容", "狀態碼與回應內容"),
		entry("request-transformer", pluginGSRC, "覆寫驗證標頭與請求內容", "請求格式與轉換順序"),
		entry("response-ratelimiting", pluginGSRC, "配額誤算與 Redis 憑證外洩", "上游配額標頭與計數後端"),
		entry("response-transformer", pluginGSRC, "回應內容與標頭洩漏", "回應格式與轉換順序"),
		entry("session", pluginGSR, "工作階段密鑰與 Cookie 洩漏", "驗證外掛與工作階段儲存策略"),
		entry("standard-webhooks", pluginGSR, "簽章密鑰與重放", "Webhook 發送端與時鐘同步"),
		entry("statsd", pluginGSRC, "指標外送與高基數", "StatsD 接收端"),
		entry("syslog", pluginGSRC, "自訂 Lua 與敏感紀錄", "本機 syslog"),
		entry("tcp-log", pluginGSRC, "自訂 Lua 與紀錄外送", "TCP 接收端"),
		entry("udp-log", pluginGSRC, "自訂 Lua、紀錄外送與遺失", "UDP 接收端"),
		entry("zipkin", pluginGSRC, "追蹤資料外送", "Zipkin 接收端與取樣設定"),
	}
}

// LookupOSSPlugin requires an exact name and version. Read and write remain
// denied until independently registered and authorized by the caller.
func LookupOSSPlugin(name, version string) (PluginBaseline, bool) {
	for _, plugin := range OSSPluginCatalog() {
		if plugin.Name == name && plugin.Version == version {
			return plugin, true
		}
	}
	return PluginBaseline{}, false
}
