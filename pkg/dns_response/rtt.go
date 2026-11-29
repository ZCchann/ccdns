package dns_response

import (
	"context"
	"fmt"
	"github.com/miekg/dns"
	"sync"
	"time"
)

// UpstreamServer 上游DNS服务器
type UpstreamServer struct {
	Address string
	RTT     time.Duration
	mu      sync.RWMutex
}

//// UpdateRTT 更新RTT值
//func (u *UpstreamServer) UpdateRTT(rtt time.Duration) {
//	u.mu.Lock()
//	defer u.mu.Unlock()
//	// 使用指数移动平均 (EMA) 平滑RTT
//	if u.RTT == 0 {
//		u.RTT = rtt
//	} else {
//		u.RTT = (u.RTT*7 + rtt) / 8
//	}
//}

func (u *UpstreamServer) UpdateRTT(rtt time.Duration) {
	u.mu.Lock()
	defer u.mu.Unlock()

	oldRTT := u.RTT

	if u.RTT == 0 {
		u.RTT = rtt
	} else {
		u.RTT = (u.RTT*7 + rtt) / 8
	}

	// 🔍 调试: 打印 RTT 变化
	if oldRTT > 0 && (u.RTT > oldRTT*2 || u.RTT < oldRTT/2) {
		DebugLogPrint(fmt.Sprintf("⚠️ RTT 变化异常: %s, %v -> %v (新值: %v)",
			u.Address, oldRTT, u.RTT, rtt))
	}
}

// GetRTT 获取当前RTT
func (u *UpstreamServer) GetRTT() time.Duration {
	u.mu.RLock()
	defer u.mu.RUnlock()
	return u.RTT
}

// resolveUpstreamWithRTT 使用RTT策略查询上游DNS
func (s *DNSServer) resolveUpstreamWithRTT(r *dns.Msg, useGFW bool) (*dns.Msg, string) {
	servers := s.upstreamServers
	if useGFW {
		servers = s.gfwServers
		DebugLogPrint("🔐 使用 GFW 专用上游服务器组 (RTT模式)")
	}

	if len(servers) == 0 {
		DebugLogPrint("⚠ 没有配置上游DNS服务器")
		return nil, "no-upstream"
	}

	bestServer := s.selectBestServerFromList(servers)
	ctx := context.Background()

	resp, _, err := s.queryUpstream(ctx, bestServer, r)
	if err == nil && resp != nil {
		DebugLogPrint(fmt.Sprintf("✓ 使用最优上游: %s (RTT: %v)", bestServer.Address, bestServer.GetRTT()))
		return resp, bestServer.Address
	}

	DebugLogPrint(fmt.Sprintf("⚠ 最优上游 %s 查询失败,尝试其他服务器", bestServer.Address))

	// ✅ 失败时增加惩罚
	if err != nil {
		bestServer.mu.Lock()
		oldRTT := bestServer.RTT

		// 根据当前 RTT 决定惩罚策略
		if oldRTT < 1*time.Second {
			// 如果之前很快,翻倍惩罚
			bestServer.RTT = oldRTT * 2
		} else if oldRTT < 5*time.Second {
			// 如果已经比较慢,固定加2秒
			bestServer.RTT = oldRTT + 2*time.Second
		}
		// 如果已经>=5秒,不再增加

		// 最大惩罚10秒
		if bestServer.RTT > 10*time.Second {
			bestServer.RTT = 10 * time.Second
		}

		bestServer.mu.Unlock()
		DebugLogPrint(fmt.Sprintf("🔴 服务器 %s 失败,惩罚RTT: %v -> %v",
			bestServer.Address, oldRTT, bestServer.GetRTT()))
	}

	for _, server := range servers {
		if server == bestServer {
			continue
		}

		resp, _, err := s.queryUpstream(ctx, server, r)
		if err == nil && resp != nil {
			DebugLogPrint(fmt.Sprintf("✓ 使用备用上游: %s (RTT: %v)", server.Address, server.GetRTT()))
			return resp, server.Address
		}
	}

	DebugLogPrint("✗ 所有上游DNS服务器都查询失败")
	return nil, "all-upstream-failed"
}

