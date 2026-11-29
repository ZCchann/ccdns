package record

import (
	"ccdns/pkg/database/mysql"
	"ccdns/pkg/dns_response"
	"ccdns/pkg/response"

	"github.com/gin-gonic/gin"
)

// UpdateRecord 更新内存中的DNS record记录
// Route [POST] /api/record/update
func UpdateRecord(c *gin.Context) {
	var resp []mysql.DNSRecord
	if err := c.ShouldBindJSON(&resp); err != nil {
		response.Error(c, "ShouldBindJSON: "+err.Error())
		return
	}
	dns_response.GetRecordCache().LoadRecords(resp)
	response.Success(c)

}
