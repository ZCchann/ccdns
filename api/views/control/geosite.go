package control

import (
	"ccdns/pkg/response"
	v2flyroutercommon "ccdns/pkg/v2fly-routercommon"

	"github.com/gin-gonic/gin"
)

// UpdateGeoSite 从控制器重新获取geosite规则
// Route[POST] /api/control/update_geosite_code
func UpdateGeoSite(c *gin.Context) {
	var req v2flyroutercommon.V2flyRules

	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, "ShouldBindJSON: "+err.Error())
		return
	}
	v2flyroutercommon.GlobalRule.LoadRules(req.CnList, req.OverseasList, req.ForcedCN, req.ForcedOverseas)
	response.Success(c)
}

// UpdateGeoSiteDat 从控制器重新获取geosite.dat文件内容
// Route[GET] /api/control/update_geosite_dat
func UpdateGeoSiteDat(c *gin.Context) {
	v2flyroutercommon.DownloadFile()
	response.Success(c)
}
