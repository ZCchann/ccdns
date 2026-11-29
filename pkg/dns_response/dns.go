package dns_response

import (
	"ccdns/pkg/database/mysql"
	"ccdns/pkg/metrics"
	v2flyroutercommon "ccdns/pkg/v2fly-routercommon"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// ------------------------ 主入口 ------------------------

func (s *DNSServer) handleDNSRequest(w dns.ResponseWriter, r *dns.Msg) {
	startTime := time.Now()
	sourceAddr := w.RemoteAddr().String()

	if len(r.Question) == 0 {
		DebugLogPrint("收到空的 DNS 请求")
		return
	}

	queryDomain := r.Question[0].Name
	queryType := r.Question[0].Qtype
	queryTypeStr := dns.TypeToString[queryType]

	var (
		isInternal bool
		resolve    bool
		parseNode  string
		resp       *dns.Msg
	)

	// 获取请求url的zone
	zone, err := splitZone(queryDomain)
	if err != nil {
		DebugLogPrint(fmt.Sprintf("⚠ splitZone 失败: %s, error: %v, 使用原始域名", queryDomain, err))
		zone = strings.TrimSuffix(queryDomain, ".")
	}

	// ---------- 内网解析 ----------
	InZone, recursionEnabled := IsInZoneCache(zone)
	DebugLogPrint(fmt.Sprintf("请求域名: %s (%s) -> 内网: %v, 递归: %v", queryDomain, queryTypeStr, InZone, recursionEnabled))

	if InZone {
		t1 := time.Now()
		DebugLogPrint("开始内网解析")

		resp, isInternal, resolve = s.resolveInternalV2(queryDomain, zone, queryType, r)
		internalLatency := time.Since(t1).Milliseconds()
		metrics.GetMetrics().RecordInternalLatency(internalLatency)

		if internalLatency > 100 {
			DebugLogPrint(fmt.Sprintf("⚠️ 内网查询慢: %dms, domain=%s", internalLatency, queryDomain))
		}

		if isInternal {
			parseNode = "Internal-DB"

			if resolve {
				DebugLogPrint(fmt.Sprintf("✓ 内网解析命中 (耗时: %dms)，直接返回结果", internalLatency))
				s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, parseNode)
				return
			}

			if !recursionEnabled {
				DebugLogPrint("✓ 内网无结果且递归查询已关闭，返回 NXDOMAIN")
				s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, parseNode)
				return
			}

			// 内网域名IPV6递归控制
			inZone, IPV6Enable := IsInZoneCacheIPV6(zone)
			if queryType == dns.TypeAAAA && inZone && !IPV6Enable {
				DebugLogPrint("✓ IPv6查询已关闭，返回 NXDOMAIN")
				resp = new(dns.Msg)
				resp.SetReply(r)
				resp.Authoritative = true
				resp.RecursionAvailable = true
				// ✅ 不设置 NXDOMAIN，保持 NOERROR，表示域名存在但无AAAA记录
				// ✅ 加 SOA 到 AUTHORITY SECTION
				resp.Ns = []dns.RR{buildSOA(zone)}
				s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, parseNode)
				return // ✅ 添加 return，阻止继续执行
			}
			DebugLogPrint("内网无结果但递归查询已开启，转发上游 DNS")
		}
	}

	// ---------- 查询缓存 ----------
	cacheKey := fmt.Sprintf("%s:%s", queryDomain, queryTypeStr)
	t2 := time.Now()

	if cachedData, found := s.c.Get(cacheKey); found {
		cacheLatency := time.Since(t2).Microseconds()
		metrics.GetMetrics().RecordCacheLatency(cacheLatency)

		if cacheLatency > 1000 {
			DebugLogPrint(fmt.Sprintf("⚠️ 缓存查询慢: %dμs, key=%s", cacheLatency, cacheKey))
		}

		if cachedMsg, ok := cachedData.(*dns.Msg); ok {
			DebugLogPrint("✓ 查询缓存命中，直接返回结果，跳过上游查询")
			resp = cachedMsg.Copy()
			resp.Id = r.Id
			parseNode = "Cache"
			s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, parseNode)
			return
		} else {
			DebugLogPrint("⚠ 缓存数据类型错误，删除缓存")
			s.c.Delete(cacheKey)
		}
	}
	DebugLogPrint("✗ 缓存未命中")

	// ---------- 私有反向域名短路 ----------
	if isPrivateReverseDomain(queryDomain) {
		DebugLogPrint(fmt.Sprintf("✓ 私有IP反向查询，直接返回 NXDOMAIN: %s", queryDomain))
		resp = new(dns.Msg)
		resp.SetRcode(r, dns.RcodeNameError)
		s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, "PrivateReverse")
		return
	}

	// ---------- 上游解析 ----------
	// 🆕 使用规则匹配器
	matchedRule := GetRuleMatcherV2().MatchDomain(queryDomain)
	if matchedRule == nil {
		// 🔴 没有匹配任何规则，返回 SERVFAIL
		DebugLogPrint(fmt.Sprintf("❌ 域名 %s 未匹配任何转发规则", queryDomain))
		resp = new(dns.Msg)
		resp.SetRcode(r, dns.RcodeServerFailure)
		s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, "NoRule")
		return
	}

	DebugLogPrint(fmt.Sprintf("📋 匹配规则: %s (优先级:%d, 类型:%s, 策略:%s)",
		matchedRule.Name, matchedRule.Priority, matchedRule.MatchType, matchedRule.UpstreamType))
	DebugLogPrint(fmt.Sprintf("   上游DNS: %v", matchedRule.UpstreamDns))

	// 验证上游 DNS 列表
	if len(matchedRule.UpstreamDns) == 0 {
		DebugLogPrint(fmt.Sprintf("❌ 规则 %s 的上游DNS列表为空", matchedRule.Name))
		resp = new(dns.Msg)
		resp.SetRcode(r, dns.RcodeServerFailure)
		s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, "EmptyUpstream")
		return
	}

	t3 := time.Now()

	useGFW := false
	if matchedRule.EnabledUpstreamGFW {
		useGFW = v2flyroutercommon.Rule(queryDomain)
	}

	// 🆕 根据规则的策略类型选择解析方法
	switch matchedRule.UpstreamType {
	case "rtt":
		resp, parseNode = s.resolveWithRTT(r, matchedRule, useGFW)
	case "round_robin":
		resp, parseNode = s.resolveWithRoundRobin(r, matchedRule, useGFW)
	case "race":
		resp, parseNode = s.resolveWithRace(r, matchedRule, useGFW)
	default:
		DebugLogPrint(fmt.Sprintf("⚠️ 未知的上游类型: %s，使用 RTT 策略", matchedRule.UpstreamType))
		resp, parseNode = s.resolveWithRTT(r, matchedRule, useGFW)
	}

	upstreamLatency := time.Since(t3).Milliseconds()
	metrics.GetMetrics().RecordUpstreamLatency(upstreamLatency)

	ruleInfo := fmt.Sprintf("Rule:%s->%s", matchedRule.Name, matchedRule.UpstreamType)

	if upstreamLatency > 1000 {
		DebugLogPrint(fmt.Sprintf("⚠️ 上游查询慢: %dms, domain=%s, node=%s, rule=%s",
			upstreamLatency, queryDomain, parseNode, ruleInfo))
	} else {
		DebugLogPrint(fmt.Sprintf("✓ 上游解析完成 (耗时: %dms, rule=%s)", upstreamLatency, ruleInfo))
	}

	if resp == nil {
		DebugLogPrint(fmt.Sprintf("⚠ 上游查询失败,返回 SERVFAIL: domain=%s", queryDomain))
		resp = new(dns.Msg)
		resp.SetRcode(r, dns.RcodeServerFailure)
	}

	if InZone && resp != nil {
		resp.Authoritative = true
	}

	// ---------- 缓存策略 ----------
	if resp != nil {
		shouldCache := false
		var cacheDuration time.Duration
		var cacheType string

		switch resp.Rcode {
		case dns.RcodeSuccess:
			if len(resp.Answer) > 0 {
				shouldCache = true
				cacheDuration = s.getMinTTL(resp, matchedRule.DefaultTTL)
				cacheType = "SUCCESS"
			} else {
				shouldCache = true
				switch queryTypeStr {
				case "HTTPS", "SVCB":
					cacheDuration = 30 * time.Minute
					cacheType = "EMPTY-HTTPS"
				default:
					cacheDuration = 5 * time.Minute
					cacheType = "EMPTY"
				}
			}
		case dns.RcodeNameError:
			shouldCache = true
			cacheDuration = 5 * time.Minute
			cacheType = "NXDOMAIN"
		case dns.RcodeServerFailure:
			shouldCache = true
			cacheDuration = 30 * time.Second
			cacheType = "SERVFAIL"
		}

		if shouldCache {
			DebugLogPrint(fmt.Sprintf("✓ 设置缓存 (%s): %s, TTL: %v", cacheType, cacheKey, cacheDuration))
			s.c.Set(cacheKey, resp.Copy(), cacheDuration)
		}
	}

	// ---------- 记录查询结果 ----------
	s.logAndRespond(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, r, parseNode)
}

