package metrics

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

var (
	globalMetrics *DNSMetrics
	once          sync.Once
)

// GetMetrics 获取全局监控实例
func GetMetrics() *DNSMetrics {
	if globalMetrics == nil {
		return InitMetrics()
	}
	return globalMetrics
}

// RecordQuery 记录一次查询
func (m *DNSMetrics) RecordQuery(protocol, queryType, domain, responseCode, parseNode string, latency int64) {
	// 总请求数
	atomic.AddInt64(&m.totalQueries, 1)

	// 协议统计
	switch protocol {
	case "UDP":
		atomic.AddInt64(&m.udpQueries, 1)
	case "TCP":
		atomic.AddInt64(&m.tcpQueries, 1)
	case "DoH":
		atomic.AddInt64(&m.dohQueries, 1)
	}

	// 响应状态统计
	switch responseCode {
	case "NOERROR":
		atomic.AddInt64(&m.successQueries, 1)
	case "NXDOMAIN":
		atomic.AddInt64(&m.nxdomainQueries, 1)
	case "SERVFAIL":
		atomic.AddInt64(&m.servfailQueries, 1)
	case "REFUSED":
		atomic.AddInt64(&m.refusedQueries, 1)
	}

	// 解析来源统计
	switch parseNode {
	case "Internal-DB":
		atomic.AddInt64(&m.internalQueries, 1)
	case "Cache":
		atomic.AddInt64(&m.cacheHits, 1)
	default:
		atomic.AddInt64(&m.upstreamQueries, 1)

		// 记录上游服务器统计
		if parseNode != "" && parseNode != "upstream-failed" && parseNode != "upstream-timeout" {
			m.recordUpstreamQuery(parseNode, responseCode == "NOERROR", latency)
		}
	}

	// 查询类型统计
	val, _ := m.queryTypes.LoadOrStore(queryType, new(int64))
	atomic.AddInt64(val.(*int64), 1)

	// 热门域名统计
	val, _ = m.topDomains.LoadOrStore(domain, new(int64))
	atomic.AddInt64(val.(*int64), 1)

	// 延迟统计
	atomic.AddInt64(&m.totalLatency, latency)

	// 更新最小延迟
	for {
		old := atomic.LoadInt64(&m.minLatency)
		if latency >= old {
			break
		}
		if atomic.CompareAndSwapInt64(&m.minLatency, old, latency) {
			break
		}
	}

	// 更新最大延迟
	for {
		old := atomic.LoadInt64(&m.maxLatency)
		if latency <= old {
			break
		}
		if atomic.CompareAndSwapInt64(&m.maxLatency, old, latency) {
			break
		}
	}

	// 时间窗口统计(最近60秒)
	m.mu.Lock()
	m.minuteQueries[m.minuteIndex]++
	m.mu.Unlock()
}

// recordUpstreamQuery 记录上游服务器查询
func (m *DNSMetrics) recordUpstreamQuery(upstream string, success bool, latency int64) {
	val, _ := m.upstreamStats.LoadOrStore(upstream, &UpstreamStats{
		Address: upstream,
	})

	stats := val.(*UpstreamStats)
	atomic.AddInt64(&stats.Queries, 1)
	atomic.AddInt64(&stats.TotalLatency, latency)

	if success {
		atomic.AddInt64(&stats.Successes, 1)
	} else {
		atomic.AddInt64(&stats.Failures, 1)
	}
}

// RecordGFWQuery 记录GFW域名查询
func (m *DNSMetrics) RecordGFWQuery() {
	atomic.AddInt64(&m.gfwQueries, 1)
}

// calculateQPS 计算QPS
func (m *DNSMetrics) calculateQPS() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		m.mu.Lock()

		// 计算最近1分钟的QPS
		var sum int64
		for _, count := range m.minuteQueries {
			sum += count
		}
		atomic.StoreInt64(&m.queriesLastMinute, sum)
		atomic.StoreInt64(&m.queriesPerSecond, m.minuteQueries[m.minuteIndex])

		// 移动时间窗口
		m.minuteIndex = (m.minuteIndex + 1) % 60
		m.minuteQueries[m.minuteIndex] = 0

		m.mu.Unlock()
	}
}

