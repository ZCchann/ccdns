package dns_response

import (
	"fmt"
	"github.com/miekg/dns"
	"golang.org/x/net/publicsuffix"
	"strings"
	"time"
)

// 提取解析结果
func extractAnswers(msg *dns.Msg) []string {
	results := []string{}
	for _, ans := range msg.Answer {
		switch rr := ans.(type) {
		case *dns.A:
			results = append(results, fmt.Sprintf("A:%s", rr.A.String()))
		case *dns.AAAA:
			results = append(results, fmt.Sprintf("AAAA:%s", rr.AAAA.String()))
		case *dns.CNAME:
			results = append(results, fmt.Sprintf("CNAME:%s", rr.Target))
		case *dns.MX:
			results = append(results, fmt.Sprintf("MX:%d %s", rr.Preference, rr.Mx))
		case *dns.NS:
			results = append(results, fmt.Sprintf("NS:%s", rr.Ns))
		case *dns.TXT:
			results = append(results, fmt.Sprintf("TXT:%v", rr.Txt))
		case *dns.PTR:
			results = append(results, fmt.Sprintf("PTR:%s", rr.Ptr))
		default:
			results = append(results, ans.String())
		}
	}
	if len(results) == 0 {
		results = append(results, "无解析结果")
	}
	return results
}

// 格式化标志位
func formatFlags(msg *dns.Msg) string {
	flags := []string{}
	if msg.Response {
		flags = append(flags, "QR")
	}
	if msg.Authoritative {
		flags = append(flags, "AA")
	}
	if msg.Truncated {
		flags = append(flags, "TC")
	}
	if msg.RecursionDesired {
		flags = append(flags, "RD")
	}
	if msg.RecursionAvailable {
		flags = append(flags, "RA")
	}
	if msg.AuthenticatedData {
		flags = append(flags, "AD")
	}
	if msg.CheckingDisabled {
		flags = append(flags, "CD")
	}
	return fmt.Sprintf("%v", flags)
}

// splitZone 拆分域名 获取zone
// 将www.qq.com.拆分成qq.com
func splitZone(data string) (string, error) {
	data = strings.TrimSpace(data)
	data = strings.TrimPrefix(data, "http://")
	data = strings.TrimPrefix(data, "https://")
	data = strings.TrimSuffix(data, ".")

	if idx := strings.Index(data, ":"); idx != -1 {
		data = data[:idx]
	}

	if data == "" {
		return "", fmt.Errorf("域名不能为空")
	}

	// 特殊处理反向DNS域名，不走publicsuffix
	if strings.HasSuffix(data, ".in-addr.arpa") || strings.HasSuffix(data, ".ip6.arpa") {
		// 直接返回去掉第一段的剩余部分作为zone
		// 1.0.0.127.in-addr.arpa -> 0.0.127.in-addr.arpa
		idx := strings.Index(data, ".")
		if idx != -1 {
			return data[idx+1:], nil
		}
		return data, nil
	}

	rootDomain, err := publicsuffix.EffectiveTLDPlusOne(data)
	if err != nil {
		return "", fmt.Errorf("解析域名失败: %w", err)
	}

	return rootDomain, nil
}

// getMinTTL 获取响应中最小的 TTL
func (s *DNSServer) getMinTTL(msg *dns.Msg, DefaultTTL uint32) time.Duration {
	// 如果没有应答记录，使用配置的默认 TTL
	if msg == nil || len(msg.Answer) == 0 {
		return time.Duration(DefaultTTL) * time.Second
	}

	// 找出应答记录中的最小 TTL
	minTTL := uint32(0)
	for i, rr := range msg.Answer {
		ttl := rr.Header().Ttl
		if i == 0 || ttl < minTTL {
			minTTL = ttl
		}
	}

	// 应用最小值限制：不能低于配置的默认 TTL
	if minTTL < DefaultTTL {
		minTTL = DefaultTTL
	}

	// 应用最大值限制：不超过 1 小时
	maxTTL := uint32(3600)
	if minTTL > maxTTL {
		minTTL = maxTTL
	}

	return time.Duration(minTTL) * time.Second
}

// isPrivateReverseDomain 判断是否为私有反向域名
func isPrivateReverseDomain(domain string) bool {
	privatePatterns := []string{
		// 10.0.0.0/8
		".10.in-addr.arpa.",
		// 192.168.0.0/16
		".168.192.in-addr.arpa.",
		// 172.16.0.0/12 (172.16 ~ 172.31)
		".16.172.in-addr.arpa.",
		".17.172.in-addr.arpa.",
		".18.172.in-addr.arpa.",
		".19.172.in-addr.arpa.",
		".20.172.in-addr.arpa.",
		".21.172.in-addr.arpa.",
		".22.172.in-addr.arpa.",
		".23.172.in-addr.arpa.",
		".24.172.in-addr.arpa.",
		".25.172.in-addr.arpa.",
		".26.172.in-addr.arpa.",
		".27.172.in-addr.arpa.",
		".28.172.in-addr.arpa.",
		".29.172.in-addr.arpa.",
		".30.172.in-addr.arpa.",
		".31.172.in-addr.arpa.",
		// 169.254.0.0/16 link-local
		".254.169.in-addr.arpa.",
		// 127.0.0.0/8 loopback (可选，公网DNS有记录，但也可以自己处理)
		// ".0.0.127.in-addr.arpa.",
	}
	for _, p := range privatePatterns {
		if strings.HasSuffix(domain, p) {
			return true
		}
	}
	return false
}
