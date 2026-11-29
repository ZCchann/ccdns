package dns_response

import (
	"ccdns/initialize/conf"
	"ccdns/initialize/version"
	"ccdns/pkg/database/mysql"
	"ccdns/pkg/resolver"
	"ccdns/pkg/utils"
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/levigross/grequests/v2"
)

// InitRuleMatcherV2 初始化规则匹配器
func InitRuleMatcherV2() {
	matcherOnce.Do(func() {
		globalRuleMatcherV2 = &RuleMatcherV2{
			rules:         []mysql.DNSForwardRule{},
			exactRules:    make(map[string]*mysql.DNSForwardRule),
			suffixRules:   []*mysql.DNSForwardRule{},
			wildcardRules: []*mysql.DNSForwardRule{},
			regexRules:    []*mysql.DNSForwardRule{},
			matchCache:    make(map[string]*mysql.DNSForwardRule),
			maxCacheSize:  100000, // 缓存 10万 条匹配结果
		}
		log.Println("✅ 规则匹配器已初始化（等待控制器推送规则）")
	})
}

func GetRuleMatcherV2() *RuleMatcherV2 {
	if globalRuleMatcherV2 == nil {
		InitRuleMatcherV2()
	}
	return globalRuleMatcherV2
}

func (rm *RuleMatcherV2) LoadRules(rules []mysql.DNSForwardRule) {
	rm.rulesMu.Lock()
	defer rm.rulesMu.Unlock()

	// 保存原始规则
	rm.rules = rules

	// 清空所有缓存
	rm.exactRules = make(map[string]*mysql.DNSForwardRule)
	rm.suffixRules = make([]*mysql.DNSForwardRule, 0, len(rules))
	rm.wildcardRules = make([]*mysql.DNSForwardRule, 0, len(rules))
	rm.regexRules = make([]*mysql.DNSForwardRule, 0, len(rules))
	rm.defaultRule = nil

	// 清空匹配缓存
	rm.matchCacheMu.Lock()
	rm.matchCache = make(map[string]*mysql.DNSForwardRule)
	rm.matchCacheMu.Unlock()

	// 按类型分类规则（规则已排序，保持顺序）
	for i := range rules {
		rule := &rules[i] // 使用指针

		// 跳过未启用的规则
		if !rule.Enabled {
			continue
		}

		switch rule.MatchType {
		case "exact":
			// 精确匹配：放入 map
			pattern := strings.ToLower(strings.TrimSuffix(rule.Pattern, "."))
			// 如果有多个相同 pattern，保留优先级高的（先出现的）
			if _, exists := rm.exactRules[pattern]; !exists {
				rm.exactRules[pattern] = rule
			}

		case "suffix":
			rm.suffixRules = append(rm.suffixRules, rule)

		case "wildcard":
			rm.wildcardRules = append(rm.wildcardRules, rule)

		case "regex":
			rm.regexRules = append(rm.regexRules, rule)

		case "all":
			// 默认规则（取第一个，因为已排序）
			if rm.defaultRule == nil {
				rm.defaultRule = rule
			}
		}
	}

	log.Printf("✅ 已加载 %d 条规则 (exact=%d, suffix=%d, wildcard=%d, regex=%d, default=%v)",
		len(rules), len(rm.exactRules), len(rm.suffixRules), len(rm.wildcardRules),
		len(rm.regexRules), rm.defaultRule != nil)
}

// ReloadRules 重新加载规则（别名，保持兼容）
func (rm *RuleMatcherV2) ReloadRules(rules []mysql.DNSForwardRule) {
	rm.LoadRules(rules)
}

// MatchDomain 匹配域名并返回对应的规则
func (rm *RuleMatcherV2) MatchDomain(domain string) *mysql.DNSForwardRule {
	// 标准化域名
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))

	// 🚀 先查匹配缓存
	rm.matchCacheMu.RLock()
	if cached, found := rm.matchCache[domain]; found {
		rm.matchCacheMu.RUnlock()
		DebugLogPrint(fmt.Sprintf("✓ 匹配缓存命中: %s -> %s", domain, cached.Name))
		return cached
	}
	rm.matchCacheMu.RUnlock()

	// 🔍 执行匹配
	rm.rulesMu.RLock()
	defer rm.rulesMu.RUnlock()

	var matched *mysql.DNSForwardRule

	// 1️⃣ 精确匹配（O(1)）
	if rule, found := rm.exactRules[domain]; found {
		matched = rule
		DebugLogPrint(fmt.Sprintf("📋 精确匹配: %s -> %s (优先级:%d)", domain, rule.Name, rule.Priority))
		goto CacheResult
	}

	// 2️⃣ 后缀匹配（按优先级遍历）
	for _, rule := range rm.suffixRules {
		if rm.isMatchSuffix(domain, rule) {
			matched = rule
			DebugLogPrint(fmt.Sprintf("📋 后缀匹配: %s -> %s (优先级:%d)", domain, rule.Name, rule.Priority))
			goto CacheResult
		}
	}

	// 3️⃣ 通配符匹配
	for _, rule := range rm.wildcardRules {
		if rm.isMatchWildcard(domain, rule) {
			matched = rule
			DebugLogPrint(fmt.Sprintf("📋 通配符匹配: %s -> %s (优先级:%d)", domain, rule.Name, rule.Priority))
			goto CacheResult
		}
	}

	// 4️⃣ 正则匹配
	for _, rule := range rm.regexRules {
		if rm.isMatchRegex(domain, rule) {
			matched = rule
			DebugLogPrint(fmt.Sprintf("📋 正则匹配: %s -> %s (优先级:%d)", domain, rule.Name, rule.Priority))
			goto CacheResult
		}
	}

	// 5️⃣ 默认规则
	if rm.defaultRule != nil {
		matched = rm.defaultRule
		DebugLogPrint(fmt.Sprintf("📋 默认规则: %s -> %s", domain, matched.Name))
		goto CacheResult
	}

	// ❌ 未匹配任何规则
	DebugLogPrint(fmt.Sprintf("❌ 未匹配任何规则: %s", domain))
	return nil

