package dns_response

import (
	"fmt"
	"testing"
)

func TestDNSServer(t *testing.T) {
	domain := "www1.www2.example.com."

	fmt.Println(splitZone(domain))

}
