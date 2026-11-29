package metrics

import (
	"log"
	"time"
)

// InitMetrics 初始化监控系统
func InitMetrics() *DNSMetrics {
	once.Do(func() {
		globalMetrics = &DNSMetrics{
			startTime:     time.Now(),
			minuteQueries: make([]int64, 60),
			minLatency:    9999999,
		}

		// 启动QPS计算协程
		go globalMetrics.calculateQPS()

		log.Println("✓ DNS监控系统初始化完成")
	})

	return globalMetrics
}
