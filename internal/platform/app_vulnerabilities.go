package platform

import "strings"

// App vulnerability taxonomy used by the client-side workbench. Keep the ids in
// sync with web/src/appVulnerabilities.ts; Chinese labels are accepted by the
// API so existing reports can be classified without a translation layer.
type AppVulnerabilityCategory struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
}

var AppVulnerabilityCategories = []AppVulnerabilityCategory{
	{ID: "information_disclosure", Label: "信息泄漏", Hint: "凭证、隐私数据、内部配置或业务数据的未授权暴露。"},
	{ID: "code_execution", Label: "代码执行", Hint: "命令、脚本、动态加载或反序列化到达可控执行。"},
	{ID: "mitm", Label: "中间人攻击", Hint: "明文传输、信任任意证书或缺失完整性校验导致可拦截篡改。"},
	{ID: "remote_dos", Label: "远程拒绝服务", Hint: "远程输入导致崩溃、资源耗尽或持续不可用。"},
	{ID: "component_security", Label: "组件安全", Hint: "导出组件、Intent、Provider、Receiver 或 Service 边界问题。"},
	{ID: "other", Label: "其他", Hint: "无法归入现有类别的有效问题，仍需证据闭环。"},
	{ID: "algorithm_security", Label: "算法安全", Hint: "弱算法、错误模式、密钥管理或可预测随机数。"},
	{ID: "logic_flaw", Label: "逻辑漏洞", Hint: "业务状态、权限、金额、次数或流程绕过。"},
	{ID: "signature_security", Label: "签名安全", Hint: "APK 签名校验缺失、调试签名、签名绕过或完整性校验缺陷。"},
	{ID: "configuration_security", Label: "配置安全", Hint: "Manifest、网络安全配置、调试开关、备份或权限配置风险。"},
	{ID: "webview_security", Label: "WebView安全", Hint: "JSBridge、origin 校验、文件访问、CSP 或 WebView 加载边界问题。"},
}

var appVulnerabilityAliases = map[string]string{
	"privacy_disclosure":   "information_disclosure",
	"sensitive_data":       "information_disclosure",
	"rce":                  "code_execution",
	"man_in_the_middle":    "mitm",
	"denial_of_service":    "remote_dos",
	"exported_component":   "component_security",
	"crypto_security":      "algorithm_security",
	"business_logic":       "logic_flaw",
	"authorization_bypass": "logic_flaw",
	"configuration":        "configuration_security",
	"webview":              "webview_security",
}

func normalizeAppVulnerability(value string) (AppVulnerabilityCategory, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return AppVulnerabilityCategory{}, false
	}
	if alias, ok := appVulnerabilityAliases[strings.ToLower(value)]; ok {
		value = alias
	}
	for _, category := range AppVulnerabilityCategories {
		if value == category.ID || value == category.Label {
			return category, true
		}
	}
	return AppVulnerabilityCategory{}, false
}
