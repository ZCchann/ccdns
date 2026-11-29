package dns_response

import (
	"ccdns/initialize/conf"
	"ccdns/pkg/metrics"
	v2flyroutercommon "ccdns/pkg/v2fly-routercommon"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// 处理 DoH GET 请求
func (s *DNSServer) handleDoHGet(w http.ResponseWriter, r *http.Request) {
	dnsParam := r.URL.Query().Get("dns")
	if dnsParam == "" {
		http.Error(w, "缺少 dns 参数", http.StatusBadRequest)
		return
	}

	// Base64 URL 解码
	dnsMsg, err := base64.RawURLEncoding.DecodeString(dnsParam)
	if err != nil {
		http.Error(w, "无效的 DNS 消息", http.StatusBadRequest)
		return
	}

	s.processDNSMessage(w, r, dnsMsg)
}

// 处理 DoH POST 请求
func (s *DNSServer) handleDoHPost(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/dns-message" {
		http.Error(w, "无效的 Content-Type", http.StatusBadRequest)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "读取请求体失败", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	s.processDNSMessage(w, r, body)
}

// DoH HTTP 处理器
func (s *DNSServer) handleDoH(w http.ResponseWriter, r *http.Request) {
	DebugLogPrint(fmt.Sprintf("DoH 请求: %s %s", r.Method, r.URL.Path))
	switch r.Method {
	case http.MethodGet:
		s.handleDoHGet(w, r)
	case http.MethodPost:
		s.handleDoHPost(w, r)
	default:
		http.Error(w, "不支持的方法", http.StatusMethodNotAllowed)
	}
}

// processDNSMessage 处理 DNS DOH消息（与 UDP DNS 保持一致）
func (s *DNSServer) processDNSMessage(w http.ResponseWriter, r *http.Request, msgBytes []byte) {
	startTime := time.Now()

	sourceAddr := r.RemoteAddr
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		sourceAddr = forwarded
	}

	req := new(dns.Msg)
	if err := req.Unpack(msgBytes); err != nil {
		http.Error(w, "无效的 DNS 消息格式", http.StatusBadRequest)
		return
	}

	if len(req.Question) == 0 {
		DebugLogPrint("收到空的 DoH DNS 请求")
		http.Error(w, "空的 DNS 请求", http.StatusBadRequest)
		return
	}

	queryDomain := req.Question[0].Name
	queryType := req.Question[0].Qtype
	queryTypeStr := dns.TypeToString[queryType]

	var (
		isInternal bool
		resolve    bool
		parseNode  string
		resp       *dns.Msg
	)

	zone, err := splitZone(queryDomain)
	if err != nil {
		DebugLogPrint(fmt.Sprintf("⚠ splitZone 失败 (DoH): %s, error: %v, 使用原始域名", queryDomain, err))
		zone = strings.TrimSuffix(queryDomain, ".")
	}

	// ---------- 内网解析 ----------
	InZone, recursionEnabled := IsInZoneCache(zone)
	DebugLogPrint(fmt.Sprintf("DoH 请求域名: %s (%s) -> 内网: %v, 递归: %v", queryDomain, queryTypeStr, InZone, recursionEnabled))

	if InZone {
		t1 := time.Now()
		DebugLogPrint("开始内网解析 (DoH)")

		resp, isInternal, resolve = s.resolveInternalV2(queryDomain, zone, queryType, req)
		internalLatency := time.Since(t1).Milliseconds()
		metrics.GetMetrics().RecordInternalLatency(internalLatency)

		if internalLatency > 100 {
			DebugLogPrint(fmt.Sprintf("⚠️ 内网查询慢 (DoH): %dms, domain=%s", internalLatency, queryDomain))
		}

		if isInternal {
			parseNode = "Internal-DB"

			if resolve {
				DebugLogPrint(fmt.Sprintf("✓ 内网解析命中 (DoH, 耗时: %dms)，直接返回结果", internalLatency))
				s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, parseNode, 600)
				return
			}

			if !recursionEnabled {
				DebugLogPrint("✓ 内网无结果且递归查询已关闭 (DoH)，返回 NXDOMAIN")
				s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, parseNode, 30)
				return
			}

			// ✅ 新增：内网域名IPv6递归控制
			inZone, IPV6Enable := IsInZoneCacheIPV6(zone)
			if queryType == dns.TypeAAAA && inZone && !IPV6Enable {
				DebugLogPrint("✓ IPv6查询已关闭 (DoH)，返回 NXDOMAIN")
				s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, parseNode, 30)
				return
			}

			DebugLogPrint("内网无结果但递归查询已开启 (DoH)，转发上游 DNS")
		}
	}

	// ---------- 查询缓存 ----------
	cacheKey := fmt.Sprintf("%s:%s", queryDomain, queryTypeStr)
	t2 := time.Now()

	if cachedData, found := s.c.Get(cacheKey); found {
		cacheLatency := time.Since(t2).Microseconds()
		metrics.GetMetrics().RecordCacheLatency(cacheLatency)

		if cacheLatency > 1000 {
			DebugLogPrint(fmt.Sprintf("⚠️ 缓存查询慢 (DoH): %dμs, key=%s", cacheLatency, cacheKey))
		}

		if cachedMsg, ok := cachedData.(*dns.Msg); ok {
			DebugLogPrint("✓ 查询缓存命中 (DoH)，直接返回结果，跳过上游查询")
			resp = cachedMsg.Copy()
			resp.Id = req.Id
			parseNode = "Cache"
			s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, parseNode, 600)
			return
		} else {
			DebugLogPrint("⚠ 缓存数据类型错误 (DoH)，删除缓存")
			s.c.Delete(cacheKey)
		}
	}
	DebugLogPrint("✗ 缓存未命中 (DoH)")

	// ✅ 新增：私有反向域名短路
	if isPrivateReverseDomain(queryDomain) {
		DebugLogPrint(fmt.Sprintf("✓ 私有IP反向查询 (DoH)，直接返回 NXDOMAIN: %s", queryDomain))
		resp = new(dns.Msg)
		resp.SetRcode(req, dns.RcodeNameError)
		s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, "PrivateReverse", 600)
		return
	}

	// ✅ 改造：使用规则匹配器，和 DNS 保持一致
	matchedRule := GetRuleMatcherV2().MatchDomain(queryDomain)

	if matchedRule == nil {
		DebugLogPrint(fmt.Sprintf("❌ 域名 %s 未匹配任何转发规则 (DoH)", queryDomain))
		resp = new(dns.Msg)
		resp.SetRcode(req, dns.RcodeServerFailure)
		s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, "NoRule", 600)
		return
	}

	DebugLogPrint(fmt.Sprintf("📋 匹配规则 (DoH): %s (优先级:%d, 类型:%s, 策略:%s)",
		matchedRule.Name, matchedRule.Priority, matchedRule.MatchType, matchedRule.UpstreamType))
	DebugLogPrint(fmt.Sprintf("   上游DNS: %v", matchedRule.UpstreamDns))

	if len(matchedRule.UpstreamDns) == 0 {
		DebugLogPrint(fmt.Sprintf("❌ 规则 %s 的上游DNS列表为空 (DoH)", matchedRule.Name))
		resp = new(dns.Msg)
		resp.SetRcode(req, dns.RcodeServerFailure)
		s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, "EmptyUpstream", matchedRule.DefaultTTL)
		return
	}

	t3 := time.Now()

	// ✅ 改造：GFW 由规则控制，不再无条件执行
	useGFW := false
	if matchedRule.EnabledUpstreamGFW {
		useGFW = v2flyroutercommon.Rule(queryDomain)
	}

	// ✅ 改造：根据规则策略选择解析方法
	switch matchedRule.UpstreamType {
	case "rtt":
		resp, parseNode = s.resolveWithRTT(req, matchedRule, useGFW)
	case "round_robin":
		resp, parseNode = s.resolveWithRoundRobin(req, matchedRule, useGFW)
	case "race":
		resp, parseNode = s.resolveWithRace(req, matchedRule, useGFW)
	default:
		DebugLogPrint(fmt.Sprintf("⚠️ 未知的上游类型: %s，使用 RTT 策略 (DoH)", matchedRule.UpstreamType))
		resp, parseNode = s.resolveWithRTT(req, matchedRule, useGFW)
	}

	upstreamLatency := time.Since(t3).Milliseconds()
	metrics.GetMetrics().RecordUpstreamLatency(upstreamLatency)

	ruleInfo := fmt.Sprintf("Rule:%s->%s", matchedRule.Name, matchedRule.UpstreamType)

	if upstreamLatency > 1000 {
		DebugLogPrint(fmt.Sprintf("⚠️ 上游查询慢 (DoH): %dms, domain=%s, node=%s, rule=%s",
			upstreamLatency, queryDomain, parseNode, ruleInfo))
	} else {
		DebugLogPrint(fmt.Sprintf("✓ 上游解析完成 (DoH, 耗时: %dms, rule=%s)", upstreamLatency, ruleInfo))
	}

	if resp == nil {
		DebugLogPrint(fmt.Sprintf("⚠ 上游查询失败 (DoH), 返回 SERVFAIL: domain=%s", queryDomain))
		resp = new(dns.Msg)
		resp.SetRcode(req, dns.RcodeServerFailure)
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
		// ✅ 新增：SERVFAIL 短暂缓存
		case dns.RcodeServerFailure:
			if parseNode != "RR-AllFailed" {
				shouldCache = true
				cacheDuration = 30 * time.Second
				cacheType = "SERVFAIL"
			}
		}

		if shouldCache {
			DebugLogPrint(fmt.Sprintf("✓ 设置缓存 (DoH, %s): %s, TTL: %v", cacheType, cacheKey, cacheDuration))
			s.c.Set(cacheKey, resp.Copy(), cacheDuration)
		}
	}

	s.sendDoHResponse(w, resp, startTime, sourceAddr, queryDomain, queryTypeStr, req, parseNode, matchedRule.DefaultTTL)
}

