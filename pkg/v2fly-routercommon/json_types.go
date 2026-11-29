package v2fly_routercommon

import "time"

// RuleUpdateJSON 规则更新的 JSON 格式
type RuleUpdateJSON struct {
	Version   string               `json:"version"`
	UpdatedAt time.Time            `json:"updated_at"`
	Sites     map[string]*SiteJSON `json:"sites"`
}

// SiteJSON 单个站点的 JSON 格式
type SiteJSON struct {
	Code          string   `json:"code"`
	FullDomains   []string `json:"full_domains"`
	RootDomains   []string `json:"root_domains"`
	PlainKeywords []string `json:"plain_keywords"`
	RegexRules    []string `json:"regex_rules"`
}