// ------------------------ 上游解析 ------------------------
// buildDNSAnswer 构建DNS记录
func (s *DNSServer) buildDNSAnswer(record mysql.DNSRecord, domain string) dns.RR {
	header := dns.RR_Header{
		Name:   domain,
		Rrtype: dns.StringToType[record.Type],
		Class:  dns.ClassINET,
		Ttl:    record.TTL,
	}

	switch record.Type {
	case "A":
		return &dns.A{Hdr: header, A: net.ParseIP(record.Data)}
	case "AAAA":
		return &dns.AAAA{Hdr: header, AAAA: net.ParseIP(record.Data)}
	case "CNAME":
		return &dns.CNAME{Hdr: header, Target: dns.Fqdn(record.Data)}
	case "MX":
		return &dns.MX{Hdr: header, Preference: uint16(record.Priority), Mx: dns.Fqdn(record.Data)}
	case "TXT":
		return &dns.TXT{Hdr: header, Txt: []string{record.Data}}
	case "NS":
		return &dns.NS{Hdr: header, Ns: dns.Fqdn(record.Data)}
	case "PTR":
		return &dns.PTR{Hdr: header, Ptr: dns.Fqdn(record.Data)}
	}
	return nil
}

// resolveInternalV2 内网解析（使用缓存）
func (s *DNSServer) resolveInternalV2(queryDomain, zone string, queryType uint16, r *dns.Msg) (*dns.Msg, bool, bool) {
	queryTypeStr := dns.TypeToString[queryType]
	var records []mysql.DNSRecord
	var found bool

	if queryType == dns.TypeANY {
		allTypes := []string{"A", "AAAA", "CNAME", "MX", "TXT", "NS", "PTR"}
		for _, t := range allTypes {
			rr, f := GetRecordCache().Query(queryDomain, t)
			if f && len(rr) > 0 {
				records = append(records, rr...)
				found = true
			}
		}
	} else {
		records, found = GetRecordCache().Query(queryDomain, queryTypeStr)

		// 没有目标类型记录时,回退查 CNAME(CNAME 不能与其他类型共存)
		if (!found || len(records) == 0) && queryType != dns.TypeCNAME {
			if cn, f := GetRecordCache().Query(queryDomain, "CNAME"); f && len(cn) > 0 {
				records = cn
				found = true
			}
		}
	}

	if !found || len(records) == 0 {
		m := new(dns.Msg)
		m.SetReply(r)
		m.Authoritative = true
		m.Ns = []dns.RR{buildSOA(zone)}

		if !GetRecordCache().DomainExists(queryDomain) {
			// 域名完全不存在 → NXDOMAIN
			m.SetRcode(r, dns.RcodeNameError)
		}
		// 域名存在但无此类型 → 保持 NOERROR 空响应

		return m, true, false
	}

	// 构造 DNS 响应
	m := new(dns.Msg)
	m.SetReply(r)
	m.Authoritative = true

	for _, record := range records {
		rr := s.buildDNSRecord(queryDomain, record)
		if rr != nil {
			m.Answer = append(m.Answer, rr)
		}
	}

	if len(m.Answer) > 0 {
		// CNAME 命中且查询类型不是 CNAME/ANY → 沿链继续解析(内网优先,再上游)
		if queryType != dns.TypeCNAME && queryType != dns.TypeANY {
			s.followCNAMEChain(m, queryType)
		}
		return m, true, true
	}

	// 域名存在但无此类型记录 → NOERROR 空响应(不是 NXDOMAIN)
	m.Ns = []dns.RR{buildSOA(zone)}
	return m, true, false
}

