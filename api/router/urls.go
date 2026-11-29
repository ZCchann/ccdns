package router

import (
	"ccdns/api/views/control"
	"ccdns/api/views/forward"
	"ccdns/api/views/record"
	"ccdns/api/views/zone"
	"ccdns/pkg/metrics"
	"ccdns/pkg/middleware"

	"github.com/gin-gonic/gin"
)

func Register(r *gin.Engine) {
	r.Use(middleware.Cross()) //解决前端跨域请求报错问题
	r.GET("/ping", func(c *gin.Context) {
		c.JSON(200, "pong")
	})

	zoneApi := r.Group("/api/zone")
	{
		zoneApi.POST("/update", zone.UpdateZone) // 更新内存中的zone
	}
	recordApi := r.Group("/api/record")
	{
		recordApi.POST("/update", record.UpdateRecord) // 更新内存中的记录
	}

	metricsURL := r.Group("/metrics")
	{
		metricsURL.GET("/health", metrics.HandleHealth)         //健康检查
		metricsURL.GET("/", metrics.HandleMetrics)              // 实时监控数据API
		metricsURL.GET("/prometheus", metrics.HandlePrometheus) //实时监控数据API 普米格式
	}
	controlApi := r.Group("/api/control")
	{
		controlApi.GET("/get_dns_cache", control.GetDnsCache)           // 获取DNS缓存列表
		controlApi.POST("/delete_dns_cache", control.DeleteDnsCache)    // 删除DNS缓存
		controlApi.GET("/get_dns_zone_cache", control.GetZoneCache)     // 获取DNS ZONE缓存列表
		controlApi.GET("/get_rules", control.GetRuleListHandler)        // 获取海内外规则名称
		controlApi.GET("/check", control.CheckForwardRule)              // 检查转发规则
		controlApi.POST("/update_geosite_code", control.UpdateGeoSite)  // 更新geosite规则
		controlApi.GET("/update_geosite_dat", control.UpdateGeoSiteDat) // 触发更新 geosite.dat文件

	}
	ForwardApi := r.Group("/api/forward")
	{
		ForwardApi.POST("/update", forward.UpdateForwardRules) // 更新转发规则
	}
	geoSiteApi := r.Group("/api/geosite")
	{
		geoSiteApi.GET("/status", control.GetRuleStatus)
	}

}
