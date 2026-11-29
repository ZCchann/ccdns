package gfwlist

import (
	"github.com/patrickmn/go-cache"
	"sync"
	"time"
)

// DomainListManager 域名列表管理器
type DomainListManager struct {
	filePath      string
	cache         *cache.Cache
	domains       map[string]bool // 域名集合,用于快速查找
	mu            sync.RWMutex    // 读写锁
	lastModTime   time.Time       // 文件最后修改时间
	checkInterval time.Duration   // 检查文件变化的间隔
	stopChan      chan struct{}   // 停止热加载的信号
}