// selectBestServerFromList 从指定列表中选择RTT最低的服务器
func (s *DNSServer) selectBestServerFromList(servers []*UpstreamServer) *UpstreamServer {
	if len(servers) == 0 {
		return nil
	}

	// 🔥 第一步: 收集所有有效的服务器(RTT > 0)
	validServers := make([]*UpstreamServer, 0)
	var best *UpstreamServer
	minRTT := time.Duration(1<<63 - 1)

	for _, server := range servers {
		rtt := server.GetRTT()

		if rtt > 0 {
			validServers = append(validServers, server)
			if rtt < minRTT {
				minRTT = rtt
				best = server
			}
		}
	}

	// 🔥 如果有有效服务器,返回最优的
	if len(validServers) > 0 {
		return best
	}

	// 🔥 如果所有服务器都无效(RTT=0),随机选一个尝试
	// 这种情况只会在预热全部失败时出现
	DebugLogPrint("⚠️ 所有服务器 RTT=0,随机选择一个")
	return servers[time.Now().UnixNano()%int64(len(servers))]
}

// selectBestServer 选择RTT最低的服务器(保留原有方法,向后兼容)
func (s *DNSServer) selectBestServer() *UpstreamServer {
	return s.selectBestServerFromList(s.upstreamServers)
}

// WarmupUpstreams 预热所有上游服务器,测量初始RTT
func (s *DNSServer) WarmupUpstreams() {
	DebugLogPrint("🔥 开始预热上游DNS服务器...")

	testMsg := new(dns.Msg)
	testMsg.SetQuestion("www.google.com.", dns.TypeA)

	// ✅ 使用较短的超时,避免等太久
	_, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	type warmupResult struct {
		server *UpstreamServer
		rtt    time.Duration
		err    error
	}

	// 普通组
	normalResults := make(chan warmupResult, len(s.upstreamServers))
	for _, server := range s.upstreamServers {
		go func(srv *UpstreamServer) {
			client := &dns.Client{Timeout: 2 * time.Second}

			startTime := time.Now()
			_, _, err := client.Exchange(testMsg, srv.Address)
			rtt := time.Since(startTime)

			normalResults <- warmupResult{server: srv, rtt: rtt, err: err}
		}(server)
	}

	// GFW组
	gfwResults := make(chan warmupResult, len(s.gfwServers))
	for _, server := range s.gfwServers {
		go func(srv *UpstreamServer) {
			client := &dns.Client{Timeout: 2 * time.Second}

			startTime := time.Now()
			_, _, err := client.Exchange(testMsg, srv.Address)
			rtt := time.Since(startTime)

			gfwResults <- warmupResult{server: srv, rtt: rtt, err: err}
		}(server)
	}

	// 收集结果并更新 RTT(只更新一次!)
	for i := 0; i < len(s.upstreamServers); i++ {
		result := <-normalResults
		if result.err == nil {
			result.server.mu.Lock()
			result.server.RTT = result.rtt
			result.server.mu.Unlock()
			DebugLogPrint(fmt.Sprintf("✓ 查询上游 %s 成功 (RTT: %v)", result.server.Address, result.rtt))
		} else {
			// 🔥 预热失败时,设置一个很大的惩罚值,让它排在最后
			result.server.mu.Lock()
			result.server.RTT = 10 * time.Second // 10秒惩罚
			result.server.mu.Unlock()
			DebugLogPrint(fmt.Sprintf("✗ 查询上游 %s 预热失败: %v (设置惩罚RTT: 10s)", result.server.Address, result.err))
		}
	}

	for i := 0; i < len(s.gfwServers); i++ {
		result := <-gfwResults
		if result.err == nil {
			result.server.mu.Lock()
			result.server.RTT = result.rtt
			result.server.mu.Unlock()
			DebugLogPrint(fmt.Sprintf("✓ 查询上游 %s 成功 (RTT: %v)", result.server.Address, result.rtt))
		} else {
			result.server.mu.Lock()
			result.server.RTT = 10 * time.Second
			result.server.mu.Unlock()
			DebugLogPrint(fmt.Sprintf("✗ 查询上游 %s 预热失败: %v (设置惩罚RTT: 10s)", result.server.Address, result.err))
		}
	}

	DebugLogPrint("✓ 上游DNS服务器预热完成")

	// 打印统计
	DebugLogPrint("📊 普通组 RTT 统计:")
	for _, srv := range s.upstreamServers {
		rtt := srv.GetRTT()
		if rtt > 0 {
			DebugLogPrint(fmt.Sprintf("  - %s: %v", srv.Address, rtt))
		} else {
			DebugLogPrint(fmt.Sprintf("  - %s: 预热失败", srv.Address))
		}
	}

	DebugLogPrint("📊 GFW组 RTT 统计:")
	for _, srv := range s.gfwServers {
		rtt := srv.GetRTT()
		if rtt > 0 {
			DebugLogPrint(fmt.Sprintf("  - %s: %v", srv.Address, rtt))
		} else {
			DebugLogPrint(fmt.Sprintf("  - %s: 预热失败", srv.Address))
		}
	}
}

