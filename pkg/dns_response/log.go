package dns_response

import (
	"ccdns/initialize/conf"
	"ccdns/pkg/metrics"
	"fmt"
	"log"
	"net"
	"time"

	"github.com/bytedance/sonic"
	"github.com/miekg/dns"
)

// Print 输出格式化的DNS日志
func (log *DNSQueryLog) Print() {
	if conf.Conf().Debug {
		jsonBytes, _ := sonic.MarshalIndent(log, "", "  ")
		fmt.Println("\n" + string(jsonBytes))
	}

}

func (log *DNSQueryLog) Insert() {
	//db := clickhouse.GetClickHouseDB()
	//db.Create(log)
	buffer := GetLogBuffer()
	buffer.Add(log)
}

// DebugLogPrint debug阶段 打印日志
func DebugLogPrint(text string) {
	if conf.Conf().Debug {
		log.Println(text)
	}
}

// logAndRespond 记录日志并发送响应（提取公共逻辑避免重复）
func (s *DNSServer) logAndRespond(w dns.ResponseWriter, resp *dns.Msg,
	startTime time.Time, sourceAddr, queryDomain, queryTypeStr string,
	r *dns.Msg, parseNode string) {

	totalLatency := time.Since(startTime).Milliseconds()
	if resp == nil {
		resp = new(dns.Msg)
		resp.SetRcode(r, dns.RcodeServerFailure)
	}

	// 开启压缩，减小响应体积
	resp.Compress = true

	// UDP 长度限制处理
	if _, ok := w.RemoteAddr().(*net.UDPAddr); ok {
		maxSize := 512
		if opt := r.IsEdns0(); opt != nil {
			maxSize = int(opt.UDPSize())
		}

		packed, err := resp.Pack()
		if err == nil && len(packed) > maxSize {
			// 压缩后还是超长，才需要截断并设置 TC=1
			// 让客户端用 TCP 重查
			DebugLogPrint(fmt.Sprintf("⚠️ 压缩后仍超长 %d > %d 字节，设置TC=1: %s", len(packed), maxSize, queryDomain))
			resp.Truncated = true
			for len(packed) > maxSize && len(resp.Answer) > 0 {
				resp.Answer = resp.Answer[:len(resp.Answer)-1]
				packed, _ = resp.Pack()
			}
		}
	}

	resp.RecursionAvailable = true
	resp.Compress = true
	// ✅ 先发送响应，不要让客户端等待
	_ = w.WriteMsg(resp)

	// ✅ 异步记录日志和指标，不阻塞响应
	go func() {
		responseStatus := dns.RcodeToString[resp.Rcode]
		parseResult := extractAnswers(resp)

		// 记录监控指标
		metricsInstance := metrics.GetMetrics()
		metricsInstance.RecordQuery(
			"UDP",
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
			QueryFlags:     formatFlags(r),
			ResponseFlags:  formatFlags(resp),
			ProtocolType:   "UDP",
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
			DebugLogPrint(fmt.Sprintf("⚠️ 数据库写入慢: %dms, domain=%s", dbLatency, queryDomain))
		}
	}()
}
