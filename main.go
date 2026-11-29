package main

import (
	"bytes"
	"ccdns/api/router"
	"ccdns/initialize"
	"ccdns/initialize/conf"
	"ccdns/initialize/version"
	"ccdns/pkg/cache"
	"ccdns/pkg/database"
	"ccdns/pkg/dns_response"
	"ccdns/pkg/metrics"
	"ccdns/pkg/resolver"
	v2flyroutercommon "ccdns/pkg/v2fly-routercommon"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/miekg/dns"
)

func testDoHClient(serverURL, domain string) {
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(domain), dns.TypeA)
	msg.RecursionDesired = true

	packed, err := msg.Pack()
	if err != nil {
		log.Printf("打包 DNS 查询失败: %v", err)
		return
	}

	resp, err := http.Post(serverURL, "application/dns-message", bytes.NewReader(packed))
	if err != nil {
		log.Printf("DoH 请求失败: %v", err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("读取响应失败: %v", err)
		return
	}

	answer := new(dns.Msg)
	if err := answer.Unpack(body); err != nil {
		log.Printf("解析 DNS 响应失败: %v", err)
		return
	}

	fmt.Printf("\n查询 %s 的结果:\n", domain)
	for _, ans := range answer.Answer {
		fmt.Printf("  %s\n", ans.String())
	}
}

func main() {
	nodeName := "DNS-Server-Node-1"

	// 加载配置文件
	file := "conf/config.json"
	log.Println("加载配置文件:", file)
	conf.Init(file)

	if conf.Conf().LocalIP == "" {
		log.Fatal("本地IP未配置 请配置本机IP")
		return
	}

	log.Println("初始化日志服务")
	initialize.InitLogger()

	// 初始化数据库
	log.Println("初始化数据库连接")
	err := database.InitDB()
	if err != nil {
		log.Fatalln(err)
		return
	}
	// 🆕 初始化 ClickHouse (如果配置了)
	if conf.Conf().Clickhouse.Host != "" {
		log.Println("初始化 ClickHouse 连接")

		// 🆕 初始化批量日志缓冲区
		batchSize := 500   // 默认100条/批
		flushInterval := 3 // 默认3秒刷新

		dns_response.InitLogBuffer(batchSize, time.Duration(flushInterval)*time.Second)
		log.Printf("✅ 日志批量写入已启用: batch_size=%d, flush_interval=%ds", batchSize, flushInterval)
	}

	// 初始化缓存
	log.Println("初始化 DNS 缓存")
	cache.Init()

	// 启动 从控制器获取数据

	_, err = resolver.BootstrapIfNeeded(conf.Conf().ControllerIP, conf.Conf().ControllerPort)
	if err != nil {
		log.Fatalln("无法连接到控制器:", err)
		return
	}

	// 加载zone缓存
	log.Println("初始化zone缓存")
	err = dns_response.DownloadZoneCache()
	if err != nil {
		log.Fatalln(err)
		return
	}

	log.Println("初始化record缓存")
	err = dns_response.DownloadRecord()
	if err != nil {
		log.Fatalln(err)
		return
	}

	log.Println("加载DNS上游转发规则")
	err = dns_response.DownloadRules()
	if err != nil {
		log.Fatalln(err)
		return
	}

	log.Println("初始化v2ray域名分流列表")
	err = v2flyroutercommon.DownloadFile()
	if err != nil {
		log.Fatalln(err)
		return
	}
	v2flyroutercommon.PrintStats()

	log.Println("加载DNS海外转发规则")
	err = v2flyroutercommon.GetCodeList()
	if err != nil {
		log.Fatalln(err)
		return
	}

	// 初始化监控
	log.Println("初始化 DNS 监控")
	metrics.InitMetrics()

	// 创建DNS服务器
	server := dns_response.NewDNSServer(
		nodeName,
		cache.GetCache(),
	)

	// 启动 DNS 服务
	go server.StartDNSServer(fmt.Sprintf(":%s", conf.Conf().DNS.Port))
	go server.StartDoHServer(conf.Conf().DNS.DohPath, fmt.Sprintf(":%s", conf.Conf().DNS.DohPort))

	// 启动心跳定时任务
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := resolver.Heartbeat(conf.Conf().ControllerIP, conf.Conf().ControllerPort); err != nil {
					log.Printf("[heartbeat] 心跳失败: %v", err)
				}
			}
		}
	}()

	// 等待服务器启动
	time.Sleep(2 * time.Second)

	// 设置gin模式
	if os.Getenv("DEBUG") == "true" || conf.Conf().Debug {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	// 初始化路由
	log.Println("初始化路由")
	r := gin.Default()
	router.Register(r)

	// 🆕 在独立的 goroutine 中启动 HTTP 服务器
	go func() {
		log.Println(fmt.Sprintf("启动监听 端口: %d", conf.Conf().Port))
		if err := r.Run(fmt.Sprintf(":%d", conf.Conf().Port)); err != nil {
			log.Fatalf("HTTP服务器启动失败: %v", err)
		}
	}()

	fmt.Println("\n========== 服务已启动 ==========")
	fmt.Println("- 传统 DNS: udp://localhost:53")
	fmt.Println("- DoH 服务: http://localhost:8053/dns-query")
	fmt.Printf("- HTTP API: http://localhost:%d\n", conf.Conf().Port)
	fmt.Println("\n========== 解析器版本信息 ==========")
	v := version.Get()
	fmt.Println("- 控制器版本: " + v.Version)
	fmt.Println("- 版本更新内容: " + v.GitCommit)
	fmt.Println("- Go 版本: " + v.GoVersion)
	fmt.Println("- 构建时间: " + v.BuildTime)
	fmt.Println("\n按 Ctrl+C 优雅退出")

	// 🆕 监听系统信号,实现优雅关闭
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	log.Println("\n🛑 收到退出信号,开始优雅关闭...")

	// 🆕 关闭日志缓冲区,刷新所有剩余日志到数据库
	if conf.Conf().Clickhouse.Host != "" {
		log.Println("⏳ 正在刷新剩余日志到 ClickHouse...")
		dns_response.GetLogBuffer().Close()
		log.Println("✅ 日志已全部写入")
	}

	log.Println("👋 程序已安全退出")
	os.Exit(0)
}
