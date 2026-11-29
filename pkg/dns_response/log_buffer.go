package dns_response

import (
	"ccdns/pkg/database/clickhouse"
	"ccdns/pkg/logger"
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

type LogBuffer struct {
	buffer      []*DNSQueryLog
	mu          sync.Mutex
	batchSize   int           // 批量大小
	flushPeriod time.Duration // 刷新周期
	ctx         context.Context
	cancel      context.CancelFunc
}

var (
	logBuffer  *LogBuffer
	bufferOnce sync.Once
)

// InitLogBuffer 初始化日志缓冲区
func InitLogBuffer(batchSize int, flushPeriod time.Duration) {
	bufferOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		logBuffer = &LogBuffer{
			buffer:      make([]*DNSQueryLog, 0, batchSize),
			batchSize:   batchSize,
			flushPeriod: flushPeriod,
			ctx:         ctx,
			cancel:      cancel,
		}

		// 启动定时刷新协程
		go logBuffer.startAutoFlush()

		log.Printf("✅ Log buffer initialized: batch_size=%d, flush_period=%v", batchSize, flushPeriod)
	})
}

// GetLogBuffer 获取日志缓冲区实例
func GetLogBuffer() *LogBuffer {
	if logBuffer == nil {
		// 默认配置: 100条/批, 每3秒刷新一次
		InitLogBuffer(100, 3*time.Second)
	}
	return logBuffer
}

// Add 添加日志到缓冲区
func (lb *LogBuffer) Add(log *DNSQueryLog) {
	lb.mu.Lock()
	lb.buffer = append(lb.buffer, log)
	needFlush := len(lb.buffer) >= lb.batchSize
	lb.mu.Unlock()

	// 如果达到批量大小,立即刷新
	if needFlush {
		lb.Flush()
	}
}

// Flush 将缓冲区数据批量写入ClickHouse
func (lb *LogBuffer) Flush() {
	lb.mu.Lock()
	if len(lb.buffer) == 0 {
		lb.mu.Unlock()
		return
	}

	// 复制缓冲区数据,立即释放锁
	toFlush := make([]*DNSQueryLog, len(lb.buffer))
	copy(toFlush, lb.buffer)
	lb.buffer = lb.buffer[:0] // 清空缓冲区
	lb.mu.Unlock()

	// 批量写入数据库
	db := clickhouse.GetClickHouseDB()
	if err := db.Create(&toFlush).Error; err != nil {
		logger.Error(fmt.Errorf("❌ Failed to batch insert DNS logs: %v, count=%d", err, len(toFlush)))
	}
	//else {
	//	log.Printf("✅ Batch inserted %d DNS logs", len(toFlush))
	//}
}

// startAutoFlush 定时刷新缓冲区
func (lb *LogBuffer) startAutoFlush() {
	ticker := time.NewTicker(lb.flushPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			lb.Flush()
		case <-lb.ctx.Done():
			// 程序退出前刷新所有数据
			lb.Flush()
			log.Println("🛑 Log buffer stopped")
			return
		}
	}
}

// Close 关闭缓冲区(程序退出时调用)
func (lb *LogBuffer) Close() {
	lb.cancel()
	// 等待最后一次刷新完成
	time.Sleep(100 * time.Millisecond)
	lb.Flush()
}
