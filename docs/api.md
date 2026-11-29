# CCDNS API接口文档

## 控制台相关

### 【GET】获取DNS缓存列表

#### 请求地址

```
/api/control/get_dns_cache
```

#### 字段详解

domainlist开头 此为海内外规则列表缓存域名清单

#### 返回成功样例

```
{
    "result": true,
    "message": "success",
    "data": {
        "domainlist:000webhost.com": true,
        "domainlist:01.org": true,
        "domainlist:02weqj32.com": true,
        "domainlist:030buy.com": true,
        "www.qq.com.:A": {
            "Id": 2,
            "Response": true,
            "Opcode": 0,
            "Authoritative": false,
            "Truncated": false,
            "RecursionDesired": true,
            "RecursionAvailable": true,
            "Zero": false,
            "AuthenticatedData": false,
            "CheckingDisabled": false,
            "Rcode": 0,
            "Question": [
                {
                    "Name": "www.qq.com.",
                    "Qtype": 1,
                    "Qclass": 1
                }
            ],
            "Answer": [
                {
                    "Hdr": {
                        "Name": "www.qq.com.",
                        "Rrtype": 1,
                        "Class": 1,
                        "Ttl": 196,
                        "Rdlength": 4
                    },
                    "A": "121.14.77.221"
                },
                {
                    "Hdr": {
                        "Name": "www.qq.com.",
                        "Rrtype": 1,
                        "Class": 1,
                        "Ttl": 196,
                        "Rdlength": 4
                    },
                    "A": "121.14.77.201"
                }
            ],
            "Ns": [],
            "Extra": []
        },
        "www.qq.com.:AAAA": {
            "Id": 3,
            "Response": true,
            "Opcode": 0,
            "Authoritative": false,
            "Truncated": false,
            "RecursionDesired": true,
            "RecursionAvailable": true,
            "Zero": false,
            "AuthenticatedData": false,
            "CheckingDisabled": false,
            "Rcode": 0,
            "Question": [
                {
                    "Name": "www.qq.com.",
                    "Qtype": 28,
                    "Qclass": 1
                }
            ],
            "Answer": [
                {
                    "Hdr": {
                        "Name": "www.qq.com.",
                        "Rrtype": 5,
                        "Class": 1,
                        "Ttl": 17,
                        "Rdlength": 36
                    },
                    "Target": "ins-r23tsuuf.ias.tencent-cloud.net."
                },
                {
                    "Hdr": {
                        "Name": "ins-r23tsuuf.ias.tencent-cloud.net.",
                        "Rrtype": 28,
                        "Class": 1,
                        "Ttl": 98,
                        "Rdlength": 16
                    },
                    "AAAA": "240e:97c:2f:2::4c"
                },
                {
                    "Hdr": {
                        "Name": "ins-r23tsuuf.ias.tencent-cloud.net.",
                        "Rrtype": 28,
                        "Class": 1,
                        "Ttl": 98,
                        "Rdlength": 16
                    },
                    "AAAA": "240e:97c:2f:1::5c"
                }
            ],
            "Ns": [],
            "Extra": []
        }
    }
}
```

### 【GET】获取DNS ZONE缓存列表

#### 请求地址

```
/api/control/get_dns_zone_cache
```

#### 字段详解

data字段中的key=zone名称

data字段中的value= 是否开启递归查询

#### 返回成功样例

```
{
    "result": true,
    "message": "success",
    "data": {
        "example.com": false,
        "example.co": true,
        "test4.com": true
    }
}
```

### 【GET】获取geosite版本详情

#### 请求地址

```
/api/geosite/status
```

#### 返回成功样例

```
{
  "result": true,
  "message": "success",
  "data": {
    "version": "20261125-174405",
    "last_updated": "2026-11-25 17:44:05",
    "total_sites": 1564,
    "full_domains": 8275,
    "root_domains": 526053,
    "plain_rules": 0,
    "regex_rules": 372,
    "rule_list": null,
    "status": null
  }
}
```

### 【GET】获取海外规则tittle名称

#### 请求地址

```
/api/control/get_rules
```

#### 返回成功样例

```
{
    "result": true,
    "message": "success",
    "data": [
        "RUTEN",
        "MYFONTS",
        "IINA",
        "XD",
        "STO-EXPRESS",
        ...
     ]
}
```

## 监控相关

### 【GET】心跳检查

#### 请求地址

```
/ping
```

#### 返回成功样例

```
"pong"
```

### 【GET】查看运行状态

#### 请求地址

```
/metrics
```

#### 返回成功样例

