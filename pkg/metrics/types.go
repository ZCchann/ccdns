package metrics

import (
	"sync"
	"time"
)

// DNSMetrics DNS监控指标
type DNSMetrics struct {
	// 请求统计
	totalQueries      int64 // 总请求数
	queriesPerSecond  int64 // 当前QPS
	queriesLastMinute int64 // 最近1分钟请求数
	queriesLastHour   int64 // 最近1小时请求数

	// 协议统计
	udpQueries int64 // UDP请求数
	tcpQueries int64 // TCP请求数
	dohQueries int64 // DoH请求数

	// 响应统计
	successQueries  int64 // 成功响应
	nxdomainQueries int64 // NXDOMAIN响应
	servfailQueries int64 // SERVFAIL响应
	refusedQueries  int64 // REFUSED响应

	// 解析来源统计
	internalQueries int64 // 内网解析
	cacheHits       int64 // 缓存命中
	upstreamQueries int64 // 上游查询
	gfwQueries      int64 // GFW域名查询

	// 延迟统计
	totalLatency int64 // 总延迟(毫秒)
	minLatency   int64 // 最小延迟(毫秒)
	maxLatency   int64 // 最大延迟(毫秒)

	internalLatency int64 // 内网查询总耗时
	internalCount   int64 // 内网查询次数
	cacheLatency    int64 // 缓存查询总耗时
	cacheCount      int64 // 缓存查询次数
	upstreamLatency int64 // 上游查询总耗时
	upstreamCount   int64 // 上游查询次数
	dbInsertLatency int64 // 数据库写入总耗时
	dbInsertCount   int64 // 数据库写入次数

	// 查询类型统计
	queryTypes sync.Map // map[string]int64  如: "A":1234, "AAAA":567

	// 热门域名统计
	topDomains sync.Map // map[string]int64

	// 时间窗口统计
	minuteQueries []int64 // 最近60秒的QPS
	minuteIndex   int     // 当前索引

	// 上游服务器统计
	upstreamStats sync.Map // map[string]*UpstreamStats

	// 启动时间
	startTime time.Time

	mu sync.RWMutex
}

// UpstreamStats 上游服务器统计
type UpstreamStats struct {
	Address      string  `json:"address"`
	Queries      int64   `json:"queries"`
	Successes    int64   `json:"successes"`
	Failures     int64   `json:"failures"`
	AvgLatency   float64 `json:"avg_latency_ms"`
	TotalLatency int64   `json:"-"`
}

// MetricsSnapshot 监控快照
type MetricsSnapshot struct {
	// 基础统计
	TotalQueries      int64  `json:"total_queries"`
	QPS               int64  `json:"qps"`
	QueriesLastMinute int64  `json:"queries_last_minute"`
	Uptime            string `json:"uptime"`

	// 协议统计
	ProtocolStats map[string]int64 `json:"protocol_stats"`

	// 响应统计
	ResponseStats map[string]int64 `json:"response_stats"`

	// 解析来源
	SourceStats map[string]int64 `json:"source_stats"`

	// 延迟统计
	LatencyStats map[string]interface{} `json:"latency_stats"`

	// 缓存统计
	CacheStats map[string]interface{} `json:"cache_stats"`

	// 上游统计
	UpstreamRate  string           `json:"upstream_rate"`
	UpstreamStats []*UpstreamStats `json:"upstream_stats"`

	// 查询类型
	QueryTypes map[string]int64 `json:"query_types"`

	// 热门域名
	TopDomains map[string]int64 `json:"top_domains"`

	// 时间戳
	Timestamp time.Time `json:"timestamp"`

	StageLatency map[string]interface{} `json:"stage_latency"`
}