// followCNAMEChain 沿 CNAME 链继续解析:每一跳先查内网库,内网没有再走上游
func (s *DNSServer) followCNAMEChain(m *dns.Msg, queryType uint16) {
	qtypeStr := dns.TypeToString[queryType]

	for depth := 0; depth < 8; depth++ {
		if len(m.Answer) == 0 {
			return
		}
		cn, ok := m.Answer[len(m.Answer)-1].(*dns.CNAME)
		if !ok {
			return // 末尾已不是 CNAME,链结束
		}

		target := cn.Target
		targetKey := strings.TrimSuffix(target, ".")

		// 1) 内网有目标类型记录 → 追加并结束
		if recs, f := GetRecordCache().Query(targetKey, qtypeStr); f && len(recs) > 0 {
			for _, rec := range recs {
				if rr := s.buildDNSRecord(target, rec); rr != nil {
					m.Answer = append(m.Answer, rr)
				}
			}
			return
		}

		// 2) 内网目标又是 CNAME → 追加后继续下一跳
		if recs, f := GetRecordCache().Query(targetKey, "CNAME"); f && len(recs) > 0 {
			if rr := s.buildDNSRecord(target, recs[0]); rr != nil {
				m.Answer = append(m.Answer, rr)
				continue
			}
			return
		}

		// 3) 内网没有 → 走上游解析目标,合并结果
		req := new(dns.Msg)
		req.SetQuestion(dns.Fqdn(target), queryType)
		req.RecursionDesired = true

		DebugLogPrint(fmt.Sprintf("CNAME 目标 %s 内网无记录,转发上游", target))
		if resp := s.resolveUpstreamForDomain(req, targetKey); resp != nil {
			m.Answer = append(m.Answer, resp.Answer...)
			// 目标 NXDOMAIN 时,整体 rcode 也应是 NXDOMAIN(CNAME 仍保留在 Answer)
			if resp.Rcode != dns.RcodeSuccess {
				m.Rcode = resp.Rcode
			}
		}
		return
	}
}

