package v2fly_routercommon

import (
	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"regexp"
	"sync"
	"time"
)

// DomainRule 域名规则
type DomainRule struct {
	Type       routercommon.Domain_Type
	Value      string
	Attributes map[string]bool
	Regex      *regexp.Regexp // 预编译的正则表达式
}

// GeoSiteCache 站点缓存
type GeoSiteCache struct {
	// 完整域名匹配 (Full)
	FullDomains map[string]bool

	// 根域名匹配 (RootDomain) - 支持子域名
	RootDomains map[string]bool

	// 关键字匹配 (Plain)
	PlainKeywords []string

	// 正则表达式匹配 (Regex)
	RegexRules []*regexp.Regexp

	// 原始规则（用于详细信息）
	AllRules []DomainRule
}

// GeoSiteReader .dat 文件读取器（高性能版本）
type GeoSiteReader struct {
	list *routercommon.GeoSiteList

	// 站点缓存 map[站点代码]*GeoSiteCache
	siteCache map[string]*GeoSiteCache
	mu        sync.RWMutex

	// dat文件版本信息
	Version     string
	LastUpdated time.Time
}

var Reader *GeoSiteReader
