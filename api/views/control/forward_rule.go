package control

import (
	"ccdns/pkg/dns_response"
	"ccdns/pkg/response"
	"fmt"

	"github.com/gin-gonic/gin"
)

func CheckForwardRule(c *gin.Context) {
	url := c.Query("url")

	fmt.Println("url ", url)
	fmt.Println(dns_response.GetRuleMatcher().MatchDomain(url))
	response.Success(c)
}
