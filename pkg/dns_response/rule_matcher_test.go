package dns_response

import (
	"ccdns/pkg/database/mysql"
	"testing"
)

func TestInitRuleMatcher(t *testing.T) {
	rm := &RuleMatcher{
		rules: []mysql.DNSForwardRule{
			{Name: "默认", Pattern: ".", MatchType: "all"},
			{Name: "精确", Pattern: "baidu.com", MatchType: "exact"},
			{Name: "后缀", Pattern: "google.com", MatchType: "suffix"},
			{Name: "通配", Pattern: "*.example.com", MatchType: "wildcard"},
		},
	}

	tests := []struct {
		domain   string
		expected string
	}{
		{"www.baidu.com", "默认"},   // 匹配 .
		{"baidu.com", "精确"},       // 精确匹配
		{"www.google.com", "后缀"},  // 后缀匹配
		{"api.google.com", "后缀"},  // 后缀匹配
		{"google.com", "后缀"},      // 后缀也匹配根域名
		{"www.example.com", "通配"}, // 通配符匹配
		{"api.example.com", "通配"}, // 通配符匹配
		{"example.com", "默认"},     // 通配符不匹配根域名，走默认
		{"unknown.com", "默认"},     // 未知域名走默认
	}

	for _, tt := range tests {
		result := rm.MatchDomain(tt.domain)
		if result == nil || result.Name != tt.expected {
			t.Errorf("域名 %s 期望匹配 %s，实际匹配 %v",
				tt.domain, tt.expected, result)
		} else {
			t.Logf("✅ %s -> %s", tt.domain, result.Name)
		}
	}

}
