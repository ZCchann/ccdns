package dns_response

import (
	"ccdns/pkg/database/mysql"
	"fmt"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// resolveWithRTT 使用 RTT 策略解析(选择最快的上游)
func (s *DNSServer) resolveWithRTT(r *dns.Msg, rule *mysql.DNSForwardRule, useGFW bool) (*dns.Msg, string) {
	upstreams := s.buildUpstreamsFromRule(rule, useGFW)

	var bestUpstream *UpstreamServer
	minRTT := time.Duration(0)

	for _, upstream := range upstreams {
		if upstream.RTT == 0 {
			s.measureRTT(upstream)
		}
		if upstream.RTT > 0 && upstream.RTT < 10*time.Second {
			if minRTT == 0 || upstream.RTT < minRTT {
				minRTT = upstream.RTT
				bestUpstream = upstream
			}
		}
	}

	if bestUpstream == nil {
		bestUpstream = upstreams[0]
		DebugLogPrint(fmt.Sprintf("⚠️ 所有上游不可用,使用第一个: %s", bestUpstream.Address))
	} else {
		DebugLogPrint(fmt.Sprintf("✓ RTT策略选择: %s (RTT: %v)", bestUpstream.Address, bestUpstream.RTT))
	}

	// ✅ 替换为 exchangeWithTCPFallback
	t := time.Now()
	resp, node := s.exchangeWithTCPFallback(r, bestUpstream.Address)
	rtt := time.Since(t)

	if resp == nil {
		DebugLogPrint(fmt.Sprintf("⚠️ 上游查询失败: %s", bestUpstream.Address))
		bestUpstream.RTT = 10 * time.Second

		for _, upstream := range upstreams {
			if upstream == bestUpstream {
				continue
			}
			t = time.Now()
			resp, node = s.exchangeWithTCPFallback(r, upstream.Address)
			rtt = time.Since(t)
			if resp != nil {
				DebugLogPrint(fmt.Sprintf("✓ 备用上游成功: %s (RTT: %v)", upstream.Address, rtt))
				upstream.RTT = rtt
				return resp, node
			}
		}
		return nil, "RTT-AllFailed"
	}

	bestUpstream.RTT = rtt
	return resp, node
}

// resolveWithRoundRobin 使用轮询策略解析
func (s *DNSServer) resolveWithRoundRobin(r *dns.Msg, rule *mysql.DNSForwardRule, useGFW bool) (*dns.Msg, string) {
	upstreams := s.buildUpstreamsFromRule(rule, useGFW)

	if len(upstreams) == 0 {
		return nil, "RR-Empty"
	}

	s.rrMu.Lock()
	index := s.rrIndex % len(upstreams)
	s.rrIndex++
	s.rrMu.Unlock()

	selectedUpstream := upstreams[index]
	DebugLogPrint(fmt.Sprintf("✓ 轮询策略选择: %s (索引: %d/%d)",
		selectedUpstream.Address, index+1, len(upstreams)))

	resp, node := s.exchangeWithTCPFallback(r, selectedUpstream.Address)

	// ✅ 检查是否超时
	if strings.Contains(node, "Timeout") {
		DebugLogPrint(fmt.Sprintf("⏱️ 轮询主上游超时: %s", selectedUpstream.Address))
		// 继续尝试下一个，但保留超时信息
	} else if resp != nil {
		return resp, node
	}

	// 记录主上游失败的原因
	failedNode := node // 保存失败的节点信息（包含超时标识）

	DebugLogPrint(fmt.Sprintf("⚠️ 轮询主上游失败: %s (%s)", selectedUpstream.Address, node))

	// 尝试下一个
	for i := 1; i < len(upstreams); i++ {
		nextIndex := (index + i) % len(upstreams)
		nextUpstream := upstreams[nextIndex]
		resp, node = s.exchangeWithTCPFallback(r, nextUpstream.Address)

		if resp != nil && !strings.Contains(node, "Timeout") {
			DebugLogPrint(fmt.Sprintf("✓ 备用上游成功: %s", nextUpstream.Address))
			return resp, node
		}

		if strings.Contains(node, "Timeout") {
			DebugLogPrint(fmt.Sprintf("⏱️ 备用上游超时: %s", nextUpstream.Address))
		}
	}

	// ✅ 所有上游都失败，返回 nil 但保留最后的失败信息
	// 这样 handleDNSRequest 会构造 SERVFAIL 并记录到 CK
	return nil, failedNode
}
func (s *DNSServer) exchangeWithTCPFallback(r *dns.Msg, address string) (*dns.Msg, string) {
	// ✅ 转发前确保带上 EDNS0，告诉上游我们支持大包
	reqCopy := r.Copy()
	if reqCopy.IsEdns0() == nil {
		reqCopy.SetEdns0(4096, false)
	}

	udpClient := &dns.Client{
		Net:     "udp",
		Timeout: 500 * time.Millisecond,
	}

	resp, rtt, err := udpClient.Exchange(reqCopy, address)
	if err != nil {
		// ✅ 判断是否是超时
		if isTimeoutError(err) {
			DebugLogPrint(fmt.Sprintf("⏱️ UDP查询超时: %s (500ms)", address))
			return nil, fmt.Sprintf("RR-%s(Timeout)", address) // 返回超时标识
		}

		DebugLogPrint(fmt.Sprintf("⚠️ UDP查询失败: %s, error: %v", address, err))
		return nil, fmt.Sprintf("RR-%s(Error)", address)
	}

	if resp.Truncated {
		DebugLogPrint(fmt.Sprintf("⚠️ UDP响应被截断(TC=1): %s，切换TCP重查", address))
		tcpClient := &dns.Client{
			Net:     "tcp",
			Timeout: 2 * time.Second,
		}
		tcpResp, _, tcpErr := tcpClient.Exchange(reqCopy, address)
		if tcpErr != nil {
			// ✅ TCP 也可能超时
			if isTimeoutError(tcpErr) {
				DebugLogPrint(fmt.Sprintf("⏱️ TCP重查超时: %s (2s)", address))
				return resp, fmt.Sprintf("RR-%s(TC-TCPTimeout)", address)
			}
			DebugLogPrint(fmt.Sprintf("⚠️ TCP重查失败: %s, error: %v", address, tcpErr))
			return resp, fmt.Sprintf("RR-%s(TC-TCPError)", address)
		}
		DebugLogPrint(fmt.Sprintf("✓ TCP重查成功: %s (RTT: %dms)", address, rtt.Milliseconds()))
		return tcpResp, fmt.Sprintf("RR-%s(TCP)", address)
	}

	return resp, fmt.Sprintf("RR-%s", address)
}

// 辅助函数：判断是否是超时错误
func isTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	return strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "i/o timeout") ||
		strings.Contains(errStr, "deadline exceeded")
}

