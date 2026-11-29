package v2fly_routercommon

import (
	"encoding/json"
	"log"
	"os"
	"regexp"
	"strings"
)

// ApplyJSONRules 应用 JSON 规则（热更新核心）
func (r *GeoSiteReader) ApplyJSONRules(update *RuleUpdateJSON) error {
	newCache := make(map[string]*GeoSiteCache)

	log.Printf("📥 开始应用规则: 版本=%s, 站点数=%d", update.Version, len(update.Sites))

	for code, siteJSON := range update.Sites {
		cache := &GeoSiteCache{
			FullDomains:   make(map[string]bool),
			RootDomains:   make(map[string]bool),
			PlainKeywords: make([]string, 0),
			RegexRules:    make([]*regexp.Regexp, 0),
		}

		// Full domains
		for _, domain := range siteJSON.FullDomains {
			cache.FullDomains[strings.ToLower(domain)] = true
		}

		// Root domains
		for _, domain := range siteJSON.RootDomains {
			cache.RootDomains[strings.ToLower(domain)] = true
		}

		// Plain keywords
		for _, keyword := range siteJSON.PlainKeywords {
			cache.PlainKeywords = append(cache.PlainKeywords, strings.ToLower(keyword))
		}

		// Regex rules
		for _, pattern := range siteJSON.RegexRules {
			if re, err := regexp.Compile(pattern); err == nil {
				cache.RegexRules = append(cache.RegexRules, re)
			} else {
				log.Printf("⚠️ 正则编译失败: %s - %v", pattern, err)
			}
		}

		newCache[code] = cache
	}

	// 原子替换
	r.mu.Lock()
	r.siteCache = newCache
	r.Version = update.Version
	r.LastUpdated = update.UpdatedAt
	r.mu.Unlock()

	log.Printf("✅ 规则已应用: %d 个站点", len(newCache))
	return nil
}

// ReloadFromJSON 重新加载 JSON 文件（解析器用）
func (r *GeoSiteReader) ReloadFromJSON(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	var ruleUpdate RuleUpdateJSON
	if err := json.NewDecoder(file).Decode(&ruleUpdate); err != nil {
		return err
	}

	return r.ApplyJSONRules(&ruleUpdate)
}
