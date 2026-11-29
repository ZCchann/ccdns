package database

import (
	"ccdns/pkg/database/clickhouse"
	"ccdns/pkg/dns_response"
	"log"

	"gorm.io/gorm"
)

func InitDB() error {
	clickhouse.InitClickHouse()
	CreateTable(clickhouse.GetClickHouseDB(), &dns_response.DNSQueryLog{})
	return nil
}

// CreateTable 自动建表
func CreateTable(db *gorm.DB, table interface{}) {
	switch table.(type) {
	case *dns_response.DNSQueryLog:
		if err := db.Exec(`
            CREATE TABLE IF NOT EXISTS dnslog.dns_query_logs (
                dns_server_ip    String,
                response_time    DateTime,
                parse_latency    Int64,
                source_address   String,
                query_domain     String,
                query_type       String,
                query_flags      String,
                response_flags   String,
                protocol_type    String,
                parse_result     Array(String),
                response_status  String,
                parse_node       String
            )
            ENGINE = MergeTree
            PARTITION BY toYYYYMMDD(response_time)
            ORDER BY (response_time, dns_server_ip)
            TTL response_time + INTERVAL 30 DAY
            SETTINGS index_granularity = 8192
        `).Error; err != nil {
			log.Fatalf("CreateTable failed: %v", err)
		}
	default:
		if err := db.AutoMigrate(table); err != nil {
			log.Fatalf("AutoMigrate failed: %v", err)
		}
	}
}
