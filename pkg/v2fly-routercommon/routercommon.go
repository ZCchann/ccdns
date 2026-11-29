package v2fly_routercommon

import (
	"ccdns/pkg/gfwlist"
	"fmt"
	"strings"

	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

// MatchDomain 快速匹配域名（O(1) 或 O(log n)）
func (r *GeoSiteReader) MatchDomain(siteCode, domain string) bool {
	// 格式化域名 处理不规范问题
	domain = gfwlist.NormalizeDomain(domain)
	// 自动转大写
	siteCode = strings.ToUpper(siteCode)
	domain = strings.ToLower(domain)

	r.mu.RLock()
	cache, exists := r.siteCache[siteCode]
	r.mu.RUnlock()

	if !exists {
		return false
	}

	// 1. Full 匹配 - O(1)
	if cache.FullDomains[domain] {
		return true
	}

	// 2. RootDomain 匹配 - O(1) + O(n) 最多域名层级次
	if cache.RootDomains[domain] {
		return true
	}

	// 检查父域名
	parts := strings.Split(domain, ".")
	for i := 1; i < len(parts); i++ {
		parentDomain := strings.Join(parts[i:], ".")
		if cache.RootDomains[parentDomain] {
			return true
		}
	}

	// 3. Plain 关键字匹配 - O(n)，但 n 通常很小
	for _, keyword := range cache.PlainKeywords {
		if strings.Contains(domain, keyword) {
			return true
		}
	}

	// 4. Regex 匹配 - O(m)，m 是正则数量
	for _, re := range cache.RegexRules {
		if re.MatchString(domain) {
			return true
		}
	}

	return false
}

// MatchDomainWithDetails 匹配域名并返回详细信息
func (r *GeoSiteReader) MatchDomainWithDetails(siteCode, domain string) (bool, string, *DomainRule) {
	siteCode = strings.ToUpper(siteCode)
	domain = strings.ToLower(domain)

	r.mu.RLock()
	cache, exists := r.siteCache[siteCode]
	r.mu.RUnlock()

	if !exists {
		return false, "", nil
	}

	// 遍历所有规则找到匹配的
	for i := range cache.AllRules {
		rule := &cache.AllRules[i]
		value := strings.ToLower(rule.Value)

		switch rule.Type {
		case routercommon.Domain_Full:
			if domain == value {
				return true, fmt.Sprintf("Full: %s", rule.Value), rule
			}

		case routercommon.Domain_RootDomain:
			if domain == value || strings.HasSuffix(domain, "."+value) {
				return true, fmt.Sprintf("RootDomain: %s", rule.Value), rule
			}

		case routercommon.Domain_Plain:
			if strings.Contains(domain, value) {
				return true, fmt.Sprintf("Plain: %s", rule.Value), rule
			}

		case routercommon.Domain_Regex:
			if rule.Regex != nil && rule.Regex.MatchString(domain) {
				return true, fmt.Sprintf("Regex: %s", rule.Value), rule
			}
		}
	}

	return false, "", nil
}

// GetSiteInfo 获取站点信息
func (r *GeoSiteReader) GetSiteInfo(siteCode string) map[string]interface{} {
	siteCode = strings.ToUpper(siteCode)

	r.mu.RLock()
	cache, exists := r.siteCache[siteCode]
	r.mu.RUnlock()

	if !exists {
		return nil
	}

	return map[string]interface{}{
		"code":        siteCode,
		"total":       len(cache.AllRules),
		"full":        len(cache.FullDomains),
		"root_domain": len(cache.RootDomains),
		"plain":       len(cache.PlainKeywords),
		"regex":       len(cache.RegexRules),
	}
}

// GetAllSiteCodes 获取所有站点代码
func (r *GeoSiteReader) GetAllSiteCodes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	codes := make([]string, 0, len(r.siteCache))
	for code := range r.siteCache {
		codes = append(codes, code)
	}
	return codes
}

// SearchSites 搜索站点
func (r *GeoSiteReader) SearchSites(keyword string) []string {
	keyword = strings.ToUpper(keyword)

	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []string
	for code := range r.siteCache {
		if strings.Contains(code, keyword) {
			results = append(results, code)
		}
	}
	return results
}

// GetStats 获取统计信息
func (r *GeoSiteReader) GetStats() map[string]interface{} {
	r.mu.RLock()
	defer r.mu.RUnlock()

	totalSites := len(r.siteCache)
	totalFull := 0
	totalRoot := 0
	totalPlain := 0
	totalRegex := 0

	for _, cache := range r.siteCache {
		totalFull += len(cache.FullDomains)
		totalRoot += len(cache.RootDomains)
		totalPlain += len(cache.PlainKeywords)
		totalRegex += len(cache.RegexRules)
	}

	return map[string]interface{}{
		"total_sites":  totalSites,
		"full_domains": totalFull,
		"root_domains": totalRoot,
		"plain_rules":  totalPlain,
		"regex_rules":  totalRegex,
	}
}