```
{
    "total_queries": 12,
    "qps": 0,
    "queries_last_minute": 0,
    "uptime": "13m6.5496406s",
    "protocol_stats": {
        "DoH": 0,
        "TCP": 0,
        "UDP": 12
    },
    "response_stats": {
        "NOERROR": 12,
        "NXDOMAIN": 0,
        "REFUSED": 0,
        "SERVFAIL": 0
    },
    "source_stats": {
        "Cache": 3,
        "GFW": 0,
        "Internal": 0,
        "Upstream": 9
    },
    "latency_stats": {
        "avg_ms": "154.00",
        "max_ms": 525,
        "min_ms": 0
    },
    "cache_stats": {
        "hit_count": 3,
        "hit_rate": "25.00%"
    },
    "upstream_rate": "75.00%",
    "upstream_stats": [
        {
            "address": "223.5.5.5:53",
            "queries": 4,
            "successes": 4,
            "failures": 0,
            "avg_latency_ms": 272.25
        },
        {
            "address": "223.6.6.6:53",
            "queries": 1,
            "successes": 1,
            "failures": 0,
            "avg_latency_ms": 314
        },
        {
            "address": "218.85.152.99:53",
            "queries": 3,
            "successes": 3,
            "failures": 0,
            "avg_latency_ms": 138.33333333333334
        },
        {
            "address": "180.76.76.76:53",
            "queries": 1,
            "successes": 1,
            "failures": 0,
            "avg_latency_ms": 30
        }
    ],
    "query_types": {
        "A": 4,
        "AAAA": 4,
        "PTR": 4
    },
    "top_domains": {
        "1.0.0.127.in-addr.arpa.": 4,
        "im.qq.com.": 2,
        "www.baidu.com.": 2,
        "www.qq.com.": 2,
        "www.qqu.com.": 2
    },
    "timestamp": "2025-12-30T11:41:10.0720098+08:00"
}
```

### 【GET】运行状态 返回普罗米修斯格式 （普罗米修斯 监控使用）

#### 请求地址

```
/metrics/prometheus
```

#### 返回成功样例

```
# HELP dns_queries_total Total number of DNS queries
# TYPE dns_queries_total counter
dns_queries_total 12

# HELP dns_qps Current queries per second
# TYPE dns_qps gauge
dns_qps 0

# HELP dns_cache_hit_rate Cache hit rate percentage (0-100)
# TYPE dns_cache_hit_rate gauge
dns_cache_hit_rate 25.00

# HELP dns_cache_hit_ratio Cache hit ratio (0.0-1.0)
# TYPE dns_cache_hit_ratio gauge
dns_cache_hit_ratio 0.2500

# HELP dns_cache_hits_total Total cache hits
# TYPE dns_cache_hits_total counter
dns_cache_hits_total 3

# HELP dns_upstream_queries_total Total upstream queries
# TYPE dns_upstream_queries_total counter
dns_upstream_queries_total 9

# HELP dns_internal_queries_total Total internal queries
# TYPE dns_internal_queries_total counter
dns_internal_queries_total 0

# HELP dns_query_duration_milliseconds Average query duration
# TYPE dns_query_duration_milliseconds gauge
dns_query_duration_milliseconds 154.00

# HELP dns_query_duration_min_milliseconds Minimum query duration
# TYPE dns_query_duration_min_milliseconds gauge
dns_query_duration_min_milliseconds 0

# HELP dns_query_duration_max_milliseconds Maximum query duration
# TYPE dns_query_duration_max_milliseconds gauge
dns_query_duration_max_milliseconds 525

# HELP dns_queries_by_protocol Queries by protocol
# TYPE dns_queries_by_protocol counter
dns_queries_by_protocol{protocol="udp"} 12
dns_queries_by_protocol{protocol="tcp"} 0
dns_queries_by_protocol{protocol="doh"} 0

# HELP dns_responses_by_rcode Responses by return code
# TYPE dns_responses_by_rcode counter
dns_responses_by_rcode{rcode="NOERROR"} 12
dns_responses_by_rcode{rcode="NXDOMAIN"} 0
dns_responses_by_rcode{rcode="SERVFAIL"} 0
dns_responses_by_rcode{rcode="REFUSED"} 0

# HELP dns_upstream_queries Queries per upstream server
# TYPE dns_upstream_queries counter
# HELP dns_upstream_successes Successful queries per upstream server
# TYPE dns_upstream_successes counter
# HELP dns_upstream_failures Failed queries per upstream server
# TYPE dns_upstream_failures counter
# HELP dns_upstream_latency_milliseconds Average latency per upstream server
# TYPE dns_upstream_latency_milliseconds gauge
dns_upstream_queries{server="223.5.5.5:53"} 4
dns_upstream_successes{server="223.5.5.5:53"} 4
dns_upstream_failures{server="223.5.5.5:53"} 0
dns_upstream_latency_milliseconds{server="223.5.5.5:53"} 272.25
dns_upstream_queries{server="223.6.6.6:53"} 1
dns_upstream_successes{server="223.6.6.6:53"} 1
dns_upstream_failures{server="223.6.6.6:53"} 0
dns_upstream_latency_milliseconds{server="223.6.6.6:53"} 314.00
dns_upstream_queries{server="218.85.152.99:53"} 3
dns_upstream_successes{server="218.85.152.99:53"} 3
dns_upstream_failures{server="218.85.152.99:53"} 0
dns_upstream_latency_milliseconds{server="218.85.152.99:53"} 138.33
dns_upstream_queries{server="180.76.76.76:53"} 1
dns_upstream_successes{server="180.76.76.76:53"} 1
dns_upstream_failures{server="180.76.76.76:53"} 0
dns_upstream_latency_milliseconds{server="180.76.76.76:53"} 30.00

```

### 【GET】健康状态检查

#### 请求地址

```
/metrics/health
```

#### 返回成功样例

```
{
    "status": "healthy",
    "time": "2025-12-30T11:43:03+08:00"
}
```