// resolveWithRace 使用竞速策略解析(同时查询所有上游,返回最快的结果)
func (s *DNSServer) resolveWithRace(r *dns.Msg, rule *mysql.DNSForwardRule, useGFW bool) (*dns.Msg, string) {
	upstreams := s.buildUpstreamsFromRule(rule, useGFW)

	if len(upstreams) == 0 {
		return nil, "Race-Empty"
	}

	DebugLogPrint(fmt.Sprintf("✓ 竞速策略: 同时查询 %d 个上游", len(upstreams)))

	type result struct {
		resp *dns.Msg
		node string
	}

	resultChan := make(chan result, len(upstreams))

	for _, upstream := range upstreams {
		go func(u *UpstreamServer) {
			// ✅ 替换为 exchangeWithTCPFallback
			resp, node := s.exchangeWithTCPFallback(r, u.Address)
			if resp != nil {
				resultChan <- result{resp: resp, node: node}
			} else {
				DebugLogPrint(fmt.Sprintf("⚠️ 竞速失败: %s", u.Address))
				resultChan <- result{resp: nil, node: u.Address}
			}
		}(upstream)
	}

	// ✅ 超时时间稍微放宽，因为 TCP fallback 最多需要 2s
	timeout := time.After(2500 * time.Millisecond)
	for i := 0; i < len(upstreams); i++ {
		select {
		case res := <-resultChan:
			if res.resp != nil {
				DebugLogPrint(fmt.Sprintf("✓ 竞速获胜: %s", res.node))
				return res.resp, fmt.Sprintf("Race-%s", res.node)
			}
		case <-timeout:
			DebugLogPrint("⚠️ 竞速超时")
			return nil, "Race-Timeout"
		}
	}

	return nil, "Race-AllFailed"
}

// buildUpstreamsFromRule 从规则构建上游服务器列表
func (s *DNSServer) buildUpstreamsFromRule(rule *mysql.DNSForwardRule, useGFW bool) []*UpstreamServer {
	// 根据 useGFW 选择上游DNS列表
	var dnsServers []string
	if useGFW {
		dnsServers = rule.UpstreamGFWDNS
		DebugLogPrint(fmt.Sprintf("✓ 使用 GFW 上游DNS: %v", dnsServers))
	} else {
		dnsServers = rule.UpstreamDns
		DebugLogPrint(fmt.Sprintf("✓ 使用普通上游DNS: %v", dnsServers))
	}

	servers := make([]*UpstreamServer, len(dnsServers))
	for i, addr := range dnsServers {
		address := addr
		if !strings.Contains(address, ":") {
			address = address + ":53"
		}
		servers[i] = &UpstreamServer{
			Address: address,
			RTT:     0,
		}
	}
	return servers
}

func (s *DNSServer) measureRTT(upstream *UpstreamServer) {
	client := new(dns.Client)
	client.Timeout = 2 * time.Second

	// 使用简单的 DNS 查询来测量 RTT(查询 . NS 记录)
	m := new(dns.Msg)
	m.SetQuestion(".", dns.TypeNS)

	start := time.Now()
	_, _, err := client.Exchange(m, upstream.Address)
	rtt := time.Since(start)

	if err != nil {
		// 查询失败,设置一个很大的 RTT 值
		upstream.RTT = 10 * time.Second
		DebugLogPrint(fmt.Sprintf("⚠️ RTT 测量失败: %s, error: %v", upstream.Address, err))
	} else {
		upstream.RTT = rtt
		DebugLogPrint(fmt.Sprintf("✓ RTT 测量成功: %s = %v", upstream.Address, rtt))
	}
}
