package zone

import (
	"ccdns/pkg/database/mysql"
	"ccdns/pkg/dns_response"
	"ccdns/pkg/response"

	"github.com/gin-gonic/gin"
)

// UpdateZone 更新内存中的zone
// Route [POST] /api/zone/update
func UpdateZone(c *gin.Context) {
	var resp []mysql.DNSZone
	if err := c.ShouldBindJSON(&resp); err != nil {
		response.Error(c, "ShouldBindJSON: "+err.Error())
		return
	}

	dns_response.UpdateZoneCache(resp)

	response.Success(c)
}
