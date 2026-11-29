package cache

import (
	"bytes"
	"encoding/json"
	"github.com/bytedance/sonic"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
)

// SyncMode 同步模式
type SyncMode string

const (
	SyncModeNone      SyncMode = "none"      // 无同步(单节点)
	SyncModePush      SyncMode = "push"      // 主动推送
	SyncModePull      SyncMode = "pull"      // 定期拉取
	SyncModeBroadcast SyncMode = "broadcast" // 广播模式(推荐)
)

// CacheSync 缓存同步管理器
type CacheSync struct {
	localCache   *cache.Cache
	peerNodes    []string // 对端节点地址列表
	syncMode     SyncMode
	syncInterval time.Duration
	httpClient   *http.Client
	stopChan     chan struct{}
	mu           sync.RWMutex

	// 同步统计
	syncCount    int64
	lastSyncTime time.Time
	syncErrors   int64
}

// CacheOperation 缓存操作记录
type CacheOperation struct {
	Type      string    `json:"type"` // set/delete
	Key       string    `json:"key"`
	Value     string    `json:"value"` // base64编码的数据
	TTL       int64     `json:"ttl"`   // 秒
	Timestamp time.Time `json:"timestamp"`
	NodeID    string    `json:"node_id"` // 操作来源节点
}

var (
	syncManager *CacheSync
	localNodeID string
)

// InitSyncCache 初始化带同步功能的缓存
func InitSyncCache(mode SyncMode, nodeID string, peerNodes []string, syncInterval time.Duration) *cache.Cache {
	localNodeID = nodeID

	if syncInterval == 0 {
		syncInterval = 5 * time.Second // 默认5秒同步一次
	}

	syncManager = &CacheSync{
		localCache:   cache.New(600*time.Second, 10*time.Minute),
		peerNodes:    peerNodes,
		syncMode:     mode,
		syncInterval: syncInterval,
		httpClient: &http.Client{
			Timeout: 3 * time.Second,
		},
		stopChan: make(chan struct{}),
	}

	// 启动同步服务
	if mode != SyncModeNone {
		go syncManager.startSyncServer()

		if mode == SyncModePull {
			go syncManager.startPullSync()
		}
	}

	log.Printf("✓ 缓存同步初始化: 模式=%s, 节点ID=%s, 对端节点=%v", mode, nodeID, peerNodes)
	return syncManager.localCache
}

// Get 获取缓存(带同步)
func (cs *CacheSync) Get(key string) (interface{}, bool) {
	return cs.localCache.Get(key)
}

// Set 设置缓存(带同步)
func (cs *CacheSync) Set(key string, value interface{}, duration time.Duration) {
	cs.localCache.Set(key, value, duration)

	// 同步到对端节点
	if cs.syncMode == SyncModePush || cs.syncMode == SyncModeBroadcast {
		go cs.pushToMaster(key, value, duration)
	}
}

// Delete 删除缓存(带同步)
func (cs *CacheSync) Delete(key string) {
	cs.localCache.Delete(key)

	// 同步删除操作
	if cs.syncMode == SyncModePush || cs.syncMode == SyncModeBroadcast {
		go cs.pushDelete(key)
	}
}

// pushToMaster 推送缓存到主节点
func (cs *CacheSync) pushToMaster(key string, value interface{}, ttl time.Duration) {
	// 序列化数据
	data, err := json.Marshal(value)
	if err != nil {
		log.Printf("⚠ 缓存序列化失败: %v", err)
		return
	}

	op := CacheOperation{
		Type:      "set",
		Key:       key,
		Value:     string(data),
		TTL:       int64(ttl.Seconds()),
		Timestamp: time.Now(),
		NodeID:    localNodeID,
	}

	cs.broadcastOperation(op)
}

// pushDelete 推送删除操作
func (cs *CacheSync) pushDelete(key string) {
	op := CacheOperation{
		Type:      "delete",
		Key:       key,
		Timestamp: time.Now(),
		NodeID:    localNodeID,
	}

	cs.broadcastOperation(op)
}

// broadcastOperation 广播操作到所有对端节点
func (cs *CacheSync) broadcastOperation(op CacheOperation) {
	opData, _ := json.Marshal(op)

	for _, peer := range cs.peerNodes {
		go func(peerAddr string) {
			url := "http://" + peerAddr + "/cache/sync"
			resp, err := cs.httpClient.Post(url, "application/json",
				bytes.NewBuffer(opData))

			if err != nil {
				cs.mu.Lock()
				cs.syncErrors++
				cs.mu.Unlock()
				log.Printf("⚠ 同步到 %s 失败: %v", peerAddr, err)
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				cs.mu.Lock()
				cs.syncCount++
				cs.lastSyncTime = time.Now()
				cs.mu.Unlock()
			}
		}(peer)
	}
}

