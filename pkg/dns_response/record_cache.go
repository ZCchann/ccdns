package dns_response

import (
	"ccdns/pkg/database/mysql"
	"log"
	"sync"
)

// RecordCache DNS 记录缓存
type RecordCache struct {
	// 主缓存：map[完整域名][记录类型][]DNSRecord
	// 例如: cache["www.example.com"]["A"] = [record1, record2]
	cache map[string]map[string][]mysql.DNSRecord

	// Zone 索引：map[zone][]完整域名
	// 用于按 zone 刷新缓存
	zoneIndex map[string][]string

	// 读写锁
	mu sync.RWMutex

	// 统计信息
	hitCount  int64
	missCount int64
}

var (
	globalRecordCache *RecordCache
	recordCacheOnce   sync.Once
)

// InitRecordCache 初始化记录缓存
func InitRecordCache() {
	recordCacheOnce.Do(func() {
		globalRecordCache = &RecordCache{
			cache:     make(map[string]map[string][]mysql.DNSRecord),
			zoneIndex: make(map[string][]string),
		}
		log.Println("✅ DNS 记录缓存已初始化")
	})
}

// GetRecordCache 获取全局记录缓存实例
func GetRecordCache() *RecordCache {
	if globalRecordCache == nil {
		InitRecordCache()
	}
	return globalRecordCache
}
