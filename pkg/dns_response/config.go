package dns_response

import (
	"log"
	"strings"
)

// UpdateUpstreams 更新内存中的DNS上游信息
func (s *DNSServer) UpdateUpstreams(defaultDNS, gfwDNS []string) {
	s.serversMu.Lock()
	defer s.serversMu.Unlock()

	// 更新默认上游
	if len(defaultDNS) > 0 {
		servers := make([]*UpstreamServer, len(defaultDNS))
		for i, addr := range defaultDNS {
			servers[i] = &UpstreamServer{
				Address: addr + ":53",
				RTT:     0,
			}
		}
		s.upstreamServers = servers
		s.rrIndex = 0
		log.Printf("✅ 已更新默认DNS上游: %v", defaultDNS)
	}

	// 更新 GFW 上游
	if len(gfwDNS) > 0 {
		gfwServers := make([]*UpstreamServer, len(gfwDNS))
		for i, addr := range gfwDNS {
			gfwServers[i] = &UpstreamServer{
				Address: addr + ":53",
				RTT:     0,
			}
		}
		s.gfwServers = gfwServers
		s.rrIndexGFW = 0
		log.Printf("✅ 已更新GFW DNS上游: %v", gfwDNS)
	}

	// 🆕 更新后重新预热RTT
	go s.WarmupUpstreams()
}

// GetUpstreamsInfo 获取当前上游服务器信息
func (s *DNSServer) GetUpstreamsInfo() map[string]interface{} {
	s.serversMu.RLock()
	defer s.serversMu.RUnlock()

	// 提取默认上游地址
	var defaultUpstreams []string
	for _, server := range s.upstreamServers {
		defaultUpstreams = append(defaultUpstreams, strings.Split(server.Address, ":")[0])

	}

	// 提取GFW上游地址
	var gfwUpstreams []string
	for _, server := range s.gfwServers {
		gfwUpstreams = append(gfwUpstreams, strings.Split(server.Address, ":")[0])
	}

	return map[string]interface{}{
		"node_name":         s.nodeName,
		"default_upstreams": defaultUpstreams,
		"gfw_upstreams":     gfwUpstreams,
		//"current_default_index": s.rrIndex,
		//"current_gfw_index":     s.rrIndexGFW,
	}
}
