package dns_response

import (
	"ccdns/pkg/database/mysql"
	"log"
	"regexp"
	"strings"
)

func InitRuleMatcher() {
	matcherOnce.Do(func() {
		globalRuleMatcher = &RuleMatcher{
			rules: []mysql.DNSForwardRule{},
		}
		// 从数据库加载规则
		err := globalRuleMatcher.ReloadRules()
		if err != nil {
			return
		}
	})
}

func GetRuleMatcher() *RuleMatcher {
	if globalRuleMatcher == nil {
		InitRuleMatcher()
	}
	return globalRuleMatcher
}

// ReloadRules 从数据库重新加载规则
func (rm *RuleMatcher) ReloadRules() error {
	var rules []mysql.DNSForwardRule

	// 从数据库查询启用的规则，按优先级排序
	err := mysql.GetDB().Where("enabled = ?", true).
		Order("priority ASC, id ASC").
		Find(&rules).Error

	if err != nil {
		return err
	}

	rm.rulesMu.Lock()
	rm.rules = rules
	rm.rulesMu.Unlock()

	log.Printf("✅ 已加载 %d 条DNS转发规则", len(rules))
	return nil
}

// MatchDomain 匹配域名并返回对应的上游组
func (rm *RuleMatcher) MatchDomain(domain string) *mysql.DNSForwardRule {
	rm.rulesMu.RLock()
	defer rm.rulesMu.RUnlock()
	log.Printf("🔍 开始匹配域名: %s, 当前规则数: %d", domain, len(rm.rules))

	domain = strings.ToLower(strings.TrimSuffix(domain, "."))

	// 按优先级遍历规则
	for _, rule := range rm.rules {
		log.Printf("  检查规则: %s (pattern=%s, type=%s, enabled=%v)",
			rule.Name, rule.Pattern, rule.MatchType, rule.Enabled)
		if rm.isMatch(domain, rule) {
			return &rule
		}
	}

	return nil // 没有匹配规则
}

func (rm *RuleMatcher) GetDomainUpstreamDns(domain string) *mysql.JSONArray {
	rm.rulesMu.RLock()
	defer rm.rulesMu.RUnlock()
	log.Printf("🔍 开始匹配域名: %s, 当前规则数: %d", domain, len(rm.rules))

	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	// 按优先级遍历规则
	for i, rule := range rm.rules {
		log.Printf("  检查规则: %s (pattern=%s, type=%s, enabled=%v)",
			rule.Name, rule.Pattern, rule.MatchType, rule.Enabled)
		if rm.isMatch(domain, rule) {
			return &rm.rules[i].UpstreamDns
		}
	}

	return nil // 没有匹配规则

}

// isMatch 判断域名是否匹配规则
func (rm *RuleMatcher) isMatch(domain string, rule mysql.DNSForwardRule) bool {
	// 标准化域名：转小写，去掉末尾的点
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))

	// 标准化 pattern：转小写
	pattern := strings.ToLower(rule.Pattern)

	log.Printf("    isMatch: domain=%s, pattern=%s, type=%s", domain, pattern, rule.MatchType)

	switch rule.MatchType {
	case "all":
		// . 匹配所有域名
		return pattern == "."

	case "exact":
		// 精确匹配
		patternClean := strings.TrimSuffix(pattern, ".")
		return domain == patternClean

	case "suffix":
		// 后缀匹配：example.com 匹配 www.example.com, api.example.com, example.com
		patternClean := strings.TrimSuffix(pattern, ".")
		return domain == patternClean || strings.HasSuffix(domain, "."+patternClean)

	case "wildcard":
		// 通配符匹配：*.example.com 匹配 www.example.com，但不匹配 example.com
		patternClean := strings.TrimSuffix(pattern, ".")
		if strings.HasPrefix(patternClean, "*.") {
			suffix := patternClean[2:] // 去掉 *.
			// 只匹配子域名，不匹配根域名
			return strings.HasSuffix(domain, "."+suffix) && domain != suffix
		}
		return domain == patternClean

	case "regex":
		// 正则匹配
		matched, err := regexp.MatchString(pattern, domain)
		if err != nil {
			log.Printf("❌ 正则匹配失败: %v", err)
			return false
		}
		return matched

	default:
		log.Printf("    ⚠️  未知的匹配类型: %s", rule.MatchType)
		return false
	}
}
