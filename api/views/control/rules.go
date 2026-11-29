package control

import (
	"ccdns/pkg/response"
	"ccdns/pkg/v2fly-routercommon"
	"compress/gzip"
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// UpdateRulesHandler 更新V2ray dat
// Route[POST] /api/control/update_dat
func UpdateRulesHandler(c *gin.Context) {
	log.Println("📥 收到规则更新请求")

	// 处理 gzip
	var reader io.Reader = c.Request.Body
	if c.GetHeader("Content-Encoding") == "gzip" {
		gzipReader, err := gzip.NewReader(c.Request.Body)
		if err != nil {
			log.Printf("❌ gzip 解压失败: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "invalid gzip body",
			})
			return
		}
		defer gzipReader.Close()
		reader = gzipReader
	}

	// 解析 JSON
	var ruleUpdate v2fly_routercommon.RuleUpdateJSON
	if err := json.NewDecoder(reader).Decode(&ruleUpdate); err != nil {
		log.Printf("❌ 解析失败: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	// 应用规则
	if err := v2fly_routercommon.GetReader().ApplyJSONRules(&ruleUpdate); err != nil {
		response.Error(c, err.Error())
		return
	}

	response.Success(c)
}

type resData struct {
	Version     string      `json:"version"`
	LastUpdated string      `json:"last_updated"`
	TotalSites  int         `json:"total_sites"`
	FullDomains int         `json:"full_domains"`
	RootDomains int         `json:"root_domains"`
	PlainRules  int         `json:"plain_rules"`
	RegexRules  int         `json:"regex_rules"`
	RuleList    []string    `json:"rule_list"`
	Status      interface{} `json:"status"`
}

func GetRuleStatus(c *gin.Context) {
	var res resData
	// 获取文件状态
	data := v2fly_routercommon.GetReader().GetStats()

	res.Version = v2fly_routercommon.Reader.Version
	res.LastUpdated = v2fly_routercommon.Reader.LastUpdated.Format("2006-01-02 15:04:05")
	res.TotalSites = data["total_sites"].(int)
	res.FullDomains = data["full_domains"].(int)
	res.RootDomains = data["root_domains"].(int)
	res.PlainRules = data["plain_rules"].(int)
	res.RegexRules = data["regex_rules"].(int)

	response.Data(c, res)

}

func GetRuleListHandler(c *gin.Context) {
	response.Data(c, v2fly_routercommon.Reader.GetAllSiteCodes())
}
