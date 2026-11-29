package forward

import (
	"ccdns/pkg/database/mysql"
	"ccdns/pkg/dns_response"
	"ccdns/pkg/response"

	"github.com/gin-gonic/gin"
)

// UpdateForwardRules 控制器推送至解析器 更新转发规则
// Route[POST] /api/forward/update
func UpdateForwardRules(c *gin.Context) {
	var resp []mysql.DNSForwardRule
	if err := c.ShouldBindJSON(&resp); err != nil {
		response.Error(c, "ShouldBindJSON: "+err.Error())
		return
	}

	dns_response.GetRuleMatcherV2().LoadRules(resp)

	response.Success(c)
}
