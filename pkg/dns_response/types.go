package dns_response

import (
	"ccdns/pkg/database/mysql"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
)

// DNSQueryLog DNS 查询日志结构体
type DNSQueryLog struct {
	DNSServerIP    string    `gorm:"type:String" json:"dns_server_ip"`       // DNS 服务器 IP
	ResponseTime   time.Time `gorm:"type:DateTime" json:"response_time"`     // 响应时间
	ParseLatency   int64     `gorm:"type:Int64" json:"parse_latency_ms"`     // 解析时延(毫秒)
	SourceAddress  string    `gorm:"type:String" json:"source_address"`      // 请求源地址
	QueryDomain    string    `gorm:"type:String" json:"query_domain"`        // 查询域名
	QueryType      string    `gorm:"type:String" json:"query_type"`          // 查询类型(A/AAAA)
	QueryFlags     string    `gorm:"type:String" json:"query_flags"`         // 查询标志位
	ResponseFlags  string    `gorm:"type:String" json:"response_flags"`      // 响应标志位
	ProtocolType   string    `gorm:"type:String" json:"protocol_type"`       // 协议类型
	ParseResult    []string  `gorm:"type:Array(String)" json:"parse_result"` // 解析结果数组
	ResponseStatus string    `gorm:"type:String" json:"response_status"`     // NOERROR / NXDOMAIN
	ParseNode      string    `gorm:"type:String" json:"parse_node"`          // 上游 DNS
}

// DNSServer DNS 服务结构体
type DNSServer struct {
	upstreamServers []*UpstreamServer
	gfwServers      []*UpstreamServer
	nodeName        string
	c               *cache.Cache

	// 普通组轮询相关
	rrIndex int        // 当前轮询索引
	rrMu    sync.Mutex // 保护轮询索引的锁

	// GFW组轮询相关
	rrIndexGFW int        // GFW组当前轮询索引
	rrMuGFW    sync.Mutex // 保护GFW组轮询索引的锁

	rrIndexMeasure int
	rrMuMeasure    sync.Mutex

	serversMu sync.RWMutex // 用于保护上游服务器列表的锁
}

// RuleMatcher DNS 转发规则
type RuleMatcher struct {
	rules         []mysql.DNSForwardRule
	rulesMu       sync.RWMutex
	rulesCacheMap map[string]*mysql.DNSForwardRule
}

var (
	globalRuleMatcher   *RuleMatcher
	globalRuleMatcherV2 *RuleMatcherV2

	matcherOnce sync.Once
)

type RuleMatcherV2 struct {
	// 原始规则列表（已按优先级排序）
	rules []mysql.DNSForwardRule

	// 读写锁
	rulesMu sync.RWMutex

	// 🆕 分层缓存（用于加速匹配）
	exactRules    map[string]*mysql.DNSForwardRule // 精确匹配缓存
	suffixRules   []*mysql.DNSForwardRule          // 后缀匹配规则
	wildcardRules []*mysql.DNSForwardRule          // 通配符规则
	regexRules    []*mysql.DNSForwardRule          // 正则规则
	defaultRule   *mysql.DNSForwardRule            // 默认规则（match_type=all）

	// 🆕 域名匹配结果缓存
	matchCache   map[string]*mysql.DNSForwardRule
	matchCacheMu sync.RWMutex
	maxCacheSize int
}