// GetSnapshot 获取当前监控快照
func (m *DNSMetrics) GetSnapshot() *MetricsSnapshot {
	totalQueries := atomic.LoadInt64(&m.totalQueries)
	avgLatency := float64(0)
	if totalQueries > 0 {
		avgLatency = float64(atomic.LoadInt64(&m.totalLatency)) / float64(totalQueries)
	}

	// 查询类型统计
	queryTypes := make(map[string]int64)
	m.queryTypes.Range(func(key, value interface{}) bool {
		queryTypes[key.(string)] = atomic.LoadInt64(value.(*int64))
		return true
	})

	// 热门域名Top10
	type domainCount struct {
		Domain string
		Count  int64
	}
	var domains []domainCount
	m.topDomains.Range(func(key, value interface{}) bool {
		domains = append(domains, domainCount{
			Domain: key.(string),
			Count:  atomic.LoadInt64(value.(*int64)),
		})
		return true
	})

	// 排序取Top10
	sort.Slice(domains, func(i, j int) bool {
		return domains[i].Count > domains[j].Count
	})
	if len(domains) > 10 {
		domains = domains[:10]
	}

	topDomains := make(map[string]int64)
	for _, d := range domains {
		topDomains[d.Domain] = d.Count
	}

	// 上游服务器统计
	upstreamStats := make([]*UpstreamStats, 0)
	m.upstreamStats.Range(func(key, value interface{}) bool {
		stats := value.(*UpstreamStats)
		queries := atomic.LoadInt64(&stats.Queries)
		if queries > 0 {
			statsClone := &UpstreamStats{
				Address:    stats.Address,
				Queries:    queries,
				Successes:  atomic.LoadInt64(&stats.Successes),
				Failures:   atomic.LoadInt64(&stats.Failures),
				AvgLatency: float64(atomic.LoadInt64(&stats.TotalLatency)) / float64(queries),
			}
			upstreamStats = append(upstreamStats, statsClone)
		}
		return true
	})

	// 缓存命中率
	cacheHits := atomic.LoadInt64(&m.cacheHits)
	cacheHitRate := float64(0)
	if totalQueries > 0 {
		cacheHitRate = float64(cacheHits) / float64(totalQueries) * 100
	}

	// 上游查询率
	upstreamQueries := atomic.LoadInt64(&m.upstreamQueries)
	upstreamRate := float64(0)
	if totalQueries > 0 {
		upstreamRate = float64(upstreamQueries) / float64(totalQueries) * 100
	}

	internalCount := atomic.LoadInt64(&m.internalCount)
	internalAvg := float64(0)
	if internalCount > 0 {
		internalAvg = float64(atomic.LoadInt64(&m.internalLatency)) / float64(internalCount)
	}

	cacheCount := atomic.LoadInt64(&m.cacheCount)
	cacheAvg := float64(0)
	if cacheCount > 0 {
		cacheAvg = float64(atomic.LoadInt64(&m.cacheLatency)) / float64(cacheCount)
	}

	upstreamCount := atomic.LoadInt64(&m.upstreamCount)
	upstreamAvg := float64(0)
	if upstreamCount > 0 {
		upstreamAvg = float64(atomic.LoadInt64(&m.upstreamLatency)) / float64(upstreamCount)
	}

	dbInsertCount := atomic.LoadInt64(&m.dbInsertCount)
	dbInsertAvg := float64(0)
	if dbInsertCount > 0 {
		dbInsertAvg = float64(atomic.LoadInt64(&m.dbInsertLatency)) / float64(dbInsertCount)
	}

	return &MetricsSnapshot{
		// 基础统计
		TotalQueries:      totalQueries,
		QPS:               atomic.LoadInt64(&m.queriesPerSecond),
		QueriesLastMinute: atomic.LoadInt64(&m.queriesLastMinute),
		Uptime:            time.Since(m.startTime).String(),

		// 协议统计
		ProtocolStats: map[string]int64{
			"UDP": atomic.LoadInt64(&m.udpQueries),
			"TCP": atomic.LoadInt64(&m.tcpQueries),
			"DoH": atomic.LoadInt64(&m.dohQueries),
		},

		// 响应统计
		ResponseStats: map[string]int64{
			"NOERROR":  atomic.LoadInt64(&m.successQueries),
			"NXDOMAIN": atomic.LoadInt64(&m.nxdomainQueries),
			"SERVFAIL": atomic.LoadInt64(&m.servfailQueries),
			"REFUSED":  atomic.LoadInt64(&m.refusedQueries),
		},

		// 解析来源统计
		SourceStats: map[string]int64{
			"Internal": atomic.LoadInt64(&m.internalQueries),
			"Cache":    cacheHits,
			"Upstream": upstreamQueries,
			"GFW":      atomic.LoadInt64(&m.gfwQueries),
		},

		// 延迟统计
		LatencyStats: map[string]interface{}{
			"avg_ms": fmt.Sprintf("%.2f", avgLatency),
			"min_ms": atomic.LoadInt64(&m.minLatency),
			"max_ms": atomic.LoadInt64(&m.maxLatency),
		},

		// 缓存统计
		CacheStats: map[string]interface{}{
			"hit_rate":  fmt.Sprintf("%.2f%%", cacheHitRate),
			"hit_count": cacheHits,
		},

		// 上游统计
		UpstreamRate:  fmt.Sprintf("%.2f%%", upstreamRate),
		UpstreamStats: upstreamStats,

		// 查询类型
		QueryTypes: queryTypes,

		// 热门域名
		TopDomains: topDomains,

		// 时间戳
		Timestamp: time.Now(),

		StageLatency: map[string]interface{}{
			"internal_avg_ms":  fmt.Sprintf("%.2f", internalAvg),
			"cache_avg_ms":     fmt.Sprintf("%.2f", cacheAvg),
			"upstream_avg_ms":  fmt.Sprintf("%.2f", upstreamAvg),
			"db_insert_avg_ms": fmt.Sprintf("%.2f", dbInsertAvg),
		},
	}
}

