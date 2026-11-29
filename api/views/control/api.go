package control

import (
	"ccdns/pkg/cache"
	"ccdns/pkg/dns_response"
	"ccdns/pkg/response"

	"github.com/gin-gonic/gin"
)

// GetDnsCache 获取dns缓存
// Route[GET] /api/control/get_dns_cache
func GetDnsCache(c *gin.Context) {
	items := cache.GetCache().Items()
	result := make(map[string]interface{}, len(items))

	for k, v := range items {
		result[k] = v.Object // 只取真实数据
	}

	response.Data(c, result)
}

// GetZoneCache 获取zone缓存
// Route[GET] /api/control/get_zone_cache
func GetZoneCache(c *gin.Context) {
	response.Data(c, dns_response.GetZoneCache())
}

// DeleteDnsCache 删除dns缓存
// Route[POST] /api/control/delete_dns_cache
func DeleteDnsCache(c *gin.Context) {
	var req struct {
		Domain []string `json:"domain"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, "ShouldBindJSON: "+err.Error())
		return
	}

	// 返回传参
	type ret struct {
		DeleteCount int `json:"delete_count"`
	}
	count := cache.DeleteDomain(req.Domain)

	response.Data(c, ret{DeleteCount: count})
}
