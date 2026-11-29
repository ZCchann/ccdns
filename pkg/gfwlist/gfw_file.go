package gfwlist

import (
	"bufio"
	"github.com/patrickmn/go-cache"
	"log"
	"os"
	"strings"
	"time"
)

// NewDomainListManager 创建域名列表管理器
func NewDomainListManager(filePath string, cacheInstance *cache.Cache, checkInterval time.Duration) *DomainListManager {
	if checkInterval == 0 {
		checkInterval = 10 * time.Second // 默认10秒检查一次
	}

	manager := &DomainListManager{
		filePath:      filePath,
		cache:         cacheInstance,
		domains:       make(map[string]bool),
		checkInterval: checkInterval,
		stopChan:      make(chan struct{}),
	}

	// 初始加载
	if err := manager.loadDomains(); err != nil {
		log.Printf("⚠ 初始加载域名列表失败: %v", err)
	}

	return manager
}

// loadDomains 从文件加载域名列表
func (m *DomainListManager) loadDomains() error {
	// 检查文件是否存在
	fileInfo, err := os.Stat(m.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("⚠ 域名列表文件不存在: %s (将创建空列表)", m.filePath)
			return nil
		}
		return err
	}

	// 检查文件是否有更新
	if !m.lastModTime.IsZero() && !fileInfo.ModTime().After(m.lastModTime) {
		// 文件没有变化,跳过加载
		return nil
	}

	// 打开文件
	file, err := os.Open(m.filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	// 临时存储新域名
	newDomains := make(map[string]bool)
	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		// 跳过空行和注释
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// 规范化域名
		domain := NormalizeDomain(line)
		if domain == "" {
			log.Printf("⚠ 第%d行: 无效的域名格式: %s", lineNum, line)
			continue
		}

		newDomains[domain] = true
	}

	if err := scanner.Err(); err != nil {
		return err
	}

	// 更新域名集合
	m.mu.Lock()
	m.domains = newDomains
	m.lastModTime = fileInfo.ModTime()
	m.mu.Unlock()

	// 同步到缓存
	m.syncToCache()

	log.Printf("✓ 加载域名列表成功: %d个域名 (文件: %s)", len(newDomains), m.filePath)
	return nil
}

// syncToCache 将域名列表同步到缓存
func (m *DomainListManager) syncToCache() {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// 将所有域名存入缓存,永不过期
	for domain := range m.domains {
		cacheKey := "domainlist:" + domain
		m.cache.Set(cacheKey, true, cache.NoExpiration)
	}

	log.Printf("✓ 域名列表已同步到缓存: %d个域名", len(m.domains))
}

// IsInList 检查域名是否在列表中
func (m *DomainListManager) IsInList(domain string) bool {
	domain = NormalizeDomain(domain)

	// 方式1: 直接从内存查找(推荐,更快)
	m.mu.RLock()
	_, found := m.domains[domain]
	m.mu.RUnlock()

	if found {
		return true
	}

	// 方式2: 从缓存查找(备用)
	cacheKey := "domainlist:" + domain
	_, found = m.cache.Get(cacheKey)
	return found
}

// MatchDomain 匹配域名(支持子域名匹配)
// 例如: youtube.com 可以匹配 www.youtube.com, m.youtube.com
func (m *DomainListManager) MatchDomain(queryDomain string) bool {
	queryDomain = NormalizeDomain(queryDomain)

	m.mu.RLock()
	defer m.mu.RUnlock()

	// 1. 精确匹配
	if m.domains[queryDomain] {
		return true
	}

	// 2. 匹配父域名
	// 例如: www.youtube.com -> youtube.com
	parts := strings.Split(queryDomain, ".")
	for i := 1; i < len(parts); i++ {
		parentDomain := strings.Join(parts[i:], ".")
		if m.domains[parentDomain] {
			return true
		}
	}

	return false
}

// StartHotReload 启动热加载(文件监控)
func (m *DomainListManager) StartHotReload() {
	log.Printf("✓ 启动域名列表热加载: 文件=%s, 检查间隔=%v", m.filePath, m.checkInterval)

	go func() {
		ticker := time.NewTicker(m.checkInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				if err := m.loadDomains(); err != nil {
					log.Printf("⚠ 热加载域名列表失败: %v", err)
				}
			case <-m.stopChan:
				log.Println("✓ 域名列表热加载已停止")
				return
			}
		}
	}()
}

// StopHotReload 停止热加载
func (m *DomainListManager) StopHotReload() {
	close(m.stopChan)
}

// GetDomainCount 获取域名数量
func (m *DomainListManager) GetDomainCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.domains)
}

// GetAllDomains 获取所有域名(调试用)
func (m *DomainListManager) GetAllDomains() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	domains := make([]string, 0, len(m.domains))
	for domain := range m.domains {
		domains = append(domains, domain)
	}
	return domains
}

// AddDomain 手动添加域名(运行时添加)
func (m *DomainListManager) AddDomain(domain string) {
	domain = NormalizeDomain(domain)
	if domain == "" {
		return
	}

	m.mu.Lock()
	m.domains[domain] = true
	m.mu.Unlock()

	// 同步到缓存
	cacheKey := "domainlist:" + domain
	m.cache.Set(cacheKey, true, cache.NoExpiration)

	log.Printf("✓ 手动添加域名: %s", domain)
}

// RemoveDomain 手动删除域名(运行时删除)
func (m *DomainListManager) RemoveDomain(domain string) {
	domain = NormalizeDomain(domain)

	m.mu.Lock()
	delete(m.domains, domain)
	m.mu.Unlock()

	// 从缓存删除
	cacheKey := "domainlist:" + domain
	m.cache.Delete(cacheKey)

	log.Printf("✓ 手动删除域名: %s", domain)
}

// ReloadNow 立即重新加载(手动触发)
func (m *DomainListManager) ReloadNow() error {
	log.Println("手动触发域名列表重新加载...")
	return m.loadDomains()
}

// NormalizeDomain 规范化域名格式
func NormalizeDomain(domain string) string {
	domain = strings.TrimSpace(domain)
	domain = strings.ToLower(domain)

	// 移除协议前缀
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimPrefix(domain, "https://")

	// 移除尾部的点
	domain = strings.TrimSuffix(domain, ".")

	// 移除路径
	if idx := strings.Index(domain, "/"); idx != -1 {
		domain = domain[:idx]
	}

	return domain
}