// HandleMetrics 处理监控数据请求(JSON格式)
func HandleMetrics(c *gin.Context) {
	metrics := GetMetrics()
	snapshot := metrics.GetSnapshot()

	c.Header("Access-Control-Allow-Origin", "*")
	c.IndentedJSON(200, snapshot)
}

// HandlePrometheus 处理Prometheus格式的监控数据
func HandlePrometheus(c *gin.Context) {
	metrics := GetMetrics()
	snapshot := metrics.GetSnapshot()

	c.Header("Content-Type", "text/plain")

	// DNS被查询的总次数
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_queries_total Total number of DNS queries\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_queries_total counter\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_queries_total %d\n\n", snapshot.TotalQueries))

	// DNS QPS
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_qps Current queries per second\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_qps gauge\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_qps %d\n\n", snapshot.QPS))

	// 🔥 修复: 将缓存命中率转换为纯数字(0-100)
	cacheHits := atomic.LoadInt64(&metrics.cacheHits)
	totalQueries := atomic.LoadInt64(&metrics.totalQueries)
	cacheHitRate := float64(0)
	if totalQueries > 0 {
		cacheHitRate = float64(cacheHits) / float64(totalQueries) * 100
	}

	c.Writer.WriteString(fmt.Sprintf("# HELP dns_cache_hit_rate Cache hit rate percentage (0-100)\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_cache_hit_rate gauge\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_cache_hit_rate %.2f\n\n", cacheHitRate))

	// 🔥 额外添加: 缓存命中率(0-1格式,Prometheus标准)
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_cache_hit_ratio Cache hit ratio (0.0-1.0)\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_cache_hit_ratio gauge\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_cache_hit_ratio %.4f\n\n", cacheHitRate/100))

	// 🔥 添加更多有用的指标

	// 缓存命中数
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_cache_hits_total Total cache hits\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_cache_hits_total counter\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_cache_hits_total %d\n\n", cacheHits))

	// 上游查询数
	upstreamQueries := atomic.LoadInt64(&metrics.upstreamQueries)
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_upstream_queries_total Total upstream queries\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_upstream_queries_total counter\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_upstream_queries_total %d\n\n", upstreamQueries))

	// 内网解析数
	internalQueries := atomic.LoadInt64(&metrics.internalQueries)
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_internal_queries_total Total internal queries\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_internal_queries_total counter\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_internal_queries_total %d\n\n", internalQueries))

	// 延迟统计
	avgLatency := float64(0)
	if totalQueries > 0 {
		avgLatency = float64(atomic.LoadInt64(&metrics.totalLatency)) / float64(totalQueries)
	}

	c.Writer.WriteString(fmt.Sprintf("# HELP dns_query_duration_milliseconds Average query duration\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_query_duration_milliseconds gauge\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_query_duration_milliseconds %.2f\n\n", avgLatency))

	c.Writer.WriteString(fmt.Sprintf("# HELP dns_query_duration_min_milliseconds Minimum query duration\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_query_duration_min_milliseconds gauge\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_query_duration_min_milliseconds %d\n\n", atomic.LoadInt64(&metrics.minLatency)))

	c.Writer.WriteString(fmt.Sprintf("# HELP dns_query_duration_max_milliseconds Maximum query duration\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_query_duration_max_milliseconds gauge\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_query_duration_max_milliseconds %d\n\n", atomic.LoadInt64(&metrics.maxLatency)))

	// 协议统计
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_queries_by_protocol Queries by protocol\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_queries_by_protocol counter\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_queries_by_protocol{protocol=\"udp\"} %d\n", atomic.LoadInt64(&metrics.udpQueries)))
	c.Writer.WriteString(fmt.Sprintf("dns_queries_by_protocol{protocol=\"tcp\"} %d\n", atomic.LoadInt64(&metrics.tcpQueries)))
	c.Writer.WriteString(fmt.Sprintf("dns_queries_by_protocol{protocol=\"doh\"} %d\n\n", atomic.LoadInt64(&metrics.dohQueries)))

	// 响应状态统计
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_responses_by_rcode Responses by return code\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_responses_by_rcode counter\n"))
	c.Writer.WriteString(fmt.Sprintf("dns_responses_by_rcode{rcode=\"NOERROR\"} %d\n", atomic.LoadInt64(&metrics.successQueries)))
	c.Writer.WriteString(fmt.Sprintf("dns_responses_by_rcode{rcode=\"NXDOMAIN\"} %d\n", atomic.LoadInt64(&metrics.nxdomainQueries)))
	c.Writer.WriteString(fmt.Sprintf("dns_responses_by_rcode{rcode=\"SERVFAIL\"} %d\n", atomic.LoadInt64(&metrics.servfailQueries)))
	c.Writer.WriteString(fmt.Sprintf("dns_responses_by_rcode{rcode=\"REFUSED\"} %d\n\n", atomic.LoadInt64(&metrics.refusedQueries)))

	// 上游服务器统计
	c.Writer.WriteString(fmt.Sprintf("# HELP dns_upstream_queries Queries per upstream server\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_upstream_queries counter\n"))

	c.Writer.WriteString(fmt.Sprintf("# HELP dns_upstream_successes Successful queries per upstream server\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_upstream_successes counter\n"))

	c.Writer.WriteString(fmt.Sprintf("# HELP dns_upstream_failures Failed queries per upstream server\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_upstream_failures counter\n"))

	c.Writer.WriteString(fmt.Sprintf("# HELP dns_upstream_latency_milliseconds Average latency per upstream server\n"))
	c.Writer.WriteString(fmt.Sprintf("# TYPE dns_upstream_latency_milliseconds gauge\n"))

	// 🔥 修复：直接使用 snapshot.StageLatency，不需要类型断言
	if snapshot.StageLatency != nil {
		c.Writer.WriteString("# HELP dns_stage_latency_milliseconds Average latency by stage\n")
		c.Writer.WriteString("# TYPE dns_stage_latency_milliseconds gauge\n")

		stages := []string{"internal", "cache", "upstream", "db_insert"}
		for _, stage := range stages {
			key := stage + "_avg_ms"
			if val, exists := snapshot.StageLatency[key]; exists {
				c.Writer.WriteString(fmt.Sprintf("dns_stage_latency_milliseconds{stage=\"%s\"} %s\n", stage, val))
			}
		}
		c.Writer.WriteString("\n")
	}

	for _, upstream := range snapshot.UpstreamStats {
		c.Writer.WriteString(fmt.Sprintf("dns_upstream_queries{server=\"%s\"} %d\n", upstream.Address, upstream.Queries))
		c.Writer.WriteString(fmt.Sprintf("dns_upstream_successes{server=\"%s\"} %d\n", upstream.Address, upstream.Successes))
		c.Writer.WriteString(fmt.Sprintf("dns_upstream_failures{server=\"%s\"} %d\n", upstream.Address, upstream.Failures))
		c.Writer.WriteString(fmt.Sprintf("dns_upstream_latency_milliseconds{server=\"%s\"} %.2f\n", upstream.Address, upstream.AvgLatency))
	}
}

// HandleHealth 健康检查
func HandleHealth(c *gin.Context) {
	c.JSON(200, gin.H{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// RecordInternalLatency 记录内网查询耗时
func (m *DNSMetrics) RecordInternalLatency(latency int64) {
	atomic.AddInt64(&m.internalLatency, latency)
	atomic.AddInt64(&m.internalCount, 1)
}

// RecordCacheLatency 记录缓存查询耗时
func (m *DNSMetrics) RecordCacheLatency(latency int64) {
	atomic.AddInt64(&m.cacheLatency, latency)
	atomic.AddInt64(&m.cacheCount, 1)
}

// RecordUpstreamLatency 记录上游查询耗时
func (m *DNSMetrics) RecordUpstreamLatency(latency int64) {
	atomic.AddInt64(&m.upstreamLatency, latency)
	atomic.AddInt64(&m.upstreamCount, 1)
}

// RecordDBInsertLatency 记录数据库写入耗时
func (m *DNSMetrics) RecordDBInsertLatency(latency int64) {
	atomic.AddInt64(&m.dbInsertLatency, latency)
	atomic.AddInt64(&m.dbInsertCount, 1)
}
