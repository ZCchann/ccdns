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
	"strings"
	"time"

	"github.com/levigross/grequests/v2"
)

// LoadRecords 加载所有记录到缓存（从控制器推送）
func (rc *RecordCache) LoadRecords(records []mysql.DNSRecord) {
	rc.mu.Lock()
	defer rc.mu.Unlock()

	// 清空旧缓存
	rc.cache = make(map[string]map[string][]mysql.DNSRecord)
	rc.zoneIndex = make(map[string][]string)

	// 只加载启用的记录
	enabledCount := 0
	for _, record := range records {
		if !record.Enabled {
			continue
		}

		rc.addRecordToCache(record)
		enabledCount++
	}

	log.Printf("✅ 已加载 %d 条 DNS 记录到record缓存（总计 %d 条，启用 %d 条）",
		enabledCount, len(records), enabledCount)
}

// addRecordToCache 添加单条记录到缓存（内部方法，需加锁）
func (rc *RecordCache) addRecordToCache(record mysql.DNSRecord) {
	// 构造完整域名
	fqdn := rc.buildFQDN(record.Host, record.Zone)
	recordType := strings.ToUpper(record.Type)

	// 初始化 map
	if rc.cache[fqdn] == nil {
		rc.cache[fqdn] = make(map[string][]mysql.DNSRecord)
	}

	// 添加记录
	rc.cache[fqdn][recordType] = append(rc.cache[fqdn][recordType], record)

	// 更新 zone 索引
	if !rc.containsString(rc.zoneIndex[record.Zone], fqdn) {
		rc.zoneIndex[record.Zone] = append(rc.zoneIndex[record.Zone], fqdn)
	}
}

// Query 查询 DNS 记录（主要接口，支持通配符）
func (rc *RecordCache) Query(domain string, recordType string) ([]mysql.DNSRecord, bool) {
	rc.mu.RLock()
	defer rc.mu.RUnlock()

	// 标准化输入
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	recordType = strings.ToUpper(recordType)

	// 1️⃣ 先尝试精确匹配
	if typeMap, found := rc.cache[domain]; found {
		if records, found := typeMap[recordType]; found && len(records) > 0 {
			rc.hitCount++
			DebugLogPrint(fmt.Sprintf("✓ 记录缓存命中(精确): %s %s (%d条)", domain, recordType, len(records)))
			return records, true
		}
	}

	// 2️⃣ 尝试通配符匹配
	parts := strings.Split(domain, ".")
	if len(parts) >= 2 {
		// 从最具体到最不具体的通配符尝试
		// 例如: test1.test2.example.com -> [*.test2.example.com, *.example.com]
		for i := 1; i < len(parts); i++ {
			wildcardDomain := "*." + strings.Join(parts[i:], ".")

			if typeMap, found := rc.cache[wildcardDomain]; found {
				if records, found := typeMap[recordType]; found && len(records) > 0 {
					rc.hitCount++
					DebugLogPrint(fmt.Sprintf("✓ 记录缓存命中(通配符): %s -> %s %s (%d条)",
						domain, wildcardDomain, recordType, len(records)))
					return records, true
				}
			}
		}
	}

	// 3️⃣ 尝试根通配符 *
	if typeMap, found := rc.cache["*"]; found {
		if records, found := typeMap[recordType]; found && len(records) > 0 {
			rc.hitCount++
			DebugLogPrint(fmt.Sprintf("✓ 记录缓存命中(根通配符): %s -> * %s (%d条)",
				domain, recordType, len(records)))
			return records, true
		}
	}

	rc.missCount++
	DebugLogPrint(fmt.Sprintf("✗ 记录缓存未命中: %s %s", domain, recordType))
	return nil, false
}

// buildFQDN 构建完整域名
func (rc *RecordCache) buildFQDN(host, zone string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	zone = strings.ToLower(strings.TrimSuffix(zone, "."))

	// @ 或空表示根域名
	if host == "" || host == "@" {
		return zone
	}

	return host + "." + zone
}

// containsString 检查字符串是否在切片中
func (rc *RecordCache) containsString(slice []string, str string) bool {
	for _, s := range slice {
		if s == str {
			return true
		}
	}
	return false
}

// DownloadRecord 从控制端下载record数据
func DownloadRecord() (err error) {
	cacheFile := "record.json"
	url := fmt.Sprintf("http://%s:5100/api/resolver/get_all_record", conf.Conf().ControllerIP)
	// 获取节点版本信息
	v := version.Get()

	resp, err := grequests.Get(context.Background(), url,
		grequests.FromRequestOptions(&grequests.RequestOptions{
			Headers: map[string]string{
				"X-API-Key": resolver.GetAPIKey(),
				// 上报节点版本信息
				"X-Node-Version": v.Version,
				"X-Git-Commit":   v.GitCommit,
			},
			RequestTimeout: 10 * time.Second,
		}),
	)
	if err != nil {
		log.Printf("从控制器获取DNS record数据失败: %v, 尝试加载本地缓存", err)

		return utils.LoadFromCache[mysql.DNSRecord](cacheFile, func(rules []mysql.DNSRecord) error {
			GetRecordCache().LoadRecords(rules)
			return nil
		})
	}

	// 检查 HTTP 状态码
	if !resp.Ok {
		log.Printf("⚠️ 从控制器获取DNS record返回错误状态: %d, 尝试加载本地缓存", resp.StatusCode)
		return utils.LoadFromCache[mysql.DNSRecord](cacheFile, func(rules []mysql.DNSRecord) error {
			GetRecordCache().LoadRecords(rules)
			return nil
		})
	}

	var records []mysql.DNSRecord
	err = resp.JSON(&records)
	if err != nil {
		err = fmt.Errorf("JSON序列化DNS record失败: %v", err)
		return err
	}
	// 加载记录到内存
	GetRecordCache().LoadRecords(records)

	err = utils.SaveFiles(records, cacheFile)
	if err != nil {
		err = fmt.Errorf("保存record到文件失败: %v", err)
		return
	}
	return
}