CacheResult:
	// 存入匹配缓存
	rm.addToMatchCache(domain, matched)
	return matched
}

// addToMatchCache 添加到匹配缓存
func (rm *RuleMatcherV2) addToMatchCache(domain string, rule *mysql.DNSForwardRule) {
	rm.matchCacheMu.Lock()
	defer rm.matchCacheMu.Unlock()

	// 简单容量控制
	if len(rm.matchCache) >= rm.maxCacheSize {
		log.Printf("⚠️  匹配缓存已满(%d)，清空缓存", rm.maxCacheSize)
		rm.matchCache = make(map[string]*mysql.DNSForwardRule)
	}

	rm.matchCache[domain] = rule
}

// isMatchSuffix 后缀匹配
func (rm *RuleMatcherV2) isMatchSuffix(domain string, rule *mysql.DNSForwardRule) bool {
	pattern := strings.ToLower(strings.TrimSuffix(rule.Pattern, "."))
	return domain == pattern || strings.HasSuffix(domain, "."+pattern)
}

// isMatchWildcard 通配符匹配
func (rm *RuleMatcherV2) isMatchWildcard(domain string, rule *mysql.DNSForwardRule) bool {
	pattern := strings.ToLower(strings.TrimSuffix(rule.Pattern, "."))
	if strings.HasPrefix(pattern, "*.") {
		suffix := pattern[2:]
		return strings.HasSuffix(domain, "."+suffix) && domain != suffix
	}
	return domain == pattern
}

// isMatchRegex 正则匹配
func (rm *RuleMatcherV2) isMatchRegex(domain string, rule *mysql.DNSForwardRule) bool {
	matched, err := regexp.MatchString(rule.Pattern, domain)
	if err != nil {
		log.Printf("❌ 正则匹配失败: pattern=%s, error=%v", rule.Pattern, err)
		return false
	}
	return matched
}

// ClearMatchCache 清空匹配缓存（当规则更新时调用）
func (rm *RuleMatcherV2) ClearMatchCache() {
	rm.matchCacheMu.Lock()
	rm.matchCache = make(map[string]*mysql.DNSForwardRule)
	rm.matchCacheMu.Unlock()
	log.Println("🗑️  已清空匹配缓存")
}

// GetRulesCount 获取当前规则数量
func (rm *RuleMatcherV2) GetRulesCount() int {
	rm.rulesMu.RLock()
	defer rm.rulesMu.RUnlock()
	return len(rm.rules)
}

// DownloadRules 从控制器下载规则表
func DownloadRules() error {
	cacheFile := "rule_matcher_v2.json"
	url := fmt.Sprintf("http://%s:5100/api/resolver/get_forward_rule", conf.Conf().ControllerIP)
	// 获取节点版本信息
	v := version.Get()

	resp, err := grequests.Get(context.Background(), url,
		grequests.FromRequestOptions(&grequests.RequestOptions{
			Headers: map[string]string{
				"X-API-Key": resolver.GetAPIKey(),
				// 上报节点版本信息
				"X-Node-Version": v.Version,
				"X-Git-Commit":   v.GitCommit,
			},
			RequestTimeout: 10 * time.Second,
		}),
	)
	if err != nil {
		log.Printf("⚠️ 从控制器获取转发规则失败: %v, 尝试加载本地缓存", err)
		return utils.LoadFromCache[mysql.DNSForwardRule](cacheFile, func(rules []mysql.DNSForwardRule) error {
			GetRuleMatcherV2().LoadRules(rules)
			return nil
		})
	}
	// 检查 HTTP 状态码
	if !resp.Ok {
		log.Printf("⚠️ 控制器获取转发规则返回错误状态: %d, 尝试加载本地缓存", resp.StatusCode)
		return utils.LoadFromCache[mysql.DNSForwardRule](cacheFile, func(rules []mysql.DNSForwardRule) error {
			GetRuleMatcherV2().LoadRules(rules)
			return nil
		})
	}

	// 解析规则
	var rules []mysql.DNSForwardRule
	if err := resp.JSON(&rules); err != nil {
		log.Printf("⚠️ JSON序列化规则失败: %v, 尝试加载本地缓存", err)
		return utils.LoadFromCache[mysql.DNSForwardRule](cacheFile, func(rules []mysql.DNSForwardRule) error {
			GetRuleMatcherV2().LoadRules(rules)
			return nil
		})
	}

	// ✅ 规则获取成功，加载到内存
	GetRuleMatcherV2().LoadRules(rules)
	log.Printf("✅ 从控制器加载了 %d 条获取转发规则", len(rules))

	// ✅ 保存到本地缓存
	if err := utils.SaveFiles(rules, cacheFile); err != nil {
		// 保存失败不影响主流程，只记录警告
		log.Printf("⚠️ 保存转发规则到本地缓存失败: %v (不影响运行)", err)
	} else {
		log.Printf("✅ 规则已缓存到本地: %s", cacheFile)
	}

	return nil
}