// sendDoHResponse 发送 DoH 响应（异步日志记录）
func (s *DNSServer) sendDoHResponse(w http.ResponseWriter, msg *dns.Msg,
	startTime time.Time, sourceAddr, queryDomain, queryTypeStr string,
	req *dns.Msg, parseNode string, defaultTTL uint32) {

	totalLatency := time.Since(startTime).Milliseconds()

	// 确保响应不为空
	if msg == nil {
		DebugLogPrint(fmt.Sprintf("⚠ DoH DNS响应为空: domain=%s, type=%s, node=%s", queryDomain, queryTypeStr, parseNode))
		msg = new(dns.Msg)
		msg.SetRcode(req, dns.RcodeServerFailure)
	}

	// 打包响应
	packed, err := msg.Pack()
	if err != nil {
		DebugLogPrint(fmt.Sprintf("⚠ 打包 DNS 响应失败 (DoH): %v", err))
		http.Error(w, "打包 DNS 响应失败", http.StatusInternalServerError)
		return
	}

	// ✅ 先发送响应，不要让客户端等待
	w.Header().Set("Content-Type", "application/dns-message")

	// 根据响应设置缓存策略
	if msg.Rcode == dns.RcodeSuccess && len(msg.Answer) > 0 {
		cacheTTL := s.getMinTTL(msg, defaultTTL)
		w.Header().Set("Cache-Control", fmt.Sprintf("max-age=%d", int(cacheTTL.Seconds())))
	} else if msg.Rcode == dns.RcodeNameError {
		// NXDOMAIN 也设置缓存控制
		w.Header().Set("Cache-Control", "max-age=300") // 5分钟
	} else {
		w.Header().Set("Cache-Control", "max-age=60") // 其他失败响应缓存1分钟
	}

	w.WriteHeader(http.StatusOK)
	w.Write(packed)

	// ✅ 异步记录日志和指标，不阻塞响应
	go func() {
		responseStatus := dns.RcodeToString[msg.Rcode]
		parseResult := extractAnswers(msg)

		// 记录监控指标
		metricsInstance := metrics.GetMetrics()
		metricsInstance.RecordQuery(
			"DoH",
			queryTypeStr,
			queryDomain,
			responseStatus,
			parseNode,
			totalLatency,
		)

		queryLog := DNSQueryLog{
			DNSServerIP:    conf.Conf().LocalIP,
			ResponseTime:   time.Now(),
			ParseLatency:   totalLatency,
			SourceAddress:  sourceAddr,
			QueryDomain:    queryDomain,
			QueryType:      queryTypeStr,
			QueryFlags:     formatFlags(req),
			ResponseFlags:  formatFlags(msg),
			ProtocolType:   "DoH",
			ParseResult:    parseResult,
			ResponseStatus: responseStatus,
			ParseNode:      parseNode,
		}

		queryLog.Print()

		t := time.Now()
		queryLog.Insert()
		dbLatency := time.Since(t).Milliseconds()

		metrics.GetMetrics().RecordDBInsertLatency(dbLatency)

		if dbLatency > 500 {
			DebugLogPrint(fmt.Sprintf("⚠️ 数据库写入慢 (DoH): %dms, domain=%s", dbLatency, queryDomain))
		}
	}()
}