// resolveUpstreamForDomain 对指定域名按转发规则走上游解析(带查询缓存)
func (s *DNSServer) resolveUpstreamForDomain(req *dns.Msg, domain string) *dns.Msg {
	qtypeStr := dns.TypeToString[req.Question[0].Qtype]
	cacheKey := fmt.Sprintf("%s:%s", dns.Fqdn(domain), qtypeStr)

	// 先查缓存
	if cached, found := s.c.Get(cacheKey); found {
		if msg, ok := cached.(*dns.Msg); ok {
			return msg.Copy()
		}
		s.c.Delete(cacheKey)
	}

	rule := GetRuleMatcherV2().MatchDomain(domain)
	if rule == nil || len(rule.UpstreamDns) == 0 {
		DebugLogPrint(fmt.Sprintf("❌ CNAME 目标 %s 无可用转发规则", domain))
		return nil
	}

	useGFW := false
	if rule.EnabledUpstreamGFW {
		useGFW = v2flyroutercommon.Rule(domain)
	}

	var resp *dns.Msg
	switch rule.UpstreamType {
	case "round_robin":
		resp, _ = s.resolveWithRoundRobin(req, rule, useGFW)
	case "race":
		resp, _ = s.resolveWithRace(req, rule, useGFW)
	default:
		resp, _ = s.resolveWithRTT(req, rule, useGFW)
	}

	if resp == nil {
		return nil
	}

	// 只缓存成功且有答案的结果
	if resp.Rcode == dns.RcodeSuccess && len(resp.Answer) > 0 {
		s.c.Set(cacheKey, resp.Copy(), s.getMinTTL(resp, rule.DefaultTTL))
	}
	return resp
}