func (s *DNSServer) queryUpstream(ctx context.Context, server *UpstreamServer, r *dns.Msg) (*dns.Msg, time.Duration, error) {
	client := &dns.Client{
		Timeout: 500 * time.Millisecond,
	}

	startTime := time.Now()
	resp, _, err := client.Exchange(r, server.Address)
	rtt := time.Since(startTime)

	select {
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	default:
	}

	if err != nil {
		DebugLogPrint(fmt.Sprintf("✗ 查询上游 %s 失败: %v (耗时: %v)", server.Address, err, rtt))
		return nil, rtt, err
	}

	// ✅ 只有成功时才更新RTT
	server.UpdateRTT(rtt)
	DebugLogPrint(fmt.Sprintf("✓ 查询上游 %s 成功 (RTT: %v)", server.Address, rtt))

	return resp, rtt, nil
}

func (s *DNSServer) resolveUpstreamRace(r *dns.Msg, useGFW bool) (*dns.Msg, string) {
	// 选择服务器组
	servers := s.upstreamServers
	if useGFW {
		servers = s.gfwServers
		DebugLogPrint("🔐 使用 GFW 专用上游服务器组 (并发模式)")
	}

	if len(servers) == 0 {
		DebugLogPrint("⚠ 没有配置上游DNS服务器")
		return nil, "no-upstream"
	}

	type result struct {
		resp   *dns.Msg
		server *UpstreamServer
		rtt    time.Duration
	}

	resultChan := make(chan result, len(servers))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 并发查询所有上游
	for _, server := range servers {
		go func(srv *UpstreamServer) {
			resp, rtt, err := s.queryUpstream(ctx, srv, r) // ✅ 直接使用返回的 rtt

			if err == nil && resp != nil {
				select {
				case resultChan <- result{resp: resp, server: srv, rtt: rtt}:
				case <-ctx.Done():
				}
			}
		}(server)
	}

	// 返回第一个成功的结果
	select {
	case res := <-resultChan:
		DebugLogPrint(fmt.Sprintf("✓ 并发查询: 最快响应来自 %s (RTT: %v)", res.server.Address, res.rtt))
		return res.resp, res.server.Address
	case <-ctx.Done():
		DebugLogPrint("✗ 并发查询超时,所有上游都未响应")
		return nil, "upstream-timeout"
	}
}

// GetUpstreamStats 获取所有上游服务器的RTT统计
func (s *DNSServer) GetUpstreamStats() map[string]time.Duration {
	stats := make(map[string]time.Duration)
	for _, server := range s.upstreamServers {
		stats[server.Address] = server.GetRTT()
	}
	return stats
}

// resolveUpstreamRoundRobin 使用轮询策略查询上游DNS
func (s *DNSServer) resolveUpstreamRoundRobin(r *dns.Msg, useGFW bool) (*dns.Msg, string) {
	servers := s.upstreamServers
	rrIndexPtr := &s.rrIndex
	rrMuPtr := &s.rrMu

	if useGFW {
		servers = s.gfwServers
		rrIndexPtr = &s.rrIndexGFW
		rrMuPtr = &s.rrMuGFW
		DebugLogPrint("🔐 使用 GFW 专用上游服务器组 (轮询模式)")
	}

	if len(servers) == 0 {
		DebugLogPrint("⚠ 没有配置上游DNS服务器")
		return nil, "no-upstream"
	}

	ctx := context.Background()

	rrMuPtr.Lock()
	startIndex := *rrIndexPtr
	*rrIndexPtr = (*rrIndexPtr + 1) % len(servers)
	rrMuPtr.Unlock()

	for i := 0; i < len(servers); i++ {
		index := (startIndex + i) % len(servers)
		server := servers[index]

		resp, _, err := s.queryUpstream(ctx, server, r) // ✅ 忽略返回的 rtt
		if err == nil && resp != nil {
			DebugLogPrint(fmt.Sprintf("✓ 轮询查询: 使用上游 %s (RTT: %v)", server.Address, server.GetRTT()))
			return resp, server.Address
		}

		DebugLogPrint(fmt.Sprintf("⚠ 轮询: 上游 %s 查询失败,尝试下一个", server.Address))
	}

	DebugLogPrint("✗ 轮询: 所有上游DNS服务器都查询失败")
	return nil, "all-upstream-failed"
}
