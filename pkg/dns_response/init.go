package dns_response

import (
	"log"
	"net/http"
	"sync"

	"github.com/miekg/dns"
	"github.com/patrickmn/go-cache"
)

var (
	globalDNSServer *DNSServer
	serverOnce      sync.Once
)

func GetDNSServer() *DNSServer {
	if globalDNSServer == nil {
		log.Fatal("DNS server not initialized")
	}
	return globalDNSServer
}

// StartDNSServer 启动传统 DNS 服务器
func (s *DNSServer) StartDNSServer(DNSPort string) {
	dns.HandleFunc(".", s.handleDNSRequest)

	// UDP
	udpServer := &dns.Server{
		Addr: DNSPort,
		Net:  "udp",
	}
	// TCP
	tcpServer := &dns.Server{
		Addr: DNSPort,
		Net:  "tcp",
	}

	log.Printf("启动 DNS 服务器 (UDP+TCP) 在 %s", DNSPort)

	go func() {
		if err := udpServer.ListenAndServe(); err != nil {
			log.Fatalf("DNS UDP 启动失败: %v", err)
		}
	}()

	if err := tcpServer.ListenAndServe(); err != nil {
		log.Fatalf("DNS TCP 启动失败: %v", err)
	}
}

// StartDoHServer 启动 DoH 服务器
func (s *DNSServer) StartDoHServer(DoHPath, DoHPort string) {
	http.HandleFunc(DoHPath, s.handleDoH)

	// 添加健康检查端点
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	log.Printf("启动 DoH 服务器在 %s%s", DoHPort, DoHPath)
	if err := http.ListenAndServe(DoHPort, nil); err != nil {
		log.Fatalf("DoH 服务器启动失败: %v", err)
	}
}

func NewDNSServer(nodeName string, cacheInstance *cache.Cache) *DNSServer {
	// 默认转发上游

	server := &DNSServer{
		nodeName: nodeName,
		c:        cacheInstance,
	}

	// 🆕 设置全局实例
	serverOnce.Do(func() {
		globalDNSServer = server
	})

	return server
}
