package v2fly_routercommon

import (
	"ccdns/initialize/conf"
	"ccdns/initialize/version"
	"ccdns/pkg/logger"
	"ccdns/pkg/resolver"
	"ccdns/pkg/utils"
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/levigross/grequests/v2"
	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

// preloadSite 预加载单个站点到内存
func (r *GeoSiteReader) preloadSite(site *routercommon.GeoSite) {
	code := site.GetCountryCode()

	cache := &GeoSiteCache{
		FullDomains:   make(map[string]bool),
		RootDomains:   make(map[string]bool),
		PlainKeywords: make([]string, 0),
		RegexRules:    make([]*regexp.Regexp, 0),
		AllRules:      make([]DomainRule, 0, len(site.GetDomain())),
	}

	for _, domain := range site.GetDomain() {
		value := strings.ToLower(domain.GetValue())
		domainType := domain.GetType()

		// 构建属性 map
		attrs := make(map[string]bool)
		for _, attr := range domain.GetAttribute() {
			attrs[attr.GetKey()] = true
		}

		rule := DomainRule{
			Type:       domainType,
			Value:      domain.GetValue(),
			Attributes: attrs,
		}

		switch domainType {
		case routercommon.Domain_Full:
			// 完整域名匹配
			cache.FullDomains[value] = true

		case routercommon.Domain_RootDomain:
			// 根域名匹配（支持子域名）
			cache.RootDomains[value] = true

		case routercommon.Domain_Plain:
			// 关键字匹配
			cache.PlainKeywords = append(cache.PlainKeywords, value)

		case routercommon.Domain_Regex:
			// 正则表达式匹配（预编译）
			if re, err := regexp.Compile(value); err == nil {
				cache.RegexRules = append(cache.RegexRules, re)
				rule.Regex = re
			}
		}

		cache.AllRules = append(cache.AllRules, rule)
	}

	r.mu.Lock()
	r.siteCache[code] = cache
	r.mu.Unlock()
}

// PrintStats 打印统计信息
func PrintStats() {
	stats := Reader.GetStats()
	fmt.Printf("📊 统计信息:\n")
	fmt.Printf("  - 版本: %s\n", Reader.Version)
	fmt.Printf("  - 更新时间: %v\n", Reader.LastUpdated)
	fmt.Printf("  - 站点数: %d\n", stats["total_sites"])
	//fmt.Printf("  - 规则总数: %d\n", stats["total_rules"])
	fmt.Printf("  - Full: %d\n", stats["full_domains"])
	fmt.Printf("  - RootDomain: %d\n", stats["root_domains"])
	fmt.Printf("  - Plain: %d\n", stats["plain_rules"])
	fmt.Printf("  - Regex: %d\n", stats["regex_rules"])
}

// GetReader 获取全局 Reader
func GetReader() *GeoSiteReader {
	return Reader
}

// DownloadFile 远程下载v2ray dat文件
func DownloadFile() (err error) {
	cacheFile := "v2fly.json"
	url := fmt.Sprintf("http://%s:5100/api/resolver/get_dat", conf.Conf().ControllerIP)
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
		log.Printf("从控制器获取GFW规则失败: %v, 尝试加载本地缓存", err)
		err = loadV2flyDatFromCache(cacheFile)
		return
	}

	if !resp.Ok {
		log.Printf("从控制器获取GFW规则失败，HTTP状态码: %d, 尝试加载本地缓存", resp.StatusCode)
		err = loadV2flyDatFromCache(cacheFile)
		return
	}

	var rules RuleUpdateJSON
	err = resp.JSON(&rules)
	if err != nil {
		err = fmt.Errorf("❌ 从控制器获取GFW规则 json序列化规则表失败: %v", err)
		return
	}

	reader := &GeoSiteReader{
		siteCache:   make(map[string]*GeoSiteCache),
		Version:     rules.Version,
		LastUpdated: rules.UpdatedAt,
	}

	if err := reader.ApplyJSONRules(&rules); err != nil {
		err = fmt.Errorf("❌ 应用失败: %v", err)
		return err
	}
	// 丢去给内存
	Reader = reader

	log.Println("✅ GFW规则更新成功")

	err = utils.SaveFiles(rules, cacheFile)
	if err != nil {
		logger.Error("❌ 保存规则到文件失败: %v", err)
	} else {
		logger.Info("✅ 保存规则到文件成功")
	}
	return
}

// loadV2flyDatFromCache 从本地文件加载规则
func loadV2flyDatFromCache(cacheFile string) error {
	log.Printf("尝试从本地文件加载规则: %s", cacheFile)

	path := "./conf/rules/"
	fullPath := path + cacheFile

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		return fmt.Errorf("❌ 本地缓存文件不存在: %s, 无法加载规则", cacheFile)
	}

	data, err := os.ReadFile(fullPath)
	if err != nil {
		return fmt.Errorf("❌ 读取本地缓存失败: %v", err)
	}

	var rules RuleUpdateJSON
	if err := sonic.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("❌ 解析本地缓存失败: %v", err)
	}

	// 构建 reader（和远程逻辑一致）
	reader := &GeoSiteReader{
		siteCache:   make(map[string]*GeoSiteCache),
		Version:     rules.Version,
		LastUpdated: rules.UpdatedAt,
	}

	// 应用规则
	if err := reader.ApplyJSONRules(&rules); err != nil {
		return fmt.Errorf("❌ 应用本地规则失败: %v", err)
	}

	// 丢到全局
	Reader = reader

	log.Printf("✅ 从本地缓存加载 GFW 规则成功，版本: %s", rules.Version)
	return nil
}
