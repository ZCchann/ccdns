package dns_response

import (
	"ccdns/initialize/conf"
	"ccdns/initialize/version"
	"ccdns/pkg/database/mysql"
	"ccdns/pkg/resolver"
	"ccdns/pkg/utils"
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/levigross/grequests/v2"
)

var (
	zoneCacheMap = make(map[string]bool)
	zoneIPV6Map  = make(map[string]bool)
	zoneLock     sync.RWMutex
)

// UpdateZoneCache 更新zone缓存
func UpdateZoneCache(zones []mysql.DNSZone) {
	zoneLock.Lock()
	defer zoneLock.Unlock()

	zoneCacheMap = make(map[string]bool, len(zones))
	for _, zone := range zones {
		zoneCacheMap[zone.Zone] = zone.RecursionEnabled
	}
	zoneIPV6Map = make(map[string]bool, len(zones))
	for _, zone := range zones {
		zoneIPV6Map[zone.Zone] = zone.IPV6Enabled
	}
}

// IsInZoneCache 检查的zone是否在缓存内 并返回是否允许递归
func IsInZoneCache(domain string) (exists, recursionEnabled bool) {
	zoneLock.RLock()
	defer zoneLock.RUnlock()

	_, exists = zoneCacheMap[domain]
	return exists, zoneCacheMap[domain]
}

// IsInZoneCacheIPV6 检查zone是否允许开启IPV6查询
func IsInZoneCacheIPV6(domain string) (exists, recursionEnabled bool) {
	zoneLock.RLock()
	defer zoneLock.RUnlock()
	_, exists = zoneIPV6Map[domain]
	return exists, zoneIPV6Map[domain]
}

// GetZoneCache 获取zone缓存
func GetZoneCache() *map[string]bool {
	return &zoneCacheMap
}

// DownloadZoneCache 从控制端下载zone信息（带本地缓存容错）
func DownloadZoneCache() error {
	cacheFile := "zone.json"
	url := fmt.Sprintf("http://%s:5100/api/resolver/get_all_zone", conf.Conf().ControllerIP)

	// 获取节点版本信息
	v := version.Get()
	// 尝试从控制器获取 zone 信息
	resp, err := grequests.Get(context.Background(), url,
		grequests.FromRequestOptions(&grequests.RequestOptions{
			Headers: map[string]string{
				"X-API-Key": resolver.GetAPIKey(),
				// 上报节点版本信息
				"X-Node-Version": v.Version,
				"X-Git-Commit":   v.GitCommit,
			},
			RequestTimeout: 10 * time.Second, // 添加超时
		}),
	)

	if err != nil {
		log.Printf("⚠️ 从控制器获取 zone 失败: %v, 尝试加载本地缓存", err)
		return utils.LoadFromCache[mysql.DNSZone](cacheFile, func(rules []mysql.DNSZone) error {
			UpdateZoneCache(rules)
			return nil
		})
	}

	// 检查 HTTP 状态码
	if !resp.Ok {
		log.Printf("⚠️ 控制器返回错误状态: %d, 尝试加载本地缓存", resp.StatusCode)
		return utils.LoadFromCache[mysql.DNSZone](cacheFile, func(rules []mysql.DNSZone) error {
			UpdateZoneCache(rules)
			return nil
		})
	}

	// 解析 zone 数据
	var zones []mysql.DNSZone
	if err := resp.JSON(&zones); err != nil {
		log.Printf("⚠️ JSON序列化 zone 失败: %v, 尝试加载本地缓存", err)
		return utils.LoadFromCache[mysql.DNSZone](cacheFile, func(rules []mysql.DNSZone) error {
			UpdateZoneCache(rules)
			return nil
		})
	}

	// ✅ 数据获取成功，更新到内存
	UpdateZoneCache(zones)
	log.Printf("✅ 从控制器加载了 %d 个 zone", len(zones))

	// ✅ 保存到本地缓存
	if err := utils.SaveFiles(zones, cacheFile); err != nil {
		// 保存失败不影响主流程，只记录警告
		log.Printf("⚠️ 保存 zone 到本地缓存失败: %v (不影响运行)", err)
	} else {
		log.Printf("✅ zone 已缓存到本地: %s", cacheFile)
	}

	return nil
}
