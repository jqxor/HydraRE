package platform

import "testing"

func TestNormalizeAppVulnerability(t *testing.T) {
	for _, test := range []struct {
		value string
		id    string
		ok    bool
	}{
		{"信息泄漏", "information_disclosure", true},
		{"代码执行", "code_execution", true},
		{"中间人攻击", "mitm", true},
		{"远程拒绝服务", "remote_dos", true},
		{"组件安全", "component_security", true},
		{"其他", "other", true},
		{"算法安全", "algorithm_security", true},
		{"逻辑漏洞", "logic_flaw", true},
		{"签名安全", "signature_security", true},
		{"配置安全", "configuration_security", true},
		{"WebView安全", "webview_security", true},
		{"webview_security", "webview_security", true},
		{"", "", false},
		{"not-a-category", "", false},
	} {
		category, ok := normalizeAppVulnerability(test.value)
		if ok != test.ok || (ok && category.ID != test.id) {
			t.Fatalf("normalize(%q) = %q,%v; want %q,%v", test.value, category.ID, ok, test.id, test.ok)
		}
	}
}