// DomainExists 判断域名是否存在（不管什么类型）
func (rc *RecordCache) DomainExists(domain string) bool {
	rc.mu.RLock()
	defer rc.mu.RUnlock()

	domain = strings.ToLower(strings.TrimSuffix(domain, "."))

	// 精确匹配
	if typeMap, found := rc.cache[domain]; found && len(typeMap) > 0 {
		return true
	}

	// 通配符匹配
	parts := strings.Split(domain, ".")
	if len(parts) >= 2 {
		for i := 1; i < len(parts); i++ {
			wildcardDomain := "*." + strings.Join(parts[i:], ".")
			if typeMap, found := rc.cache[wildcardDomain]; found && len(typeMap) > 0 {
				return true
			}
		}
	}

	// 根通配符
	if typeMap, found := rc.cache["*"]; found && len(typeMap) > 0 {
		return true
	}

	return false
}

func buildSOA(zone string) dns.RR {
	return &dns.SOA{
		Hdr: dns.RR_Header{
			Name:   dns.Fqdn(zone),
			Rrtype: dns.TypeSOA,
			Class:  dns.ClassINET,
			Ttl:    300,
		},
		Ns:      dns.Fqdn("ns1." + zone),
		Mbox:    dns.Fqdn("hostmaster." + zone),
		Serial:  2024010101,
		Refresh: 3600,
		Retry:   900,
		Expire:  604800,
		Minttl:  300,
	}
}

// buildDNSRecord 构建 DNS 记录
func (s *DNSServer) buildDNSRecord(domain string, record mysql.DNSRecord) dns.RR {
	domain = dns.Fqdn(domain) // 确保有末尾点号

	switch strings.ToUpper(record.Type) {
	case "A":
		return &dns.A{
			Hdr: dns.RR_Header{
				Name:   domain,
				Rrtype: dns.TypeA,
				Class:  dns.ClassINET,
				Ttl:    record.TTL,
			},
			A: net.ParseIP(record.Data),
		}

	case "AAAA":
		return &dns.AAAA{
			Hdr: dns.RR_Header{
				Name:   domain,
				Rrtype: dns.TypeAAAA,
				Class:  dns.ClassINET,
				Ttl:    record.TTL,
			},
			AAAA: net.ParseIP(record.Data),
		}

	case "CNAME":
		return &dns.CNAME{
			Hdr: dns.RR_Header{
				Name:   domain,
				Rrtype: dns.TypeCNAME,
				Class:  dns.ClassINET,
				Ttl:    record.TTL,
			},
			Target: dns.Fqdn(record.Data),
		}

	case "MX":
		return &dns.MX{
			Hdr: dns.RR_Header{
				Name:   domain,
				Rrtype: dns.TypeMX,
				Class:  dns.ClassINET,
				Ttl:    record.TTL,
			},
			Preference: uint16(record.Priority),
			Mx:         dns.Fqdn(record.Data),
		}

	case "TXT":
		return &dns.TXT{
			Hdr: dns.RR_Header{
				Name:   domain,
				Rrtype: dns.TypeTXT,
				Class:  dns.ClassINET,
				Ttl:    record.TTL,
			},
			Txt: []string{record.Data},
		}

	case "NS":
		return &dns.NS{
			Hdr: dns.RR_Header{
				Name:   domain,
				Rrtype: dns.TypeNS,
				Class:  dns.ClassINET,
				Ttl:    record.TTL,
			},
			Ns: dns.Fqdn(record.Data),
		}

	case "PTR":
		return &dns.PTR{
			Hdr: dns.RR_Header{
				Name:   domain,
				Rrtype: dns.TypePTR,
				Class:  dns.ClassINET,
				Ttl:    record.TTL,
			},
			Ptr: dns.Fqdn(record.Data),
		}

	default:
		log.Printf("⚠️  不支持的记录类型: %s", record.Type)
		return nil
	}
}