// startSyncServer 启动同步服务器(接收对端推送)
func (cs *CacheSync) startSyncServer() {
	http.HandleFunc("/cache/sync", cs.handleSyncRequest)
	http.HandleFunc("/cache/pull", cs.handlePullRequest)
	http.HandleFunc("/cache/stats", cs.handleStatsRequest)

	log.Println("✓ 缓存同步服务器启动: :8081")
	if err := http.ListenAndServe(":8081", nil); err != nil {
		log.Printf("⚠ 同步服务器启动失败: %v", err)
	}
}

// handleSyncRequest 处理同步请求(接收推送)
func (cs *CacheSync) handleSyncRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "仅支持 POST", http.StatusMethodNotAllowed)
		return
	}

	var op CacheOperation
	if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
		http.Error(w, "无效的请求数据", http.StatusBadRequest)
		return
	}

	// 防止循环同步(忽略自己发出的操作)
	if op.NodeID == localNodeID {
		w.WriteHeader(http.StatusOK)
		return
	}

	// 应用操作到本地缓存
	switch op.Type {
	case "set":
		var value interface{}
		if err := sonic.Unmarshal([]byte(op.Value), &value); err != nil {
			log.Printf("⚠ 反序列化失败: %v", err)
			http.Error(w, "反序列化失败", http.StatusBadRequest)
			return
		}

		ttl := time.Duration(op.TTL) * time.Second
		cs.localCache.Set(op.Key, value, ttl)
		log.Printf("✓ 同步写入缓存: %s (来自节点: %s)", op.Key, op.NodeID)

	case "delete":
		cs.localCache.Delete(op.Key)
		log.Printf("✓ 同步删除缓存: %s (来自节点: %s)", op.Key, op.NodeID)
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// handlePullRequest 处理拉取请求(备节点主动拉取)
func (cs *CacheSync) handlePullRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "仅支持 GET", http.StatusMethodNotAllowed)
		return
	}

	// 返回所有缓存项
	items := cs.localCache.Items()

	snapshot := make(map[string]CacheItem)
	for k, v := range items {
		data, _ := sonic.Marshal(v.Object)
		snapshot[k] = CacheItem{
			Value:      string(data),
			Expiration: v.Expiration,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(snapshot)
}

type CacheItem struct {
	Value      string `json:"value"`
	Expiration int64  `json:"expiration"`
}

// startPullSync 启动定期拉取同步
func (cs *CacheSync) startPullSync() {
	ticker := time.NewTicker(cs.syncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			cs.pullFromMaster()
		case <-cs.stopChan:
			return
		}
	}
}

// pullFromMaster 从主节点拉取缓存
func (cs *CacheSync) pullFromMaster() {
	if len(cs.peerNodes) == 0 {
		return
	}

	// 从第一个节点拉取(可以改成轮询或健康检查)
	masterAddr := cs.peerNodes[0]
	url := "http://" + masterAddr + "/cache/pull"

	resp, err := cs.httpClient.Get(url)
	if err != nil {
		log.Printf("⚠ 拉取缓存失败: %v", err)
		return
	}
	defer resp.Body.Close()

	var snapshot map[string]CacheItem
	if err := json.NewDecoder(resp.Body).Decode(&snapshot); err != nil {
		log.Printf("⚠ 解析缓存快照失败: %v", err)
		return
	}

	// 应用到本地缓存
	for key, item := range snapshot {
		var value interface{}
		if err := sonic.Unmarshal([]byte(item.Value), &value); err != nil {
			continue
		}

		ttl := time.Until(time.Unix(0, item.Expiration))
		if ttl > 0 {
			cs.localCache.Set(key, value, ttl)
		}
	}

	cs.mu.Lock()
	cs.syncCount++
	cs.lastSyncTime = time.Now()
	cs.mu.Unlock()

	log.Printf("✓ 从主节点拉取缓存: %d 条记录", len(snapshot))
}

// handleStatsRequest 处理统计请求
func (cs *CacheSync) handleStatsRequest(w http.ResponseWriter, r *http.Request) {
	cs.mu.RLock()
	stats := map[string]interface{}{
		"node_id":        localNodeID,
		"sync_mode":      cs.syncMode,
		"sync_count":     cs.syncCount,
		"sync_errors":    cs.syncErrors,
		"last_sync_time": cs.lastSyncTime,
		"cache_items":    cs.localCache.ItemCount(),
		"peer_nodes":     cs.peerNodes,
	}
	cs.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

// Stop 停止同步
func (cs *CacheSync) Stop() {
	close(cs.stopChan)
}

// GetSyncManager 获取同步管理器
func GetSyncManager() *CacheSync {
	return syncManager
}
