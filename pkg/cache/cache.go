package cache

import (
	"strings"
	"time"

	"github.com/patrickmn/go-cache"
)

var (
	c *cache.Cache
)

func Init() {
	c = cache.New(600*time.Second, 10*time.Minute)
}

// GetCache 获取缓存
func GetCache() *cache.Cache {
	return c
}

// normalizeDomain 规范化域名 结尾加个.
func normalizeDomain(domain string) string {
	return strings.TrimSuffix(strings.ToLower(domain), ".")
}

// DeleteDomain 删除指定域名缓存
func DeleteDomain(domain []string) (count int) {
	if c == nil {
		return 0
	}
	for _, v := range domain {
		if v == "all" {
			return Clear()
		}
		d := normalizeDomain(v)
		// 保持DNS FQDN格式
		if !strings.HasSuffix(d, ".") {
			d += "."
		}

		for key := range c.Items() {
			if strings.HasPrefix(key, d+":") {
				count += 1
				c.Delete(key)
			}
		}
	}
	return count
}

// Clear 清空缓存
func Clear() int {

	if c == nil {
		return 0
	}

	count := len(c.Items())

	c.Flush()

	return count
}
